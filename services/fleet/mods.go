package main

// The mods a player needs to join a server: what is really in its folders, recognised by content.
// A file that somebody put there by hand may be anything, whatever its name says.

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/UnknowUser0/modkitsu/platform/httpx"
	"github.com/UnknowUser0/modkitsu/platform/nodeproto"
)

const modsKept = time.Minute // before a node is asked again

var sumPattern = regexp.MustCompile(`^[0-9a-f]{128}$`)

type knownFile struct {
	SHA512     string `json:"sha512"`
	Source     string `json:"source"` // empty: no site knows it
	ProjectID  string `json:"project_id"`
	VersionID  string `json:"version_id"`
	Title      string `json:"title"`
	Icon       string `json:"icon"`
	Slug       string `json:"slug"`
	Version    string `json:"version"`
	ClientSide string `json:"client_side"`  // "unsupported": only for servers
	URL        string `json:"url" db:"url"` // empty for one of no site, or if its site does not let others hand it out
}

type neededMod struct {
	File string `json:"file"`
	Size int64  `json:"size"`
	// ClientOnly: the server itself does not load it.
	ClientOnly bool `json:"client_only"`
	knownFile
}

type modsRead struct {
	mu    sync.Mutex
	at    time.Time
	items []neededMod
}

// modsOf reads the folders of a server, at most once in a while however many ask.
func (a *api) modsOf(ctx context.Context, s gameServer) ([]neededMod, error) {
	if !extensions[s.Loader].players() {
		return []neededMod{}, nil // plugins need nothing of the player
	}
	v, _ := a.mods.LoadOrStore(s.ID, &modsRead{})
	have := v.(*modsRead)
	have.mu.Lock()
	defer have.mu.Unlock()
	if time.Since(have.at) < modsKept {
		return have.items, nil
	}
	ctx = context.WithoutCancel(ctx) // the others wait for the same answer
	files, clientOnly := []nodeproto.FileSum{}, map[string]bool{}
	for _, folder := range []string{"mods", clientFolder} {
		some, err := folderOf[nodeproto.FileSum](ctx, a, s, s.OwnerID, "sums", folder)
		if err != nil {
			return nil, err
		}
		for _, f := range some {
			// A player has one folder: what the server loads goes before.
			there := slices.ContainsFunc(files, func(h nodeproto.FileSum) bool { return h.Name == f.Name || h.SHA512 == f.SHA512 })
			if jarName.MatchString(f.Name) && sumPattern.MatchString(f.SHA512) && !there {
				files, clientOnly[f.Name] = append(files, f), folder == clientFolder
			}
		}
	}
	known, err := a.recognise(ctx, files)
	if err != nil {
		return nil, err
	}
	items := []neededMod{}
	for _, f := range files {
		k := known[f.SHA512]
		k.SHA512 = f.SHA512
		if clientOnly[f.Name] && k.ClientSide == "unsupported" {
			k.ClientSide = "optional" // whoever put it there knows better
		}
		items = append(items, neededMod{f.Name, f.Size, clientOnly[f.Name], k})
	}
	have.at, have.items = time.Now(), items
	return items, nil
}

// recognise asks the three sites for files that were not asked for yet, or a day ago in vain.
func (a *api) recognise(ctx context.Context, files []nodeproto.FileSum) (map[string]knownFile, error) {
	out := map[string]knownFile{}
	var sums []string
	for _, f := range files {
		sums = append(sums, f.SHA512)
	}
	rows, _ := a.pool.Query(ctx, `SELECT sha512, source, project_id, version_id, title, icon, slug, version, client_side, url FROM known_files
		WHERE sha512 = ANY($1) AND (source <> '' AND seen_at > now() - interval '30 days' OR seen_at > now() - interval '1 day')`, sums)
	seen, err := pgx.CollectRows(rows, pgx.RowToStructByName[knownFile])
	if err != nil {
		return nil, err
	}
	for _, k := range seen {
		out[k.SHA512] = k
	}
	files = slices.DeleteFunc(slices.Clone(files), func(f nodeproto.FileSum) bool { _, ok := out[f.SHA512]; return ok })
	for some := range slices.Chunk(files, 100) {
		found, err := a.content.recognise(ctx, some)
		if err != nil {
			// Whoever joins is asked about files that nobody could look up now, rather than kept out.
			slog.WarnContext(ctx, "mods of a server not looked up", "error", err)
		}
		for _, f := range some {
			k, ok := found[f.SHA512]
			if !ok && err != nil {
				continue // asked again soon
			}
			k.SHA512 = f.SHA512
			out[f.SHA512] = k
			if _, err := a.pool.Exec(ctx, `INSERT INTO known_files (sha512, source, project_id, version_id, title, icon, slug, version, client_side, url)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10) ON CONFLICT (sha512) DO UPDATE SET source = excluded.source, project_id = excluded.project_id,
				version_id = excluded.version_id, title = excluded.title, icon = excluded.icon, slug = excluded.slug, version = excluded.version,
				client_side = excluded.client_side, url = excluded.url, seen_at = now()`, k.SHA512, k.Source, k.ProjectID, k.VersionID,
				clip(k.Title, 200), clip(k.Icon, 2000), clip(k.Slug, 200), clip(k.Version, 200), k.ClientSide, k.URL); err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

// recognise asks our own catalog first, then the other sites. What it found is right even with an error.
func (c contentAPI) recognise(ctx context.Context, files []nodeproto.FileSum) (map[string]knownFile, error) {
	out := map[string]knownFile{}
	var sums []string
	prints := map[string]uint32{}
	for _, f := range files {
		sums, prints[f.SHA512] = append(sums, f.SHA512), f.Fingerprint
	}
	var ours struct {
		Items []struct {
			SHA512    string `json:"sha512"`
			ProjectID string `json:"project_id"`
			VersionID string `json:"version_id"`
			Number    string `json:"version_number"`
			Side      string `json:"side"`
		} `json:"items"`
	}
	failed := c.call(ctx, http.MethodPost, c.catalog+"/v1/files/lookup", map[string]any{"sha512s": sums}, &ours)
	for _, m := range ours.Items {
		var about contentAbout
		if err := c.call(ctx, http.MethodGet, c.address("modkitsu", "projects", m.ProjectID), nil, &about); err != nil {
			failed = errors.Join(failed, err)
			continue
		}
		side := ""
		if m.Side == "server" {
			side = "unsupported"
		}
		out[m.SHA512] = knownFile{Source: "modkitsu", ProjectID: m.ProjectID, VersionID: m.VersionID, Title: about.Title, Icon: about.Icon, Slug: about.Slug,
			Version: m.Number, ClientSide: side, URL: c.site + "/v1/versions/" + url.PathEscape(m.VersionID) + "/download?sha512=" + m.SHA512}
	}
	var theirs struct {
		Items []struct {
			Source  string `json:"source"`
			SHA512  string `json:"sha512"`
			Project struct {
				contentAbout
				ClientSide string `json:"client_side"`
			} `json:"project"`
			Version contentRelease `json:"version"`
		} `json:"items"`
	}
	failed = errors.Join(failed, c.call(ctx, http.MethodPost, c.search+"/v1/content/lookup", map[string]any{"sha512s": sums, "fingerprints": prints}, &theirs))
	for _, m := range theirs.Items {
		if _, ok := out[m.SHA512]; ok {
			continue
		}
		k := knownFile{Source: m.Source, ProjectID: m.Project.ID, VersionID: m.Version.ID, Title: m.Project.Title, Icon: m.Project.Icon, Slug: m.Project.Slug,
			Version: m.Version.Number, ClientSide: m.Project.ClientSide}
		for _, f := range m.Version.Files {
			// CurseForge names one file and no such hash.
			if f.SHA512 == m.SHA512 || f.SHA512 == "" && len(m.Version.Files) == 1 {
				k.URL = f.URL
			}
		}
		out[m.SHA512] = k
	}
	return out, failed
}

func (a *api) listMods(w http.ResponseWriter, r *http.Request) error {
	p, err := a.playableBy(r)
	if err != nil {
		return err
	}
	patient(w, 2*time.Minute)
	items, err := a.modsOf(r.Context(), p.server())
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "next_cursor": nil})
	return nil
}

func (p playable) server() gameServer {
	return gameServer{ID: p.ID, NodeID: p.NodeID, OwnerID: p.OwnerID, Loader: p.Loader}
}

// downloadMod hands out a file that no site has, straight from the server.
func (a *api) downloadMod(w http.ResponseWriter, r *http.Request) error {
	p, err := a.playableBy(r)
	if err != nil {
		return err
	}
	if !p.MayJoin {
		return errForbidden
	}
	items, err := a.modsOf(r.Context(), p.server())
	if err != nil {
		return err
	}
	i := slices.IndexFunc(items, func(m neededMod) bool { return m.SHA512 == r.PathValue("sha512") && m.Source == "" })
	if i < 0 {
		return httpx.ErrNotFound // also for one that has a site: it is got there
	}
	return a.passOn(w, r, p.server(), nodeproto.FileSend, extensions[p.Loader].in(items[i].ClientOnly)+"/"+items[i].File)
}
