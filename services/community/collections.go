package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/UnknowUser0/modkitsu/platform/auth"
	"github.com/UnknowUser0/modkitsu/platform/event"
	"github.com/UnknowUser0/modkitsu/platform/httpx"
)

const (
	maxCollections = 100 // per account, so a list of them needs no pages
	maxInside      = 500 // projects in one collection
)

type collection struct {
	ID          uuid.UUID `json:"id"`
	OwnerID     uuid.UUID `json:"owner_id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Visibility  string    `json:"visibility"`
	Projects    int       `json:"projects"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

const collectionColumns = `id, owner_id, name, description, visibility,
	(SELECT count(*) FROM collection_projects p WHERE p.collection_id = collections.id), created_at, updated_at`

// followers counts the followers of up to a hundred projects at once, for lists.
// It says nothing about whether a project exists.
func (a *api) followers(w http.ResponseWriter, r *http.Request) error {
	given := r.URL.Query()["project"]
	if len(given) == 0 || len(given) > 100 {
		return httpx.Invalid("invalid_project", "name 1 to 100 projects")
	}
	ids := make([]uuid.UUID, len(given))
	for i, raw := range given {
		var err error
		if ids[i], err = uuid.Parse(raw); err != nil {
			return httpx.Invalid("invalid_project", "project must be an id")
		}
	}
	type counted struct {
		ProjectID uuid.UUID `json:"project_id"`
		Followers int       `json:"followers"`
	}
	rows, _ := a.pool.Query(r.Context(), `SELECT id, (SELECT count(*) FROM follows WHERE project_id = id)
		FROM (SELECT DISTINCT unnest($1::uuid[]) AS id) asked`, ids)
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[counted])
	if err != nil {
		return err
	}
	page(w, items, len(items), nil)
	return nil
}

type collectionFields struct {
	Name        *string `json:"name"`
	Description *string `json:"description"`
	Visibility  *string `json:"visibility"`
}

// put checks what was given and writes it into c.
func (f collectionFields) put(c *collection) error {
	if f.Name != nil {
		c.Name = strings.TrimSpace(*f.Name)
	}
	if f.Description != nil {
		c.Description = strings.TrimSpace(*f.Description)
	}
	if f.Visibility != nil {
		c.Visibility = *f.Visibility
	}
	length := utf8.RuneCountInString(c.Name)
	switch {
	case !utf8.ValidString(c.Name) || length < 1 || length > 64 || strings.ContainsFunc(c.Name, unicode.IsControl):
		return httpx.Invalid("invalid_name", "name must be 1 to 64 characters on one line")
	case !utf8.ValidString(c.Description) || strings.ContainsRune(c.Description, 0) || utf8.RuneCountInString(c.Description) > 300:
		return httpx.Invalid("invalid_description", "description must be at most 300 characters")
	case !slices.Contains([]string{"public", "unlisted", "private"}, c.Visibility):
		return httpx.Invalid("invalid_visibility", "visibility must be public, unlisted or private")
	}
	return nil
}

func (a *api) createCollection(w http.ResponseWriter, r *http.Request) error {
	in, ok := httpx.DecodeJSON[collectionFields](w, r)
	if !ok {
		return nil
	}
	me := caller(r).UserID
	c := collection{OwnerID: me, Visibility: "private"}
	if err := in.put(&c); err != nil {
		return err
	}
	var err error
	if c.ID, err = uuid.NewV7(); err != nil {
		return err
	}
	err = a.keep(r.Context(), me, func(tx pgx.Tx) error {
		// One at a time per person, so that the limit holds.
		if _, err := tx.Exec(r.Context(), "SELECT pg_advisory_xact_lock(hashtextextended('collections ' || $1::text, 0))", me); err != nil {
			return err
		}
		var have int
		if err := tx.QueryRow(r.Context(), "SELECT count(*) FROM collections WHERE owner_id = $1", me).Scan(&have); err != nil {
			return err
		}
		if have >= maxCollections {
			return httpx.Conflict("too_many_collections", fmt.Sprintf("an account has at most %d collections", maxCollections))
		}
		return tx.QueryRow(r.Context(), `INSERT INTO collections (id, owner_id, name, description, visibility)
			VALUES ($1, $2, $3, $4, $5) RETURNING created_at, updated_at`, c.ID, me, c.Name, c.Description, c.Visibility).
			Scan(&c.CreatedAt, &c.UpdatedAt)
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, c)
	return nil
}

// listCollections gives the public collections of ?owner=, and all of them to the owner.
// With ?project= each says whether it holds that project.
func (a *api) listCollections(w http.ResponseWriter, r *http.Request) error {
	owner, err := uuid.Parse(r.URL.Query().Get("owner"))
	if err != nil {
		return httpx.Invalid("invalid_owner", "owner must be an id")
	}
	var project *uuid.UUID
	if raw := r.URL.Query().Get("project"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			return httpx.Invalid("invalid_project", "project must be an id")
		}
		project = &id
	}
	type listed struct {
		collection
		Has *bool `json:"has_project,omitempty"`
	}
	rows, _ := a.pool.Query(r.Context(), "SELECT "+collectionColumns+`, CASE WHEN $3::uuid IS NOT NULL THEN
			EXISTS (SELECT 1 FROM collection_projects p WHERE p.collection_id = collections.id AND p.project_id = $3) END
		FROM collections WHERE owner_id = $1 AND (visibility = 'public' OR owner_id = $2) ORDER BY updated_at DESC, id DESC`,
		owner, caller(r).UserID, project)
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[listed])
	if err != nil {
		return err
	}
	page(w, items, len(items), nil)
	return nil
}

func (a *api) getCollection(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	rows, _ := a.pool.Query(r.Context(), "SELECT "+collectionColumns+" FROM collections WHERE id = $1 AND (visibility <> 'private' OR owner_id = $2)",
		id, caller(r).UserID)
	c, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[collection])
	if errors.Is(err, pgx.ErrNoRows) {
		return httpx.ErrNotFound
	} else if err != nil {
		return err
	}
	rows, _ = a.pool.Query(r.Context(), "SELECT project_id FROM collection_projects WHERE collection_id = $1 ORDER BY added_at DESC, project_id", id)
	inside, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, struct {
		collection
		ProjectIDs []uuid.UUID `json:"project_ids"`
	}{c, append([]uuid.UUID{}, inside...)})
	return nil
}

// owned locks a collection of the caller. Nobody else learns that a private one exists.
func owned(ctx context.Context, tx pgx.Tx, id, me uuid.UUID) (collection, error) {
	rows, _ := tx.Query(ctx, "SELECT "+collectionColumns+" FROM collections WHERE id = $1 FOR UPDATE", id)
	c, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[collection])
	switch {
	case errors.Is(err, pgx.ErrNoRows), err == nil && c.OwnerID != me && c.Visibility == "private":
		return c, httpx.ErrNotFound
	case err == nil && c.OwnerID != me:
		return c, httpx.ErrForbidden
	}
	return c, err
}

func (a *api) patchCollection(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	in, ok := httpx.DecodeJSON[collectionFields](w, r)
	if !ok {
		return nil
	}
	var c collection
	err = pgx.BeginFunc(r.Context(), a.pool, func(tx pgx.Tx) error {
		if c, err = owned(r.Context(), tx, id, caller(r).UserID); err != nil {
			return err
		}
		if err := in.put(&c); err != nil {
			return err
		}
		return tx.QueryRow(r.Context(), `UPDATE collections SET name = $2, description = $3, visibility = $4, updated_at = now()
			WHERE id = $1 RETURNING updated_at`, id, c.Name, c.Description, c.Visibility).Scan(&c.UpdatedAt)
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, c)
	return nil
}

// deleteCollection is for the owner, and for a moderator if others can see it.
func (a *api) deleteCollection(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	me := caller(r)
	err = pgx.BeginFunc(r.Context(), a.pool, func(tx pgx.Tx) error {
		_, err := owned(r.Context(), tx, id, me.UserID)
		byStaff := errors.Is(err, httpx.ErrForbidden) && me.Role.AtLeast(auth.RoleModerator)
		if err != nil && !byStaff {
			return err
		}
		if _, err := tx.Exec(r.Context(), "DELETE FROM collections WHERE id = $1", id); err != nil {
			return err
		}
		if byStaff {
			_, err := tx.Exec(r.Context(), "INSERT INTO audit_log (actor_id, action, target_id) VALUES ($1, 'collection.remove', $2)", me.UserID, id)
			return err
		}
		return nil
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (a *api) collect(w http.ResponseWriter, r *http.Request) error {
	return a.change(w, r, func(ctx context.Context, tx pgx.Tx, c collection, project uuid.UUID) (int64, error) {
		if _, err := a.project(ctx, project); err != nil {
			return 0, err
		}
		tag, err := tx.Exec(ctx, "INSERT INTO collection_projects (collection_id, project_id) VALUES ($1, $2) ON CONFLICT DO NOTHING", c.ID, project)
		if err == nil && tag.RowsAffected() > 0 && c.Projects >= maxInside {
			err = httpx.Conflict("collection_full", fmt.Sprintf("a collection holds at most %d projects", maxInside))
		}
		return tag.RowsAffected(), err
	})
}

// drop works for any project, whatever became of it.
func (a *api) drop(w http.ResponseWriter, r *http.Request) error {
	return a.change(w, r, func(ctx context.Context, tx pgx.Tx, c collection, project uuid.UUID) (int64, error) {
		tag, err := tx.Exec(ctx, "DELETE FROM collection_projects WHERE collection_id = $1 AND project_id = $2", c.ID, project)
		return tag.RowsAffected(), err
	})
}

// change runs write on a collection of the caller, which reports how many rows it touched.
func (a *api) change(w http.ResponseWriter, r *http.Request, write func(context.Context, pgx.Tx, collection, uuid.UUID) (int64, error)) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	project, err := uuid.Parse(r.PathValue("project_id"))
	if err != nil {
		return httpx.ErrNotFound
	}
	err = pgx.BeginFunc(r.Context(), a.pool, func(tx pgx.Tx) error {
		c, err := owned(r.Context(), tx, id, caller(r).UserID)
		if err != nil {
			return err
		}
		touched, err := write(r.Context(), tx, c, project)
		if err != nil || touched == 0 {
			return err
		}
		_, err = tx.Exec(r.Context(), "UPDATE collections SET updated_at = now() WHERE id = $1", id)
		return err
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// onProjectDeleted keeps what is counted and collected to projects that exist.
func onProjectDeleted(ctx context.Context, tx pgx.Tx, e event.Envelope) error {
	var d struct {
		ProjectID uuid.UUID `json:"project_id"`
	}
	if err := json.Unmarshal(e.Data, &d); err != nil {
		return fmt.Errorf("decode %s: %w", e.Type, err)
	}
	for _, query := range []string{
		"DELETE FROM follows WHERE project_id = $1",
		"DELETE FROM collection_projects WHERE project_id = $1",
	} {
		if _, err := tx.Exec(ctx, query, d.ProjectID); err != nil {
			return err
		}
	}
	return nil
}
