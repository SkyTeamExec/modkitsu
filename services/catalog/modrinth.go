package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	identityv1 "github.com/UnknowUser0/modkitsu/api/proto/identity/v1"
	"github.com/UnknowUser0/modkitsu/platform/event"
	"github.com/UnknowUser0/modkitsu/platform/httpx"
)

// shortcut: only the newest versions are copied, which bounds what one request puts
// into storage and the scanner; copy the rest in a second pass once people ask.
const maxCopied = 50

var errModrinth = &httpx.Error{Status: http.StatusBadGateway, Code: "modrinth_unavailable", Detail: "Modrinth did not answer; try again in a minute"}

// errNotAtModrinth is a 404 from there, which means something only to whoever asks for it.
var errNotAtModrinth = &httpx.Error{Status: errModrinth.Status, Code: errModrinth.Code, Detail: errModrinth.Detail}

type modrinthClient struct {
	api  string // base URL
	http *http.Client
}

func (m modrinthClient) get(ctx context.Context, path string, dst any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, m.api+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "ModKitsu") // Modrinth blocks clients without a name
	res, err := m.http.Do(req)
	if err == nil {
		defer func() { _ = res.Body.Close() }()
		if res.StatusCode == http.StatusNotFound {
			return errNotAtModrinth
		} else if res.StatusCode != http.StatusOK {
			err = fmt.Errorf("status %d", res.StatusCode)
		} else {
			err = json.NewDecoder(io.LimitReader(res.Body, 32<<20)).Decode(dst)
		}
	}
	if err != nil {
		slog.WarnContext(ctx, "ask modrinth", "path", path, "error", err)
		return errModrinth
	}
	return nil
}

// freeAtModrinth refuses the slug of a project at Modrinth, so that its owner can still
// copy it under the same one. own is the project being copied, if any.
// shortcut: a slug there with a character that is not allowed here, such as my_mod, is not
// found by its form here, my-mod; ask for the variants once two projects clash that way.
func (a *api) freeAtModrinth(ctx context.Context, slug, own string) error {
	var found struct{ ID string }
	err := a.modrinth.get(ctx, "/v2/project/"+url.PathEscape(slug)+"/check", &found)
	switch {
	case errors.Is(err, errNotAtModrinth) || (err == nil && found.ID == own):
		return nil
	case err != nil:
		return err // a clash could not be undone later
	}
	return httpx.Conflict("slug_at_modrinth", "a project at Modrinth has this slug; if it is yours, copy it from Modrinth")
}

type modrinthMember struct {
	User    struct{ ID string }
	IsOwner bool `json:"is_owner"`
}

type modrinthProject struct {
	ID, Slug, Title, Description, Body, Team, Organization string

	Type       string `json:"project_type"`
	Loaders    []string
	ClientSide string `json:"client_side"`
	ServerSide string `json:"server_side"`
	License    struct{ ID string }
	Categories []string
	More       []string `json:"additional_categories"`
	Icon       string   `json:"icon_url"`
	RawIcon    string   `json:"raw_icon_url"` // as uploaded; the other one is scaled down
	Gallery    []struct {
		URL      string
		Raw      string `json:"raw_url"`
		Featured bool
	}
	Downloads, Followers int64
	Updated              time.Time
}

type modrinthFile struct {
	Hashes        struct{ SHA512 string }
	URL, Filename string
	Primary       bool
	Size          int64
}

type modrinthVersion struct {
	Number       string   `json:"version_number"`
	Channel      string   `json:"version_type"`
	GameVersions []string `json:"game_versions"`
	Loaders      []string
	Changelog    string
	Published    time.Time `json:"date_published"`
	Files        []modrinthFile
	Dependencies []struct {
		ProjectID string `json:"project_id"`
		Kind      string `json:"dependency_type"`
	}
}

// ownProjects are the projects the caller owns at Modrinth, themselves or as the owner of an
// organization. Being on a team does not make somebody else's work theirs to copy.
func (a *api) ownProjects(ctx context.Context, user uuid.UUID) ([]modrinthProject, error) {
	who, err := a.identity.GetModrinthID(ctx, &identityv1.GetModrinthIDRequest{UserId: user.String()})
	if err != nil {
		return nil, err
	}
	if who.ModrinthId == "" {
		return nil, httpx.Conflict("modrinth_not_linked", "link your Modrinth account in the settings first")
	}
	var all []modrinthProject
	if err := a.modrinth.get(ctx, "/v2/user/"+url.PathEscape(who.ModrinthId)+"/projects", &all); err != nil {
		return nil, err
	}
	var teams, organizations []string
	for _, p := range all {
		if p.Organization != "" {
			organizations = append(organizations, p.Organization)
		} else {
			teams = append(teams, p.Team)
		}
	}
	owned := map[string]bool{} // by project team or organization
	owns := func(id string, members []modrinthMember) {
		owned[id] = slices.ContainsFunc(members, func(m modrinthMember) bool { return m.IsOwner && m.User.ID == who.ModrinthId })
	}
	if len(teams) > 0 {
		var found [][]struct {
			Team string `json:"team_id"`
			modrinthMember
		}
		if err := a.modrinth.get(ctx, "/v3/teams?ids="+idList(teams), &found); err != nil {
			return nil, err
		}
		for _, team := range found {
			for _, m := range team {
				if !owned[m.Team] {
					owns(m.Team, []modrinthMember{m.modrinthMember})
				}
			}
		}
	}
	if len(organizations) > 0 {
		var found []struct {
			ID      string
			Members []modrinthMember
		}
		if err := a.modrinth.get(ctx, "/v3/organizations?ids="+idList(organizations), &found); err != nil {
			return nil, err
		}
		for _, o := range found {
			owns(o.ID, o.Members)
		}
	}
	return slices.DeleteFunc(all, func(p modrinthProject) bool { return !owned[cmp.Or(p.Organization, p.Team)] }), nil
}

func idList(ids []string) string {
	b, _ := json.Marshal(distinct(ids))
	return url.QueryEscape(string(b))
}

// Modrinth's loaders that go by another name here. A resource or data pack needs none.
var loaderNames = map[string]string{"minecraft": "vanilla", "datapack": "vanilla"}

var pluginLoaders = []string{"bukkit", "spigot", "paper", "purpur", "folia", "sponge", "bungeecord", "waterfall", "velocity", "geyser"}

// kind is our type for the project, or nothing if there is none, as for servers.
// Modrinth calls plugins and data packs mods too and tells them apart by their loaders.
func (p modrinthProject) kind() string {
	only := func(loaders ...string) bool {
		return len(p.Loaders) > 0 && !slices.ContainsFunc(p.Loaders, func(l string) bool { return !slices.Contains(loaders, l) })
	}
	switch {
	case p.Type == "mod" && only(pluginLoaders...):
		return "plugin"
	case p.Type == "mod" && only("datapack"):
		return "datapack"
	case slices.Contains(projectTypes, p.Type):
		return p.Type
	}
	return ""
}

func (p modrinthProject) side() string {
	switch {
	case p.ServerSide == "unsupported":
		return "client"
	case p.ClientSide == "unsupported":
		return "server"
	}
	return "both"
}

var (
	notInSlug    = regexp.MustCompile(`[^a-z0-9-]+`)
	notInVersion = regexp.MustCompile(`[^A-Za-z0-9._+-]+`)
	notInLicense = regexp.MustCompile(`[^A-Za-z0-9.+-]+`)
)

func cut(s string, runes int) string {
	if r := []rune(s); len(r) > runes {
		return string(r[:runes])
	}
	return s
}

// markdown makes a text fit; what is too long loses its end.
func markdown(s string) string {
	s = strings.ReplaceAll(strings.ToValidUTF8(s, ""), "\x00", "")
	return strings.ToValidUTF8(s[:min(len(s), maxMarkdown)], "")
}

func (p modrinthProject) fields() projectFields {
	license := p.License.ID
	if !licensePattern.MatchString(license) {
		// Such as "MIT OR Apache-2.0", which is not one identifier.
		license = cut("LicenseRef-"+strings.Trim(notInLicense.ReplaceAllString(license, "-"), "-"), 64)
	}
	return projectFields{Title: cut(p.Title, 100), Summary: cut(cmp.Or(p.Description, p.Title), 300), Body: markdown(p.Body), License: license}
}

// copied is a version ready to be made here.
type copied struct {
	in    versionInput
	files []modrinthFile
	needs map[string]string // kind of dependency by Modrinth project
}

// convert picks the newest versions that can exist here, oldest first, and names the
// Minecraft versions nobody has added to ModKitsu yet.
func convert(p modrinthProject, versions []modrinthVersion, games, loaders map[string]bool) (out []copied, unknown []string) {
	slices.SortStableFunc(versions, func(a, b modrinthVersion) int { return b.Published.Compare(a.Published) })
	taken := map[string]bool{}
	for _, v := range versions {
		c := copied{needs: map[string]string{}}
		c.in = versionInput{Channel: v.Channel, Side: p.side(), Changelog: markdown(v.Changelog)}
		for _, g := range v.GameVersions {
			if games[g] {
				c.in.GameVersions = append(c.in.GameVersions, g)
			} else {
				unknown = append(unknown, g)
			}
		}
		for _, l := range v.Loaders {
			if l = cmp.Or(loaderNames[l], l); loaders[l] {
				c.in.Loaders = append(c.in.Loaders, l)
			}
		}
		for _, f := range v.Files {
			// Signatures and the like have no place here.
			if slices.Contains([]string{".jar", ".zip", ".mrpack"}, strings.ToLower(path.Ext(f.Filename))) && len(c.files) < maxFiles {
				c.files = append(c.files, f)
			}
		}
		for _, d := range v.Dependencies {
			if d.ProjectID != "" && len(c.needs) < maxDependencies {
				c.needs[d.ProjectID] = d.Kind
			}
		}
		// Modrinth lets the builds for two loaders share a number.
		number := strings.TrimLeft(notInVersion.ReplaceAllString(v.Number, "-"), "._+-")
		c.in.Number = cut(number, 64)
		if taken[c.in.Number] && len(c.in.Loaders) > 0 {
			c.in.Number = cut(number, 30) + "-" + c.in.Loaders[0]
		}
		for n := 2; taken[c.in.Number]; n++ {
			c.in.Number = cut(number, 30) + "-" + strconv.Itoa(n)
		}
		if len(c.files) == 0 || c.in.check() != nil {
			continue
		}
		taken[c.in.Number] = true
		if out = append(out, c); len(out) == maxCopied {
			break
		}
	}
	slices.Reverse(out)
	return out, append([]string{}, distinct(unknown)...)
}

type modrinthItem struct {
	ID      string `json:"id"`
	Slug    string `json:"slug"` // one that is allowed here
	Title   string `json:"title"`
	Summary string `json:"summary"`
	Type    string `json:"type"`
	Copy    string `json:"copied_to"` // slug of the project here, if it was copied

	// What they are at Modrinth; the addresses of the pictures too.
	Icon       string    `json:"icon_url"`
	Picture    string    `json:"picture_url"`
	Loaders    []string  `json:"loaders"`
	Categories []string  `json:"categories"`
	Downloads  int64     `json:"downloads"`
	Followers  int64     `json:"followers"`
	Updated    time.Time `json:"updated_at"`
}

func (a *api) listModrinth(w http.ResponseWriter, r *http.Request) error {
	projects, err := a.ownProjects(r.Context(), caller(r).UserID)
	if err != nil {
		return err
	}
	ids := make([]string, len(projects))
	for i, p := range projects {
		ids[i] = p.ID
	}
	rows, _ := a.pool.Query(r.Context(), "SELECT modrinth_id, slug FROM projects WHERE modrinth_id = ANY($1)", ids)
	copies := map[string]string{}
	var id, slug string
	if _, err := pgx.ForEachRow(rows, []any{&id, &slug}, func() error { copies[id] = slug; return nil }); err != nil {
		return err
	}
	loaders, err := tagSet(r.Context(), a.pool, "loader")
	if err != nil {
		return err
	}
	categories, err := tagSet(r.Context(), a.pool, "category")
	if err != nil {
		return err
	}
	items := []modrinthItem{}
	for _, p := range projects {
		if kind := p.kind(); kind != "" {
			slug := strings.Trim(notInSlug.ReplaceAllString(strings.ToLower(p.Slug), "-"), "-")
			items = append(items, modrinthItem{p.ID, slug, p.Title, p.Description, kind, copies[p.ID], cmp.Or(p.Icon, p.RawIcon), p.cover(),
				thoseIn(p.loaders(), loaders), thoseIn(p.categories(), categories), p.Downloads, p.Followers, p.Updated})
		}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
	return nil
}

// fetchData asks file to fetch something from Modrinth; without a version it is a picture.
type fetchData struct {
	ProjectID uuid.UUID  `json:"project_id"`
	VersionID *uuid.UUID `json:"version_id"`
	UserID    uuid.UUID  `json:"user_id"`
	Purpose   string     `json:"purpose"`
	URL       string     `json:"url"`
	Filename  string     `json:"filename"`
	SHA512    string     `json:"sha512"` // of files only
	Size      int64      `json:"size_bytes"`
	Primary   bool       `json:"primary"`
}

func (a *api) copyModrinth(w http.ResponseWriter, r *http.Request) error {
	in, ok := httpx.DecodeJSON[struct {
		Slug string `json:"slug"`
	}](w, r)
	if !ok {
		return nil
	}
	if !slugPattern.MatchString(in.Slug) {
		return httpx.Invalid("invalid_slug", "slug must be 3 to 64 of a-z, 0-9 and -")
	}
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(time.Minute)) // Modrinth answers five times
	ctx, me := r.Context(), caller(r).UserID
	projects, err := a.ownProjects(ctx, me)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(projects, func(p modrinthProject) bool { return p.ID == r.PathValue("modrinth_id") })
	if i < 0 {
		return httpx.ErrNotFound // also for what exists, but is somebody else's
	}
	p := projects[i]
	if err := a.freeAtModrinth(ctx, in.Slug, p.ID); err != nil {
		return err
	}
	kind, fields := p.kind(), p.fields()
	if kind == "" {
		return httpx.Invalid("invalid_type", "ModKitsu has no such type of project")
	}
	if err := fields.check(); err != nil {
		return err
	}
	var versions []modrinthVersion
	if err := a.modrinth.get(ctx, "/v2/project/"+url.PathEscape(p.ID)+"/version", &versions); err != nil {
		return err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	var made []copied
	var unknown []string
	var project project
	err = pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO projects (id, slug, type, title, summary, body_md, license, modrinth_id)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`, id, in.Slug, kind, fields.Title, fields.Summary, fields.Body, fields.License, p.ID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO project_members (project_id, user_id, role, share_bps, accepted)
			VALUES ($1, $2, 'owner', 10000, true)`, id, me); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO project_tags (project_id, kind, tag_id) SELECT $1, kind, id FROM tags
			WHERE kind = 'category' AND id = ANY($2) AND (cardinality(types) = 0 OR $3 = ANY(types))`, id, p.categories(), kind); err != nil {
			return err
		}
		games, err := tagSet(ctx, tx, "game_version")
		if err != nil {
			return err
		}
		loaders, err := tagSet(ctx, tx, "loader")
		if err != nil {
			return err
		}
		made, unknown = convert(p, versions, games, loaders)
		for _, c := range made {
			if err := a.copyVersion(r, tx, id, c); err != nil {
				return err
			}
		}
		for _, f := range p.pictures() {
			f.ProjectID, f.UserID = id, me
			if _, err := event.Enqueue(ctx, tx, fetchRequested, f); err != nil {
				return err
			}
		}
		if err := changed(ctx, tx, id); err != nil {
			return err
		}
		project, err = loadProject(ctx, tx, "id = $1", id)
		return err
	})
	if e, ok := errors.AsType[*pgconn.PgError](err); ok && uniqueViolation(err) {
		if e.ConstraintName == "projects_modrinth_id_key" {
			return httpx.Conflict("already_copied", "this project was copied before")
		}
		return httpx.Conflict("slug_taken", "this slug is already in use")
	} else if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{"project": project, "versions": len(made),
		"left_out": len(versions) - len(made), "unknown_game_versions": unknown})
	return nil
}

func (a *api) copyVersion(r *http.Request, tx pgx.Tx, project uuid.UUID, c copied) error {
	ctx, me := r.Context(), caller(r).UserID
	// Only what is here too, and what the caller may see, can be named.
	for modrinthID, kind := range c.needs {
		if !slices.Contains(kinds, kind) {
			continue
		}
		d := dependency{Kind: kind}
		err := tx.QueryRow(ctx, `SELECT id FROM projects p WHERE modrinth_id = $1 AND id <> $2 AND (visibility IN ('public', 'unlisted')
			OR EXISTS (SELECT 1 FROM project_team m WHERE m.project_id = p.id AND m.user_id = $3))`, modrinthID, project, me).Scan(&d.ProjectID)
		if err == nil {
			c.in.Dependencies = append(c.in.Dependencies, d)
		} else if !isNoRows(err) {
			return err
		}
	}
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	if err := insertVersion(ctx, tx, r, id, project, c.in); err != nil {
		return err
	}
	for _, f := range c.files {
		if _, err := event.Enqueue(ctx, tx, fetchRequested, fetchData{project, &id, me, "file", f.URL, f.Filename, f.Hashes.SHA512, f.Size, f.Primary}); err != nil {
			return err
		}
	}
	return nil
}

// Modrinth's categories that go by another name here.
var categoryNames = map[string]string{"worldgen": "world-generation", "decoration": "building", "gui": "interface",
	"simplistic": "simple", "8x-": "8x-or-lower", "512x+": "512x-or-higher",
	"low": "low-impact", "medium": "medium-impact", "high": "high-impact"}

func (p modrinthProject) categories() []string {
	ids := slices.Concat([]string{}, p.Categories, p.More)
	for i, id := range ids {
		ids[i] = cmp.Or(categoryNames[id], id)
	}
	return ids
}

func (p modrinthProject) loaders() []string {
	names := make([]string, len(p.Loaders))
	for i, l := range p.Loaders {
		names[i] = cmp.Or(loaderNames[l], l)
	}
	return names
}

func thoseIn(ids []string, tags map[string]bool) []string {
	return slices.DeleteFunc(append([]string{}, distinct(ids)...), func(id string) bool { return !tags[id] })
}

// cover is the picture its owner put first, or else the first there is.
func (p modrinthProject) cover() string {
	if len(p.Gallery) == 0 {
		return ""
	}
	g := p.Gallery[0]
	for _, other := range p.Gallery {
		if other.Featured {
			g = other
			break
		}
	}
	return cmp.Or(g.Raw, g.URL)
}

func (p modrinthProject) pictures() (out []fetchData) {
	if icon := cmp.Or(p.RawIcon, p.Icon); icon != "" {
		out = append(out, fetchData{Purpose: "icon", URL: icon})
	}
	for _, g := range p.Gallery[:min(len(p.Gallery), maxGallery)] {
		out = append(out, fetchData{Purpose: "gallery", URL: cmp.Or(g.Raw, g.URL)})
	}
	return out
}

func tagSet(ctx context.Context, q querier, kind string) (map[string]bool, error) {
	rows, _ := q.Query(ctx, "SELECT id FROM tags WHERE kind = $1", kind)
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	set := make(map[string]bool, len(ids))
	for _, id := range ids {
		set[id] = true
	}
	return set, err
}
