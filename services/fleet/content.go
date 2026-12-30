package main

// Mods and plugins of a server. Which release fits, and what it needs, is decided
// here from what our own content API says; the node downloads the files itself and
// compares their hashes. A mod or plugin is code that runs on the node, so this
// needs the same permission as writing files.

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/UnknowUser0/modkitsu/platform/httpx"
	"github.com/UnknowUser0/modkitsu/platform/nodeproto"
)

const (
	contentWait = 5 * time.Minute // for one file
	maxNeeded   = 50              // projects brought in by one install
	disabled    = ".disabled"
)

// extension is what a loader takes: which kind, from which folder, made for which loaders.
type extension struct {
	kind, folder string
	loaders      []string
}

var extensions = map[string]extension{
	"paper":    {"plugin", "plugins", []string{"paper", "spigot", "bukkit"}},
	"purpur":   {"plugin", "plugins", []string{"purpur", "paper", "spigot", "bukkit"}},
	"leaves":   {"plugin", "plugins", []string{"paper", "spigot", "bukkit"}},
	"folia":    {"plugin", "plugins", []string{"folia"}},
	"fabric":   {"mod", "mods", []string{"fabric"}},
	"quilt":    {"mod", "mods", []string{"quilt", "fabric"}},
	"neoforge": {"mod", "mods", []string{"neoforge"}},
	"forge":    {"mod", "mods", []string{"forge"}},
}

var errNoContent = httpx.Conflict("no_content", "a vanilla server takes no mods or plugins; make one with Paper, Fabric or another that does")

// jarName is a plain file name: no folder, not hidden.
var jarName = regexp.MustCompile(`^[^/\\\x00-\x1f.][^/\\\x00-\x1f]{0,200}\.jar$`)

// contentAPI is where projects and releases are asked for: the services themselves, or the gateway.
type contentAPI struct {
	catalog, search string
	site            string // of downloads, as a node reaches it
	http            *http.Client
}

type contentAbout struct {
	ID         string `json:"id"`
	Slug       string `json:"slug"`
	Title      string `json:"title"`
	Icon       string `json:"icon"`
	ServerSide string `json:"server_side"`
}

type contentRelease struct {
	ID           string    `json:"id"`
	ProjectID    string    `json:"project_id"`
	Number       string    `json:"version_number"`
	Channel      string    `json:"channel"`
	Side         string    `json:"side"` // only of ModKitsu
	Status       string    `json:"status"`
	PublishedAt  time.Time `json:"published_at"`
	GameVersions []string  `json:"game_versions"`
	Loaders      []string  `json:"loaders"`
	Dependencies []struct {
		ProjectID string  `json:"project_id"`
		VersionID *string `json:"version_id"`
		Kind      string  `json:"kind"`
	} `json:"dependencies"`
	Files []contentFile `json:"files"`
}

type contentFile struct {
	URL      string `json:"url"`
	Filename string `json:"filename"`
	SHA512   string `json:"sha512"`
	SHA1     string `json:"sha1"`
	Primary  bool   `json:"is_primary"`
}

func (r contentRelease) file() (f contentFile, ok bool) {
	if len(r.Files) == 0 {
		return f, false
	}
	if i := slices.IndexFunc(r.Files, func(f contentFile) bool { return f.Primary }); i >= 0 {
		return r.Files[i], true
	}
	return r.Files[0], true
}

func (r contentRelease) fits(s gameServer) bool {
	return (r.Status == "" || r.Status == "published") && r.Side != "client" && slices.Contains(r.GameVersions, s.GameVersion) &&
		slices.ContainsFunc(r.Loaders, func(l string) bool { return slices.Contains(extensions[s.Loader].loaders, l) })
}

func (c contentAPI) call(ctx context.Context, method, address string, in, out any) error {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, address, body)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	switch {
	case res.StatusCode == http.StatusNotFound:
		return httpx.ErrNotFound
	case res.StatusCode != http.StatusOK:
		return fmt.Errorf("%s: %s", req.URL.Path, res.Status)
	}
	return json.NewDecoder(io.LimitReader(res.Body, 16<<20)).Decode(out)
}

func (c contentAPI) address(source string, parts ...string) string {
	base := c.search + "/v1/content/" + source
	if source == "modkitsu" {
		base = c.catalog + "/v1"
	}
	for _, p := range parts {
		base += "/" + url.PathEscape(p)
	}
	return base
}

// best is the newest release for the server: a finished one, else a beta.
func (c contentAPI) best(ctx context.Context, s gameServer, source, project string) (best contentRelease, err error) {
	query := url.Values{"game_version": {s.GameVersion}}
	if source == "modkitsu" {
		// ponytail: the newest 100; ask for those that fit once a project of ours has more.
		query = url.Values{"limit": {"100"}}
	}
	var page struct {
		Items []contentRelease `json:"items"`
	}
	if err := c.call(ctx, http.MethodGet, c.address(source, "projects", project, "versions")+"?"+query.Encode(), nil, &page); err != nil {
		return best, err
	}
	for _, r := range page.Items {
		if r.fits(s) && (best.ID == "" || best.Channel != "release" && r.Channel == "release") {
			best = r
		}
	}
	return best, nil
}

type wantedContent struct {
	source  string
	about   contentAbout
	release contentRelease
	file    contentFile
}

func unusable(format string, args ...any) error {
	return &httpx.Error{Status: http.StatusUnprocessableEntity, Code: "content_unusable", Detail: clip(fmt.Sprintf(format, args...), 500)}
}

// resolve is a project and everything it needs that is not on the server yet.
func (c contentAPI) resolve(ctx context.Context, s gameServer, source, project, version string, have []installedContent) ([]wantedContent, error) {
	type need struct{ project, version, by string }
	var out []wantedContent
	seen := map[string]bool{}
	for open := []need{{project, version, ""}}; len(open) > 0; {
		n := open[0]
		open = open[1:]
		var about contentAbout
		if err := c.call(ctx, http.MethodGet, c.address(source, "projects", n.project), nil, &about); err != nil {
			if n.by != "" && errors.Is(err, httpx.ErrNotFound) {
				return nil, unusable("%s needs a project that is no longer there", n.by)
			}
			return nil, err
		}
		there := slices.ContainsFunc(have, func(h installedContent) bool { return h.Source == source && h.ProjectID == about.ID })
		if seen[about.ID] || n.by != "" && there {
			continue
		}
		seen[about.ID] = true
		if len(seen) > maxNeeded {
			return nil, unusable("%s needs more than %d other projects", out[0].about.Title, maxNeeded)
		}
		name := about.Title
		if n.by != "" {
			name += ", which " + n.by + " needs,"
		}
		if about.ServerSide == "unsupported" {
			return nil, unusable("%s only works in the game, not on a server", name)
		}
		var release contentRelease
		if n.version != "" {
			if err := c.call(ctx, http.MethodGet, c.address(source, "versions", n.version), nil, &release); err != nil {
				return nil, err
			}
			if release.ProjectID != about.ID {
				return nil, httpx.Invalid("invalid_version", "this version belongs to another project")
			}
		}
		// A dependency may name a build for another loader.
		if n.version == "" || n.by != "" && !release.fits(s) {
			var err error
			if release, err = c.best(ctx, s, source, about.ID); err != nil {
				return nil, err
			}
		}
		if release.ID == "" || !release.fits(s) {
			return nil, unusable("%s has no version for %s %s", name, s.Loader, s.GameVersion)
		}
		file, ok := release.file()
		if source == "modkitsu" && ok {
			file.URL = c.site + "/v1/versions/" + url.PathEscape(release.ID) + "/download?sha512=" + url.QueryEscape(file.SHA512)
		}
		switch {
		case !ok || !jarName.MatchString(file.Filename):
			return nil, unusable("%s has no file for a server", name)
		case file.URL == "":
			return nil, unusable("the author of %s lets only its own site hand it out: download it there and upload it under Files", name)
		case file.SHA512 == "" && file.SHA1 == "":
			return nil, unusable("%s comes without a hash to check it against", name)
		}
		for _, d := range release.Dependencies {
			if d.Kind == "incompatible" && d.VersionID == nil {
				for _, h := range have {
					if h.Source == source && h.ProjectID == d.ProjectID {
						return nil, unusable("%s does not work together with %s; remove that first", name, h.Title)
					}
				}
			}
			if d.Kind == "required" {
				n := need{d.ProjectID, "", about.Title}
				if d.VersionID != nil {
					n.version = *d.VersionID
				}
				open = append(open, n)
			}
		}
		out = append(out, wantedContent{source, about, release, file})
	}
	return out, nil
}

// installedContent is one file in the folder. All but the first four are empty for a file that came
// another way.
type installedContent struct {
	File      string     `json:"file"`
	Enabled   bool       `json:"enabled"`
	Size      int64      `json:"size"`
	Source    string     `json:"source,omitempty"`
	ProjectID string     `json:"project_id,omitempty"`
	VersionID string     `json:"version_id,omitempty"`
	Title     string     `json:"title,omitempty"`
	Icon      string     `json:"icon,omitempty"`
	Slug      string     `json:"slug,omitempty"`
	Version   string     `json:"version,omitempty"`
	SHA512    string     `json:"-"`
	Published *time.Time `json:"-"`
}

func (a *api) fileOp(ctx context.Context, s gameServer, actor uuid.UUID, op nodeproto.FileOp, wait time.Duration) (json.RawMessage, error) {
	op.ID = s.ID
	res, err := a.ask(ctx, s.NodeID, actor, nodeproto.Files, op, wait)
	if err != nil {
		return nil, err
	}
	if res.Error != "" {
		return nil, fileError(res.Error)
	}
	return res.Data, nil
}

// contentOf reads the folder and says what is known of each file in it.
func (a *api) contentOf(ctx context.Context, s gameServer, actor uuid.UUID) ([]installedContent, error) {
	raw, err := a.fileOp(ctx, s, actor, nodeproto.FileOp{Op: "list", Path: extensions[s.Loader].folder}, time.Minute)
	if e, ok := errors.AsType[*httpx.Error](err); ok && strings.Contains(e.Detail, "no such file or directory") {
		return []installedContent{}, nil // made by the server when it first starts
	}
	if err != nil {
		return nil, err
	}
	var files []nodeproto.FileEntry
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &files); err != nil {
			return nil, err
		}
	}
	rows, _ := a.pool.Query(ctx, `SELECT file, source, project_id, version_id, title, icon, slug, version, sha512, published_at
		FROM server_content WHERE server_id = $1`, s.ID)
	known, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (c installedContent, err error) {
		err = r.Scan(&c.File, &c.Source, &c.ProjectID, &c.VersionID, &c.Title, &c.Icon, &c.Slug, &c.Version, &c.SHA512, &c.Published)
		return c, err
	})
	if err != nil {
		return nil, err
	}
	out := []installedContent{}
	for _, f := range files {
		name, off := strings.CutSuffix(f.Name, disabled)
		if f.Dir || f.Link || !jarName.MatchString(name) {
			continue
		}
		c := installedContent{File: name}
		if i := slices.IndexFunc(known, func(k installedContent) bool { return k.File == name }); i >= 0 {
			c = known[i]
		}
		c.Enabled, c.Size = !off, f.Size
		out = append(out, c)
	}
	slices.SortFunc(out, func(a, b installedContent) int {
		return strings.Compare(strings.ToLower(cmp.Or(a.Title, a.File)), strings.ToLower(cmp.Or(b.Title, b.File)))
	})
	return out, nil
}

// contentServer is a server that takes mods or plugins.
func (a *api) contentServer(r *http.Request, need string) (gameServer, error) {
	s, err := a.myServer(r, need)
	if err == nil && extensions[s.Loader].folder == "" {
		err = errNoContent
	}
	return s, err
}

func (a *api) listContent(w http.ResponseWriter, r *http.Request) error {
	s, err := a.contentServer(r, permFileRead)
	if err != nil {
		return err
	}
	patient(w, 2*time.Minute)
	items, err := a.contentOf(r.Context(), s, caller(r).UserID)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "next_cursor": nil})
	return nil
}

func (a *api) installContent(w http.ResponseWriter, r *http.Request) error {
	s, err := a.contentServer(r, permFileWrite)
	if err != nil {
		return err
	}
	in, ok := httpx.DecodeJSON[struct {
		Source    string `json:"source"`
		ProjectID string `json:"project_id"`
		VersionID string `json:"version_id"`
	}](w, r)
	if !ok {
		return nil
	}
	if !slices.Contains([]string{"modkitsu", "modrinth", "curseforge"}, in.Source) || !text(in.ProjectID, 1, 100) || !text(in.VersionID, 0, 100) {
		return httpx.Invalid("invalid_content", "source is modkitsu, modrinth or curseforge, with the id of a project there")
	}
	ctx, me := r.Context(), caller(r).UserID
	patient(w, maxNeeded*contentWait)
	have, err := a.contentOf(ctx, s, me)
	if err != nil {
		return err
	}
	wanted, err := a.content.resolve(ctx, s, in.Source, in.ProjectID, in.VersionID, have)
	if err != nil {
		return upstreamError(err)
	}
	folder := extensions[s.Loader].folder + "/"
	put := []installedContent{}
	// What others need comes first, so that a failure half way leaves nothing that cannot start.
	for _, c := range slices.Backward(wanted) {
		if err := a.note(ctx, me, s.ID, "content.install", map[string]string{"source": c.source, "project": c.about.ID, "version": c.release.ID, "file": c.file.Filename}); err != nil {
			return err
		}
		from := nodeproto.Download{URL: c.file.URL, SHA512: c.file.SHA512, SHA1: c.file.SHA1}
		if _, err := a.fileOp(ctx, s, me, nodeproto.FileOp{Op: "fetch", Path: folder + c.file.Filename, From: &from}, contentWait); err != nil {
			return err
		}
		// Whatever this replaces: the version before, or the same file while it was off.
		old := []string{folder + c.file.Filename + disabled}
		for _, h := range have {
			if h.Source == c.source && h.ProjectID == c.about.ID && h.File != c.file.Filename {
				old = append(old, folder+h.File, folder+h.File+disabled)
			}
		}
		if _, err := a.fileOp(ctx, s, me, nodeproto.FileOp{Op: "delete", Paths: old}, time.Minute); err != nil {
			return err
		}
		if _, err := a.pool.Exec(ctx, `INSERT INTO server_content (server_id, source, project_id, version_id, file, title, icon, slug, version, sha512, published_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
			ON CONFLICT (server_id, source, project_id) DO UPDATE SET version_id = excluded.version_id, file = excluded.file, title = excluded.title,
				icon = excluded.icon, slug = excluded.slug, version = excluded.version, sha512 = excluded.sha512, published_at = excluded.published_at`,
			s.ID, c.source, c.about.ID, c.release.ID, c.file.Filename, clip(c.about.Title, 200), clip(c.about.Icon, 2000), clip(c.about.Slug, 200),
			clip(c.release.Number, 200), c.file.SHA512, c.release.PublishedAt); err != nil {
			return err
		}
		put = append(put, installedContent{File: c.file.Filename, Enabled: true, Source: c.source, ProjectID: c.about.ID,
			VersionID: c.release.ID, Title: c.about.Title, Icon: c.about.Icon, Slug: c.about.Slug, Version: c.release.Number})
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": put, "next_cursor": nil})
	return nil
}

func (a *api) switchContent(w http.ResponseWriter, r *http.Request) error {
	s, err := a.contentServer(r, permFileWrite)
	if err != nil {
		return err
	}
	in, ok := httpx.DecodeJSON[struct {
		File    string `json:"file"`
		Enabled bool   `json:"enabled"`
	}](w, r)
	if !ok {
		return nil
	}
	if !jarName.MatchString(in.File) {
		return httpx.Invalid("invalid_file", "file is one of the list")
	}
	ctx, me := r.Context(), caller(r).UserID
	if err := a.note(ctx, me, s.ID, "content.switch", in); err != nil {
		return err
	}
	from := extensions[s.Loader].folder + "/" + in.File
	to := from + disabled
	if in.Enabled {
		from, to = to, from
	}
	patient(w, 2*time.Minute)
	if _, err := a.fileOp(ctx, s, me, nodeproto.FileOp{Op: "rename", Path: from, To: to}, time.Minute); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (a *api) removeContent(w http.ResponseWriter, r *http.Request) error {
	s, err := a.contentServer(r, permFileWrite)
	if err != nil {
		return err
	}
	file := r.URL.Query().Get("file")
	if !jarName.MatchString(file) {
		return httpx.Invalid("invalid_file", "file is one of the list")
	}
	ctx, me := r.Context(), caller(r).UserID
	if err := a.note(ctx, me, s.ID, "content.remove", map[string]string{"file": file}); err != nil {
		return err
	}
	patient(w, 2*time.Minute)
	path := extensions[s.Loader].folder + "/" + file
	if _, err := a.fileOp(ctx, s, me, nodeproto.FileOp{Op: "delete", Paths: []string{path, path + disabled}}, time.Minute); err != nil {
		return err
	}
	if _, err := a.pool.Exec(ctx, "DELETE FROM server_content WHERE server_id = $1 AND file = $2", s.ID, file); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

type contentUpdate struct {
	File      string `json:"file"`
	Source    string `json:"source"`
	ProjectID string `json:"project_id"`
	VersionID string `json:"version_id"`
	Version   string `json:"version"`
}

// updatesOfContent lists what has a newer release for this server.
func (a *api) updatesOfContent(w http.ResponseWriter, r *http.Request) error {
	s, err := a.contentServer(r, permFileRead)
	if err != nil {
		return err
	}
	ctx := r.Context()
	patient(w, 2*time.Minute)
	have, err := a.contentOf(ctx, s, caller(r).UserID)
	if err != nil {
		return err
	}
	out := []contentUpdate{}
	var mu sync.Mutex
	offer := func(h installedContent, n contentRelease) {
		// One chosen by hand may be newer than the newest finished one.
		if n.ID != "" && n.ID != h.VersionID && n.fits(s) && n.PublishedAt.After(*h.Published) {
			mu.Lock()
			defer mu.Unlock()
			out = append(out, contentUpdate{h.File, h.Source, h.ProjectID, n.ID, n.Number})
		}
	}
	type held struct {
		Source    string `json:"source"`
		Type      string `json:"type"`
		ProjectID string `json:"project_id"`
		SHA512    string `json:"sha512"`
	}
	ext := extensions[s.Loader]
	var elsewhere []held
	var group sync.WaitGroup
	turns := make(chan struct{}, 8)
	failed := make(chan error, len(have)+1)
	for _, h := range have {
		switch h.Source {
		case "":
		case "modkitsu":
			group.Go(func() {
				turns <- struct{}{}
				defer func() { <-turns }()
				n, err := a.content.best(ctx, s, h.Source, h.ProjectID)
				if err != nil && !errors.Is(err, httpx.ErrNotFound) {
					failed <- err
				}
				offer(h, n)
			})
		default:
			elsewhere = append(elsewhere, held{h.Source, ext.kind, h.ProjectID, h.SHA512})
		}
	}
	if len(elsewhere) > 0 {
		var found struct {
			Items []struct {
				Source  string         `json:"source"`
				Version contentRelease `json:"version"`
			} `json:"items"`
		}
		// One question for everything of other sites.
		err := a.content.call(ctx, http.MethodPost, a.content.search+"/v1/content/updates",
			map[string]any{"game_version": s.GameVersion, "loaders": ext.loaders, "items": elsewhere}, &found)
		if err != nil {
			failed <- err
		}
		for _, n := range found.Items {
			for _, h := range have {
				if h.Source == n.Source && h.ProjectID == n.Version.ProjectID {
					offer(h, n.Version)
				}
			}
		}
	}
	group.Wait()
	select {
	case err := <-failed:
		return upstreamError(err)
	default:
	}
	slices.SortFunc(out, func(a, b contentUpdate) int { return strings.Compare(a.File, b.File) })
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": out, "next_cursor": nil})
	return nil
}
