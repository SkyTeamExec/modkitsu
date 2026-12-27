package main

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/UnknowUser0/modkitsu/platform/auth"
	"github.com/UnknowUser0/modkitsu/platform/event"
	"github.com/UnknowUser0/modkitsu/platform/httpx"
)

var (
	slugPattern    = regexp.MustCompile(`^[a-z0-9-]{3,64}$`)
	licensePattern = regexp.MustCompile(`^[A-Za-z0-9.+-]{1,64}$`) // an SPDX id or LicenseRef-…
	sha512Pattern  = regexp.MustCompile(`^[0-9a-f]{128}$`)
	projectTypes   = []string{"mod", "plugin", "modpack", "resourcepack", "datapack", "shader"}
)

const maxMarkdown = 64 << 10 // bytes; stored raw, sanitized where it is rendered

type project struct {
	ID           uuid.UUID        `json:"id"`
	Slug         string           `json:"slug"`
	Type         string           `json:"type"`
	Title        string           `json:"title"`
	Summary      string           `json:"summary"`
	Body         string           `json:"body_md"`
	License      string           `json:"license"`
	Visibility   string           `json:"visibility"`
	Approved     bool             `json:"approved"` // needs no review by a person any more
	Icon         string           `json:"icon"`
	Gallery      []string         `json:"gallery"`
	Categories   []string         `json:"categories"`
	Featured     []string         `json:"featured_categories"`
	Disclosures  []disclosure     `json:"disclosures"`
	Organization *organizationRef `json:"organization"`
	Downloads    int64            `json:"downloads"`
	CreatedAt    time.Time        `json:"created_at"`
	UpdatedAt    time.Time        `json:"updated_at"`
	Authors      []uuid.UUID      `json:"authors,omitempty" db:"-"` // only where everybody may look
}

// listed is what appears in public listings and search: a public project with
// something to download. The visibility stays, so it returns by itself.
const listed = `visibility = 'public' AND EXISTS (SELECT 1 FROM versions v WHERE v.project_id = projects.id AND v.status = 'published')`

// approved is a project that passed its review: one of its versions was published, or it
// was copied by its owner from Modrinth.
const approved = `(projects.modrinth_id IS NOT NULL OR EXISTS (SELECT 1 FROM versions v WHERE v.project_id = projects.id AND v.published_at IS NOT NULL))`

const projectColumns = `id, slug, type, title, summary, body_md, license, visibility, ` + approved + `, coalesce(icon_blob, ''),
	ARRAY(SELECT sha512 FROM project_gallery g WHERE g.project_id = projects.id ORDER BY created_at, sha512),
	ARRAY(SELECT tag_id FROM project_tags t WHERE t.project_id = projects.id AND kind = 'category' ORDER BY NOT featured, tag_id),
	ARRAY(SELECT tag_id FROM project_tags t WHERE t.project_id = projects.id AND kind = 'category' AND featured ORDER BY tag_id),
	(SELECT coalesce(json_agg(json_build_object('id', tag_id, 'note', note) ORDER BY g.position, tag_id), '[]') FROM project_tags t
		JOIN tags g ON g.kind = t.kind AND g.id = tag_id WHERE t.project_id = projects.id AND t.kind = 'disclosure'),
	(SELECT json_build_object('id', o.id, 'slug', o.slug, 'name', o.name, 'icon', coalesce(o.icon_blob, ''))
		FROM organizations o WHERE o.id = projects.organization_id),
	downloads, created_at, updated_at`

func loadProject(ctx context.Context, q querier, where string, args ...any) (project, error) {
	rows, _ := q.Query(ctx, "SELECT "+projectColumns+" FROM (SELECT * FROM projects WHERE deleted_at IS NULL) projects WHERE "+where, args...)
	p, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[project])
	if errors.Is(err, pgx.ErrNoRows) {
		err = httpx.ErrNotFound
	}
	return p, err
}

// text checks a single line or a Markdown body: valid, without NUL, within bounds.
func text(s string, minRunes, maxRunes int) bool {
	n := utf8.RuneCountInString(s)
	return utf8.ValidString(s) && !strings.ContainsRune(s, 0) && n >= minRunes && n <= maxRunes
}

type projectFields struct {
	Title   string `json:"title"`
	Summary string `json:"summary"`
	Body    string `json:"body_md"`
	License string `json:"license"`
}

func (f projectFields) check() error {
	switch {
	case !text(f.Title, 1, 100):
		return httpx.Invalid("invalid_title", "title must be 1 to 100 characters")
	case !text(f.Summary, 1, 300):
		return httpx.Invalid("invalid_summary", "summary must be 1 to 300 characters")
	case len(f.Body) > maxMarkdown || !text(f.Body, 0, maxMarkdown):
		return httpx.Invalid("invalid_body", "body_md must be at most 64 KiB")
	case !licensePattern.MatchString(f.License):
		return httpx.Invalid("invalid_license", "license must be an SPDX identifier or LicenseRef-…")
	}
	return nil
}

func (a *api) createProject(w http.ResponseWriter, r *http.Request) error {
	in, ok := httpx.DecodeJSON[struct {
		Slug         string     `json:"slug"`
		Type         string     `json:"type"`
		Organization *uuid.UUID `json:"organization_id,omitempty"`
		projectFields
	}](w, r)
	if !ok {
		return nil
	}
	if in.Organization != nil && caller(r).Token {
		return httpx.ErrForbidden // organizations are managed in a session only
	}
	key, err := httpx.IdempotencyKey(r)
	if err != nil {
		return err
	}
	switch {
	case !slugPattern.MatchString(in.Slug):
		return httpx.Invalid("invalid_slug", "slug must be 3 to 64 of a-z, 0-9 and -")
	case !slices.Contains(projectTypes, in.Type):
		return httpx.Invalid("invalid_type", "type must be one of "+strings.Join(projectTypes, ", "))
	}
	if err := in.check(); err != nil {
		return err
	}
	if err := a.freeAtModrinth(r.Context(), in.Slug, ""); err != nil {
		return err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	var p project
	var replay bool
	err = pgx.BeginFunc(r.Context(), a.pool, func(tx pgx.Tx) error {
		if id, replay, err = idempotent(r, tx, key, in, id); err != nil {
			return err
		}
		if !replay {
			if in.Organization != nil {
				// Locked, so that a role taken away meanwhile counts. The same role brings a finished project in.
				if _, role, err := loadOrganization(r.Context(), tx, "id = $1 FOR UPDATE", *in.Organization, caller(r).UserID); err != nil {
					return err
				} else if role < maintainer {
					return httpx.ErrForbidden
				}
			}
			if _, err := tx.Exec(r.Context(), `INSERT INTO projects (id, slug, type, title, summary, body_md, license, organization_id)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`, id, in.Slug, in.Type, in.Title, in.Summary, in.Body, in.License, in.Organization); err != nil {
				return err
			}
			if _, err := tx.Exec(r.Context(), `INSERT INTO project_members (project_id, user_id, role, share_bps, accepted)
				VALUES ($1, $2, 'owner', 10000, true)`, id, caller(r).UserID); err != nil {
				return err
			}
			if err := changed(r.Context(), tx, id); err != nil {
				return err
			}
		}
		p, err = loadProject(r.Context(), tx, "id = $1", id)
		return err
	})
	switch {
	case uniqueViolation(err):
		return httpx.Conflict("slug_taken", "this slug is already in use")
	case err != nil:
		return err
	}
	status := http.StatusCreated
	if replay {
		status = http.StatusOK
	}
	httpx.WriteJSON(w, status, p)
	return nil
}

type projectData struct {
	ProjectID uuid.UUID `json:"project_id"`
}

// changed records that a project differs from what search has indexed.
func changed(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	if _, err := tx.Exec(ctx, "UPDATE projects SET updated_at = now() WHERE id = $1", id); err != nil {
		return err
	}
	_, err := event.Enqueue(ctx, tx, projectChanged, projectData{id})
	return err
}

func (a *api) getProject(w http.ResponseWriter, r *http.Request) error {
	// Moderation and events know projects by id. An id wins over a slug that looks
	// like one, so nobody can pose as another project.
	where, args := "slug = $1", []any{r.PathValue("slug")}
	if id, err := uuid.Parse(r.PathValue("slug")); err == nil {
		where, args = "slug = $1 OR id = $2 ORDER BY id = $2 DESC LIMIT 1", append(args, id)
	}
	p, err := loadProject(r.Context(), a.pool, where, args...)
	if err != nil {
		return err
	}
	role, err := memberRole(r.Context(), a.pool, p.ID, caller(r).UserID)
	if err != nil {
		return err
	}
	if !visible(p.Visibility, role, caller(r)) {
		return httpx.ErrNotFound
	}
	one := []project{p}
	if err := addAuthors(r.Context(), a.pool, one, func(p *project) *project { return p }); err != nil {
		return err
	}
	// Everybody sees who made it. The team also sees what it may do; nobody else
	// learns that roles exist.
	out := struct {
		project
		MemberRole string `json:"member_role,omitempty"`
	}{project: one[0]}
	for name, rank := range projectRoles {
		if rank == role {
			out.MemberRole = name
		}
	}
	httpx.WriteJSON(w, http.StatusOK, out)
	return nil
}

func (a *api) listProjects(w http.ResponseWriter, r *http.Request) error {
	if ids := r.URL.Query()["id"]; len(ids) > 0 {
		return a.projectsByID(w, r, ids)
	}
	limit, err := pageSize(r)
	if err != nil {
		return err
	}
	kind, order := r.URL.Query().Get("type"), r.URL.Query().Get("sort")
	only := filter{kind: kind}
	for name, field := range map[string]**uuid.UUID{"member": &only.member, "organization": &only.organization, "depends_on": &only.dependsOn} {
		if raw := r.URL.Query().Get(name); raw != "" {
			id, err := uuid.Parse(raw)
			if err != nil {
				return httpx.Invalid("invalid_"+name, name+" must be an id")
			}
			*field = &id
		}
	}
	switch {
	case kind != "" && !slices.Contains(projectTypes, kind):
		return httpx.Invalid("invalid_type", "type must be one of "+strings.Join(projectTypes, ", "))
	case order == "trending":
		return a.trending(w, r, only, limit)
	case order != "" && order != "updated":
		return httpx.Invalid("invalid_sort", "sort must be updated or trending")
	}
	// The first page starts after everything.
	at, id := time.Date(9999, 1, 1, 0, 0, 0, 0, time.UTC), uuid.Max
	if c := r.URL.Query().Get("cursor"); c != "" {
		if at, id, err = decodeCursor(c); err != nil {
			return httpx.Invalid("invalid_cursor", "cursor is not one this list returned")
		}
	}
	rows, _ := a.pool.Query(r.Context(), "SELECT "+projectColumns+` FROM projects
		WHERE `+listed+` AND `+chosen+` AND (updated_at, id) < ($5, $6) ORDER BY updated_at DESC, id DESC LIMIT $7`, append(only.args(), at, id, limit+1)...)
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[project])
	if err != nil {
		return err
	}
	if err := addAuthors(r.Context(), a.pool, items, func(p *project) *project { return p }); err != nil {
		return err
	}
	page(w, items, limit, func(p project) string {
		return base64.RawURLEncoding.EncodeToString([]byte(p.UpdatedAt.UTC().Format(time.RFC3339Nano) + " " + p.ID.String()))
	})
	return nil
}

// projectsByID gives the public and unlisted ones of up to a hundred projects, in no
// particular order: for lists that another service keeps, which hold ids only.
func (a *api) projectsByID(w http.ResponseWriter, r *http.Request, given []string) error {
	if len(given) > 100 {
		return httpx.Invalid("invalid_id", "at most 100 ids")
	}
	ids := make([]uuid.UUID, len(given))
	for i, raw := range given {
		var err error
		if ids[i], err = uuid.Parse(raw); err != nil {
			return httpx.Invalid("invalid_id", "id must be an id")
		}
	}
	rows, _ := a.pool.Query(r.Context(), "SELECT "+projectColumns+" FROM projects WHERE id = ANY($1) AND visibility IN ('public', 'unlisted')", ids)
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[project])
	if err != nil {
		return err
	}
	if err := addAuthors(r.Context(), a.pool, items, func(p *project) *project { return p }); err != nil {
		return err
	}
	page(w, items, len(items), nil)
	return nil
}

// addAuthors fills in who works on each project of a public list, owners first.
func addAuthors[T any](ctx context.Context, q querier, items []T, of func(*T) *project) error {
	at := map[uuid.UUID]*project{}
	ids := make([]uuid.UUID, len(items))
	for i := range items {
		p := of(&items[i])
		p.Authors = []uuid.UUID{}
		at[p.ID], ids[i] = p, p.ID
	}
	rows, _ := q.Query(ctx, `SELECT project_id, user_id FROM project_members WHERE project_id = ANY($1) AND accepted AND role <> 'viewer'
		ORDER BY CASE role WHEN 'owner' THEN 1 WHEN 'maintainer' THEN 2 ELSE 3 END, user_id`, ids)
	var id, user uuid.UUID
	_, err := pgx.ForEachRow(rows, []any{&id, &user}, func() error {
		at[id].Authors = append(at[id].Authors, user)
		return nil
	})
	return err
}

type filter struct {
	kind                            string
	member, organization, dependsOn *uuid.UUID
}

func (f filter) args() []any { return []any{f.kind, f.member, f.organization, f.dependsOn} }

// chosen narrows a public list to a type ($1), to what a person ($2) works on, to
// an organization ($3), and to what a published version connects to a project ($4).
// Who only looks at drafts (viewer) does not work on it, and what cannot run
// together with a project is not built on it.
const chosen = `($1 = '' OR type = $1) AND ($2::uuid IS NULL OR
	id IN (SELECT project_id FROM project_members WHERE user_id = $2 AND accepted AND role <> 'viewer'))
	AND ($3::uuid IS NULL OR organization_id = $3) AND ($4::uuid IS NULL OR id IN (SELECT v.project_id FROM version_dependencies d
		JOIN versions v ON v.id = d.version_id WHERE d.target_project_id = $4 AND d.kind <> 'incompatible' AND v.status = 'published'))`

// trending lists what was downloaded most in the last seven closed days (UTC).
// It ends after one page: past the first hundred nothing is a trend.
func (a *api) trending(w http.ResponseWriter, r *http.Request, only filter, limit int) error {
	type popular struct {
		project
		Week int64 `json:"downloads_week"`
	}
	rows, _ := a.pool.Query(r.Context(), "SELECT "+projectColumns+`, week FROM projects
		JOIN (SELECT project_id, sum(downloads)::bigint AS week FROM recent_downloads
			WHERE day >= (now() AT TIME ZONE 'UTC')::date - 7 GROUP BY project_id) recent ON project_id = projects.id
		WHERE `+listed+` AND `+chosen+` ORDER BY week DESC, projects.downloads DESC, id DESC LIMIT $5`, append(only.args(), limit)...)
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[popular])
	if err != nil {
		return err
	}
	if err := addAuthors(r.Context(), a.pool, items, func(p *popular) *project { return &p.project }); err != nil {
		return err
	}
	page(w, items, limit, nil)
	return nil
}

func decodeCursor(c string) (at time.Time, id uuid.UUID, err error) {
	raw, err := base64.RawURLEncoding.DecodeString(c)
	if err != nil {
		return at, id, err
	}
	t, i, _ := strings.Cut(string(raw), " ")
	if at, err = time.Parse(time.RFC3339Nano, t); err != nil {
		return at, id, err
	}
	id, err = uuid.Parse(i)
	return at, id, err
}

func (a *api) myProjects(w http.ResponseWriter, r *http.Request) error {
	limit, err := pageSize(r)
	if err != nil {
		return err
	}
	after := uuid.Max
	if c := r.URL.Query().Get("cursor"); c != "" {
		if after, err = uuid.Parse(c); err != nil {
			return httpx.Invalid("invalid_cursor", "cursor is not one this list returned")
		}
	}
	rows, _ := a.pool.Query(r.Context(), "SELECT "+projectColumns+` FROM projects
		WHERE id IN (SELECT project_id FROM project_team WHERE user_id = $1 AND project_id < $2 ORDER BY project_id DESC LIMIT $3)
		ORDER BY id DESC`, caller(r).UserID, after, limit+1)
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[project])
	if err != nil {
		return err
	}
	page(w, items, limit, func(p project) string { return p.ID.String() })
	return nil
}

// patchProject changes content (maintainer) or visibility. Only staff hide a
// project or lift that, and they can change nothing else.
func (a *api) patchProject(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	in, ok := httpx.DecodeJSON[struct {
		Title      *string `json:"title"`
		Summary    *string `json:"summary"`
		Body       *string `json:"body_md"`
		License    *string `json:"license"`
		Visibility *string `json:"visibility"`
		projectTags
	}](w, r)
	if !ok {
		return nil
	}
	if in.Visibility != nil && !slices.Contains([]string{"draft", "unlisted", "public", "hidden"}, *in.Visibility) {
		return httpx.Invalid("invalid_visibility", "visibility must be draft, unlisted or public")
	}
	content := in.Title != nil || in.Summary != nil || in.Body != nil || in.License != nil || in.given()
	me := caller(r)
	var p project
	err = pgx.BeginFunc(r.Context(), a.pool, func(tx pgx.Tx) error {
		var role int
		if p, role, err = authorize(r.Context(), tx, id, me, 0); err != nil {
			return err
		}
		if content && role < maintainer {
			return httpx.ErrForbidden
		}
		f := projectFields{p.Title, p.Summary, p.Body, p.License}
		for dst, src := range map[*string]*string{&f.Title: in.Title, &f.Summary: in.Summary, &f.Body: in.Body, &f.License: in.License} {
			if src != nil {
				*dst = *src
			}
		}
		if err := f.check(); err != nil {
			return err
		}
		visibility := p.Visibility
		if in.Visibility != nil {
			visibility = *in.Visibility
		}
		if err := a.checkVisibility(r.Context(), tx, p, visibility, role, me); err != nil {
			return err
		}
		if _, err := tx.Exec(r.Context(), `UPDATE projects SET title = $2, summary = $3, body_md = $4, license = $5, visibility = $6
			WHERE id = $1`, id, f.Title, f.Summary, f.Body, f.License, visibility); err != nil {
			return err
		}
		if err := in.save(r.Context(), tx, p); err != nil {
			return err
		}
		if err := changed(r.Context(), tx, id); err != nil {
			return err
		}
		// A hide or restore decided before this one must not undo it.
		if (p.Visibility == "hidden") != (visibility == "hidden") {
			if _, err := tx.Exec(r.Context(), "UPDATE projects SET hidden_changed_at = now() WHERE id = $1", id); err != nil {
				return err
			}
		}
		if err := moderated(r.Context(), tx, id, me.UserID, p.Visibility, visibility); err != nil {
			return err
		}
		p, err = loadProject(r.Context(), tx, "id = $1", id)
		return err
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, p)
	return nil
}

func (a *api) checkVisibility(ctx context.Context, tx pgx.Tx, p project, to string, role int, me auth.Principal) error {
	switch {
	case to == p.Visibility && (role >= maintainer || (to == "hidden" && staff(me))):
		return nil
	case to == "hidden" || p.Visibility == "hidden":
		if !staff(me) {
			return httpx.ErrForbidden
		}
		if to == "hidden" || to == "draft" {
			return nil
		}
		// Lifting a hide shows the project, so the rule below applies.
	case role < maintainer:
		return httpx.ErrForbidden
	case to == "draft":
		return nil
	}
	// Nothing appears on the site before one of its versions passed review.
	var published bool
	if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM versions WHERE project_id = $1 AND status = 'published')",
		p.ID).Scan(&published); err != nil {
		return err
	}
	if !published {
		return httpx.Conflict("no_published_version", "publish a version first")
	}
	return nil
}

// moderated announces and records hiding a project, or lifting that.
func moderated(ctx context.Context, tx pgx.Tx, id, actor uuid.UUID, from, to string) error {
	if from == to || (from != "hidden" && to != "hidden") {
		return nil
	}
	action := "project.restore"
	if to == "hidden" {
		action = "project.hide"
		if _, err := tx.Exec(ctx, "UPDATE projects SET visibility_before = $2 WHERE id = $1", id, from); err != nil {
			return err
		}
		if _, err := event.Enqueue(ctx, tx, projectHidden, projectData{id}); err != nil {
			return err
		}
	} else if err := republish(ctx, tx, id); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, "INSERT INTO audit_log (actor_id, action, target_id) VALUES ($1, $2, $3)", actor, action, id)
	return err
}

// deleteProject takes a project away for good. See the migration for what stays.
func (a *api) deleteProject(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	ctx, me := r.Context(), caller(r)
	err = pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		if p, _, err := authorize(ctx, tx, id, me, owner); err != nil {
			return err
		} else if p.Visibility == "hidden" {
			return httpx.Conflict("project_hidden", "moderators blocked this project; it cannot be deleted")
		}
		// The title stays for the warning to whoever downloaded a file found malicious later.
		for _, query := range []string{
			`UPDATE projects SET deleted_at = now(), visibility = 'hidden', slug = 'deleted-' || id, summary = '', body_md = '',
				icon_blob = NULL, modrinth_id = NULL, organization_id = NULL WHERE id = $1`,
			"DELETE FROM project_gallery WHERE project_id = $1",
			"DELETE FROM project_tags WHERE project_id = $1",
			"DELETE FROM project_members WHERE project_id = $1 AND NOT accepted",
			"DELETE FROM version_dependencies WHERE version_id IN (SELECT id FROM versions WHERE project_id = $1)",
			"UPDATE versions SET status = 'withdrawn', changelog_md = '' WHERE project_id = $1",
		} {
			if _, err := tx.Exec(ctx, query, id); err != nil {
				return err
			}
		}
		// file takes the files out of the public bucket, search forgets the project,
		// and moderation has nothing left to decide.
		for _, subject := range []string{projectHidden, projectDeleted} {
			if _, err := event.Enqueue(ctx, tx, subject, projectData{id}); err != nil {
				return err
			}
		}
		_, err := tx.Exec(ctx, "INSERT INTO audit_log (actor_id, action, target_id) VALUES ($1, 'project.delete', $2)", me.UserID, id)
		return err
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (a *api) deleteImage(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	sha := r.PathValue("sha512")
	err = pgx.BeginFunc(r.Context(), a.pool, func(tx pgx.Tx) error {
		if _, _, err := authorize(r.Context(), tx, id, caller(r), maintainer); err != nil {
			return err
		}
		gallery, err := tx.Exec(r.Context(), "DELETE FROM project_gallery WHERE project_id = $1 AND sha512 = $2", id, sha)
		if err != nil {
			return err
		}
		icon, err := tx.Exec(r.Context(), "UPDATE projects SET icon_blob = NULL WHERE id = $1 AND icon_blob = $2", id, sha)
		if err != nil {
			return err
		}
		if gallery.RowsAffected()+icon.RowsAffected() == 0 {
			return httpx.ErrNotFound
		}
		return changed(r.Context(), tx, id)
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
