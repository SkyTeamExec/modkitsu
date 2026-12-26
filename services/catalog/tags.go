package main

import (
	"context"
	"net/http"
	"regexp"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/UnknowUser0/modkitsu/platform/event"
	"github.com/UnknowUser0/modkitsu/platform/httpx"
)

// The lists people choose from. Each says which ids it takes, and how to find the
// projects that use one of them ($1).
var tagKinds = map[string]struct {
	pattern *regexp.Regexp
	used    string
}{
	"loader":       {loaderPattern, "SELECT v.project_id FROM version_loaders t JOIN versions v ON v.id = t.version_id WHERE t.loader = $1"},
	"game_version": {gamePattern, "SELECT v.project_id FROM version_game_versions t JOIN versions v ON v.id = t.version_id WHERE t.game_version = $1"},
	"category":     {loaderPattern, "SELECT project_id FROM project_tags WHERE kind = 'category' AND tag_id = $1"},
	"disclosure":   {loaderPattern, "SELECT project_id FROM project_tags WHERE kind = 'disclosure' AND tag_id = $1"},
}

const (
	maxPosition = 10000
	maxFeatured = 3
)

type tag struct {
	Kind        string   `json:"kind"`
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Heading     string   `json:"heading"`
	Description string   `json:"description"`
	Icon        string   `json:"icon"`
	Types       []string `json:"types"`
	Position    int      `json:"position"`
}

const tagColumns = "kind, id, name, heading, description, icon, types, position"

func (t *tag) check() error {
	kind, ok := tagKinds[t.Kind]
	switch {
	case !ok:
		return httpx.Invalid("invalid_kind", "kind must be loader, game_version, category or disclosure")
	case !kind.pattern.MatchString(t.ID):
		return httpx.Invalid("invalid_id", "the id must be 1 to 32 small letters, digits and hyphens; a game version may also have capitals, dots and underscores")
	case !text(t.Name, 1, 50):
		return httpx.Invalid("invalid_name", "name must be 1 to 50 characters")
	case !text(t.Heading, 0, 30):
		return httpx.Invalid("invalid_heading", "heading must be at most 30 characters")
	case !text(t.Description, 0, 300):
		return httpx.Invalid("invalid_description", "description must be at most 300 characters")
	case t.Position < 0 || t.Position > maxPosition:
		return httpx.Invalid("invalid_position", "position must be 0 to 10000")
	case slices.ContainsFunc(t.Types, func(v string) bool { return !slices.Contains(projectTypes, v) }):
		return httpx.Invalid("invalid_types", "types must be project types")
	}
	slices.Sort(t.Types)
	t.Types = append([]string{}, slices.Compact(t.Types)...)
	if t.Icon != "" {
		if t.Icon, ok = cleanIcon(t.Icon); !ok {
			return httpx.Invalid("invalid_icon", "the icon must be an SVG of plain shapes with a viewBox, at most 32 KiB")
		}
	}
	return nil
}

// listTags returns all four lists: few and small enough for one answer.
func (a *api) listTags(w http.ResponseWriter, r *http.Request) error {
	rows, _ := a.pool.Query(r.Context(), "SELECT "+tagColumns+" FROM tags ORDER BY kind, position, name, id")
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[tag])
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": append([]tag{}, items...), "next_cursor": nil})
	return nil
}

func (a *api) createTag(w http.ResponseWriter, r *http.Request) error {
	t, ok := httpx.DecodeJSON[tag](w, r)
	if !ok {
		return nil
	}
	if err := t.check(); err != nil {
		return err
	}
	err := pgx.BeginFunc(r.Context(), a.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(r.Context(), "INSERT INTO tags ("+tagColumns+") VALUES ($1, $2, $3, $4, $5, $6, $7, $8)",
			t.Kind, t.ID, t.Name, t.Heading, t.Description, t.Icon, t.Types, t.Position); err != nil {
			return err
		}
		return auditTag(r, tx, "tag.create", t.Kind+"/"+t.ID)
	})
	if uniqueViolation(err) {
		return errTagExists
	} else if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, t)
	return nil
}

var errTagExists = httpx.Conflict("tag_exists", "the list already has this id")

func auditTag(r *http.Request, tx pgx.Tx, action, detail string) error {
	_, err := tx.Exec(r.Context(), "INSERT INTO audit_log (actor_id, action, target_id, detail) VALUES ($1, $2, $3, $4)",
		caller(r).UserID, action, uuid.Nil, detail)
	return err
}

func lockTag(ctx context.Context, tx pgx.Tx, kind, id string) (tag, error) {
	rows, _ := tx.Query(ctx, "SELECT "+tagColumns+" FROM tags WHERE kind = $1 AND id = $2 FOR UPDATE", kind, id)
	t, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[tag])
	if isNoRows(err) {
		err = httpx.ErrNotFound
	}
	return t, err
}

// using lists the projects that have a tag.
func using(ctx context.Context, tx pgx.Tx, kind, id string) ([]uuid.UUID, error) {
	rows, _ := tx.Query(ctx, "SELECT DISTINCT project_id FROM ("+tagKinds[kind].used+") t", id)
	return pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
}

// reindex tells search about projects whose tags changed under them. They were
// not updated, so their date stays.
// shortcut: one event per project in one transaction; split it up if a tag ever has tens of thousands.
func reindex(ctx context.Context, tx pgx.Tx, projects []uuid.UUID) error {
	for _, id := range projects {
		if _, err := event.Enqueue(ctx, tx, projectChanged, projectData{id}); err != nil {
			return err
		}
	}
	return nil
}

func (a *api) patchTag(w http.ResponseWriter, r *http.Request) error {
	kind, id := r.PathValue("kind"), r.PathValue("tag_id")
	in, ok := httpx.DecodeJSON[struct {
		ID          *string   `json:"id"`
		Name        *string   `json:"name"`
		Heading     *string   `json:"heading"`
		Description *string   `json:"description"`
		Icon        *string   `json:"icon"`
		Types       *[]string `json:"types"`
		Position    *int      `json:"position"`
	}](w, r)
	if !ok {
		return nil
	}
	var t tag
	err := pgx.BeginFunc(r.Context(), a.pool, func(tx pgx.Tx) (err error) {
		ctx := r.Context()
		if t, err = lockTag(ctx, tx, kind, id); err != nil {
			return err
		}
		assign(&t.ID, in.ID)
		assign(&t.Name, in.Name)
		assign(&t.Heading, in.Heading)
		assign(&t.Description, in.Description)
		assign(&t.Icon, in.Icon)
		assign(&t.Types, in.Types)
		assign(&t.Position, in.Position)
		if err := t.check(); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE tags SET id = $3, name = $4, heading = $5, description = $6, icon = $7, types = $8, position = $9
			WHERE kind = $1 AND id = $2`, kind, id, t.ID, t.Name, t.Heading, t.Description, t.Icon, t.Types, t.Position); err != nil {
			return err
		}
		detail := kind + "/" + id
		if t.ID != id {
			detail += " to " + t.ID
			if err := renameTag(ctx, tx, kind, id, t.ID); err != nil {
				return err
			}
		}
		return auditTag(r, tx, "tag.update", detail)
	})
	if uniqueViolation(err) {
		return errTagExists
	} else if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, t)
	return nil
}

func assign[T any](dst, src *T) {
	if src != nil {
		*dst = *src
	}
}

// renameTag carries a new id to where the old one is used. project_tags follow by
// their foreign key.
func renameTag(ctx context.Context, tx pgx.Tx, kind, from, to string) error {
	table, column := "version_loaders", "loader"
	switch kind {
	case "game_version":
		table, column = "version_game_versions", "game_version"
	case "category", "disclosure":
		projects, err := using(ctx, tx, kind, to)
		if err != nil {
			return err
		}
		return reindex(ctx, tx, projects)
	}
	projects, err := using(ctx, tx, kind, from)
	if err != nil {
		return err
	}
	// A version may have both, if one of them was taken off the list before.
	if _, err := tx.Exec(ctx, "INSERT INTO "+table+" (version_id, "+column+") SELECT version_id, $2 FROM "+table+
		" WHERE "+column+" = $1 ON CONFLICT DO NOTHING", from, to); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "DELETE FROM "+table+" WHERE "+column+" = $1", from); err != nil {
		return err
	}
	return reindex(ctx, tx, projects)
}

// deleteTag takes an entry off its list. Projects lose a category or disclosure;
// versions keep a loader or game version, because what is published never changes.
func (a *api) deleteTag(w http.ResponseWriter, r *http.Request) error {
	kind, id := r.PathValue("kind"), r.PathValue("tag_id")
	err := pgx.BeginFunc(r.Context(), a.pool, func(tx pgx.Tx) error {
		ctx := r.Context()
		if _, err := lockTag(ctx, tx, kind, id); err != nil {
			return err
		}
		var projects []uuid.UUID
		if kind == "category" || kind == "disclosure" {
			var err error
			if projects, err = using(ctx, tx, kind, id); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, "DELETE FROM tags WHERE kind = $1 AND id = $2", kind, id); err != nil {
			return err
		}
		if err := reindex(ctx, tx, projects); err != nil {
			return err
		}
		return auditTag(r, tx, "tag.delete", kind+"/"+id)
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// known reports whether a list has all of these ids, and keeps them there until
// the transaction ends.
func known(ctx context.Context, tx pgx.Tx, kind string, ids []string) (bool, error) {
	rows, _ := tx.Query(ctx, "SELECT id FROM tags WHERE kind = $1 AND id = ANY($2) FOR SHARE", kind, ids)
	found, err := pgx.CollectRows(rows, pgx.RowTo[string])
	return len(found) == len(ids), err
}

type disclosure struct {
	ID   string `json:"id"`
	Note string `json:"note"`
}

// projectTags are the changes a request asks for; what is nil stays.
type projectTags struct {
	Categories  *[]string     `json:"categories"`
	Featured    *[]string     `json:"featured_categories"`
	Disclosures *[]disclosure `json:"disclosures"`
}

func (in projectTags) given() bool {
	return in.Categories != nil || in.Featured != nil || in.Disclosures != nil
}

func distinct(ids []string) []string {
	ids = slices.Clone(ids)
	slices.Sort(ids)
	return slices.Compact(ids)
}

// save replaces the categories and disclosures of p.
func (in projectTags) save(ctx context.Context, tx pgx.Tx, p project) error {
	if in.Categories != nil || in.Featured != nil {
		categories, featured := p.Categories, p.Featured
		if in.Categories != nil {
			categories = distinct(*in.Categories)
			// One that is gone is no longer featured either.
			featured = slices.DeleteFunc(slices.Clone(featured), func(id string) bool { return !slices.Contains(categories, id) })
		}
		if in.Featured != nil {
			featured = distinct(*in.Featured)
		}
		if len(featured) > maxFeatured || slices.ContainsFunc(featured, func(id string) bool { return !slices.Contains(categories, id) }) {
			return httpx.Invalid("invalid_featured", "feature at most 3 of the project's categories")
		}
		if ok, err := known(ctx, tx, "category", categories); err != nil {
			return err
		} else if !ok {
			return httpx.Invalid("invalid_categories", "there is no such category")
		}
		var foreign bool
		// What the project already has may stay when an administrator narrows a category.
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM tags WHERE kind = 'category' AND id = ANY($1) AND NOT id = ANY($2)
			AND cardinality(types) > 0 AND NOT $3 = ANY(types))`, categories, append([]string{}, p.Categories...), p.Type).Scan(&foreign); err != nil {
			return err
		}
		if foreign {
			return httpx.Invalid("invalid_categories", "one of these categories is not for this type of project")
		}
		if _, err := tx.Exec(ctx, "DELETE FROM project_tags WHERE project_id = $1 AND kind = 'category'", p.ID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO project_tags (project_id, kind, tag_id, featured)
			SELECT $1, 'category', id, id = ANY($3) FROM unnest($2::text[]) id`, p.ID, categories, append([]string{}, featured...)); err != nil {
			return err
		}
	}
	if in.Disclosures == nil {
		return nil
	}
	var ids []string
	for _, d := range *in.Disclosures {
		if !text(d.Note, 0, 500) {
			return httpx.Invalid("invalid_disclosures", "a note must be at most 500 characters")
		}
		ids = append(ids, d.ID)
	}
	if len(distinct(ids)) != len(ids) {
		return httpx.Invalid("invalid_disclosures", "name each disclosure once")
	}
	if ok, err := known(ctx, tx, "disclosure", ids); err != nil {
		return err
	} else if !ok {
		return httpx.Invalid("invalid_disclosures", "there is no such disclosure")
	}
	if _, err := tx.Exec(ctx, "DELETE FROM project_tags WHERE project_id = $1 AND kind = 'disclosure'", p.ID); err != nil {
		return err
	}
	for _, d := range *in.Disclosures {
		if _, err := tx.Exec(ctx, "INSERT INTO project_tags (project_id, kind, tag_id, note) VALUES ($1, 'disclosure', $2, $3)",
			p.ID, d.ID, d.Note); err != nil {
			return err
		}
	}
	return nil
}
