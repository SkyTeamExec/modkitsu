package main

import (
	"context"
	"net/http"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/UnknowUser0/modkitsu/platform/event"
	"github.com/UnknowUser0/modkitsu/platform/httpx"
)

// organizationRef is what a project says about its organization.
type organizationRef struct {
	ID   uuid.UUID `json:"id"`
	Slug string    `json:"slug"`
	Name string    `json:"name"`
	Icon string    `json:"icon"`
}

type organization struct {
	ID        uuid.UUID `json:"id"`
	Slug      string    `json:"slug"`
	Name      string    `json:"name"`
	Summary   string    `json:"summary"`
	Icon      string    `json:"icon"`
	CreatedAt time.Time `json:"created_at"`
}

type organizationMember struct {
	UserID uuid.UUID `json:"user_id"`
	Role   string    `json:"role"`
	// Accepted is output only: false while the person is only invited.
	Accepted bool `json:"accepted"`
}

const organizationColumns = "id, slug, name, summary, coalesce(icon_blob, ''), created_at"

// loadOrganization also returns the role of a user in it, 0 for the invited and
// everybody else.
func loadOrganization(ctx context.Context, q querier, where string, key any, user uuid.UUID) (o organization, role int, err error) {
	rows, _ := q.Query(ctx, "SELECT "+organizationColumns+" FROM organizations WHERE "+where, key)
	o, err = pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[organization])
	if isNoRows(err) {
		return o, 0, httpx.ErrNotFound
	} else if err != nil {
		return o, 0, err
	}
	var name string
	err = q.QueryRow(ctx, "SELECT role FROM organization_members WHERE organization_id = $1 AND user_id = $2 AND accepted", o.ID, user).Scan(&name)
	if isNoRows(err) {
		return o, 0, nil
	}
	return o, projectRoles[name], err
}

// inOrganization runs fn with the organization of the path locked, if the caller
// has at least the role need in it.
func (a *api) inOrganization(r *http.Request, need int, fn func(ctx context.Context, tx pgx.Tx, o organization) error) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	return pgx.BeginFunc(r.Context(), a.pool, func(tx pgx.Tx) error {
		o, role, err := loadOrganization(r.Context(), tx, "id = $1 FOR UPDATE", id, caller(r).UserID)
		if err != nil {
			return err
		}
		if role < need {
			return httpx.ErrForbidden
		}
		return fn(r.Context(), tx, o)
	})
}

func (o organization) check() error {
	switch {
	// The web app has a page at /organizations/new.
	case !slugPattern.MatchString(o.Slug) || o.Slug == "new":
		return httpx.Invalid("invalid_slug", "slug must be 3 to 64 of a-z, 0-9 and -")
	case !text(o.Name, 1, 64):
		return httpx.Invalid("invalid_name", "name must be 1 to 64 characters")
	case !text(o.Summary, 0, 300):
		return httpx.Invalid("invalid_summary", "summary must be at most 300 characters")
	}
	return nil
}

func (a *api) createOrganization(w http.ResponseWriter, r *http.Request) error {
	in, ok := httpx.DecodeJSON[struct {
		Slug    string `json:"slug"`
		Name    string `json:"name"`
		Summary string `json:"summary"`
	}](w, r)
	if !ok {
		return nil
	}
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	o := organization{ID: id, Slug: in.Slug, Name: in.Name, Summary: in.Summary}
	if err := o.check(); err != nil {
		return err
	}
	err = pgx.BeginFunc(r.Context(), a.pool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(r.Context(), "INSERT INTO organizations (id, slug, name, summary) VALUES ($1, $2, $3, $4) RETURNING created_at",
			o.ID, o.Slug, o.Name, o.Summary).Scan(&o.CreatedAt); err != nil {
			return err
		}
		_, err := tx.Exec(r.Context(), "INSERT INTO organization_members (organization_id, user_id, role, accepted) VALUES ($1, $2, 'owner', true)",
			o.ID, caller(r).UserID)
		return err
	})
	if uniqueViolation(err) {
		return httpx.Conflict("slug_taken", "this slug is already in use")
	} else if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, o)
	return nil
}

func organizationMembers(ctx context.Context, q querier, id uuid.UUID, invited bool) ([]organizationMember, error) {
	rows, _ := q.Query(ctx, `SELECT user_id, role, accepted FROM organization_members WHERE organization_id = $1 AND (accepted OR $2)
		ORDER BY CASE role WHEN 'owner' THEN 1 WHEN 'maintainer' THEN 2 WHEN 'uploader' THEN 3 ELSE 4 END, user_id`, id, invited)
	members, err := pgx.CollectRows(rows, pgx.RowToStructByPos[organizationMember])
	return append([]organizationMember{}, members...), err
}

// getOrganization is public. Only its owners also see who is invited.
func (a *api) getOrganization(w http.ResponseWriter, r *http.Request) error {
	o, role, err := loadOrganization(r.Context(), a.pool, "slug = $1", r.PathValue("slug"), caller(r).UserID)
	if err != nil {
		return err
	}
	members, err := organizationMembers(r.Context(), a.pool, o.ID, role == owner)
	if err != nil {
		return err
	}
	out := struct {
		organization
		Members    []organizationMember `json:"members"`
		MemberRole string               `json:"member_role,omitempty"`
	}{organization: o, Members: members}
	for name, rank := range projectRoles {
		if rank == role {
			out.MemberRole = name
		}
	}
	httpx.WriteJSON(w, http.StatusOK, out)
	return nil
}

func (a *api) patchOrganization(w http.ResponseWriter, r *http.Request) error {
	in, ok := httpx.DecodeJSON[struct {
		Name    *string `json:"name"`
		Summary *string `json:"summary"`
	}](w, r)
	if !ok {
		return nil
	}
	var out organization
	err := a.inOrganization(r, maintainer, func(ctx context.Context, tx pgx.Tx, o organization) error {
		assign(&o.Name, in.Name)
		assign(&o.Summary, in.Summary)
		if err := o.check(); err != nil {
			return err
		}
		out = o
		_, err := tx.Exec(ctx, "UPDATE organizations SET name = $2, summary = $3 WHERE id = $1", o.ID, o.Name, o.Summary)
		return err
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, out)
	return nil
}

// release prepares projects ($2, or all) of an organization to stand alone: one
// that lost all members of its own goes to an owner of the organization.
func release(ctx context.Context, tx pgx.Tx, organization uuid.UUID, project *uuid.UUID) error {
	_, err := tx.Exec(ctx, `INSERT INTO project_members (project_id, user_id, role, share_bps, accepted)
		SELECT p.id, o.user_id, 'owner', 10000, true FROM projects p,
			(SELECT user_id FROM organization_members WHERE organization_id = $1 AND role = 'owner' AND accepted ORDER BY user_id LIMIT 1) o
		WHERE p.organization_id = $1 AND ($2::uuid IS NULL OR p.id = $2)
			AND NOT EXISTS (SELECT 1 FROM project_members m WHERE m.project_id = p.id)`, organization, project)
	return err
}

// deleteOrganization is for owners, and for moderators when its name or picture
// breaks the rules. The projects stay with their own members.
func (a *api) deleteOrganization(w http.ResponseWriter, r *http.Request) error {
	need := owner
	if staff(caller(r)) {
		need = 0
	}
	err := a.inOrganization(r, need, func(ctx context.Context, tx pgx.Tx, o organization) error {
		if err := release(ctx, tx, o.ID, nil); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "DELETE FROM organizations WHERE id = $1", o.ID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, "INSERT INTO audit_log (actor_id, action, target_id, detail) VALUES ($1, 'organization.delete', $2, $3)",
			caller(r).UserID, o.ID, o.Slug)
		return err
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// putOrganizationMembers replaces the whole list. Newcomers are invited.
func (a *api) putOrganizationMembers(w http.ResponseWriter, r *http.Request) error {
	in, ok := httpx.DecodeJSON[struct {
		Members []organizationMember `json:"members"`
	}](w, r)
	if !ok {
		return nil
	}
	if len(in.Members) == 0 || len(in.Members) > maxMembers {
		return httpx.Invalid("invalid_members", "an organization has 1 to 50 members")
	}
	var ids []uuid.UUID
	for _, m := range in.Members {
		if m.UserID == uuid.Nil || slices.Contains(ids, m.UserID) || projectRoles[m.Role] == 0 {
			return httpx.Invalid("invalid_members", "each member needs a distinct user_id and a role")
		}
		ids = append(ids, m.UserID)
	}
	var members []organizationMember
	err := a.inOrganization(r, owner, func(ctx context.Context, tx pgx.Tx, o organization) error {
		if gone, err := event.Erased(ctx, tx, ids...); err != nil {
			return err
		} else if gone {
			return httpx.Invalid("invalid_members", "one of these accounts was deleted")
		}
		if _, err := tx.Exec(ctx, "DELETE FROM organization_members WHERE organization_id = $1 AND NOT user_id = ANY($2)", o.ID, ids); err != nil {
			return err
		}
		for _, m := range in.Members {
			if _, err := tx.Exec(ctx, `INSERT INTO organization_members (organization_id, user_id, role) VALUES ($1, $2, $3)
				ON CONFLICT (organization_id, user_id) DO UPDATE SET role = EXCLUDED.role`, o.ID, m.UserID, m.Role); err != nil {
				return err
			}
		}
		if err := hasOwner(ctx, tx, o.ID); err != nil {
			return err
		}
		var err error
		members, err = organizationMembers(ctx, tx, o.ID, true)
		return err
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": members, "next_cursor": nil})
	return nil
}

func hasOwner(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	var ok bool
	err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM organization_members WHERE organization_id = $1 AND role = 'owner' AND accepted)", id).Scan(&ok)
	if err == nil && !ok {
		err = httpx.Conflict("last_owner", "make someone else an owner first")
	}
	return err
}

func (a *api) joinOrganization(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	tag, err := a.pool.Exec(r.Context(), "UPDATE organization_members SET accepted = true WHERE organization_id = $1 AND user_id = $2",
		id, caller(r).UserID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return httpx.ErrNotFound
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// leaveOrganization removes a member, by an owner or by the person leaving or
// declining.
func (a *api) leaveOrganization(w http.ResponseWriter, r *http.Request) error {
	target, err := pathID(r, "user_id")
	if err != nil {
		return err
	}
	need := owner
	if target == caller(r).UserID {
		need = 0
	}
	err = a.inOrganization(r, need, func(ctx context.Context, tx pgx.Tx, o organization) error {
		tag, err := tx.Exec(ctx, "DELETE FROM organization_members WHERE organization_id = $1 AND user_id = $2", o.ID, target)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return httpx.ErrNotFound
		}
		return hasOwner(ctx, tx, o.ID)
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// addOrganizationProject gives the members of an organization their role in a
// project. That takes an owner of the project who is maintainer there.
func (a *api) addOrganizationProject(w http.ResponseWriter, r *http.Request) error {
	project, err := pathID(r, "project_id")
	if err != nil {
		return err
	}
	err = a.inOrganization(r, maintainer, func(ctx context.Context, tx pgx.Tx, o organization) error {
		p, _, err := authorize(ctx, tx, project, caller(r), owner)
		if err != nil {
			return err
		}
		if p.Organization != nil {
			if p.Organization.ID == o.ID {
				return nil
			}
			return httpx.Conflict("in_organization", "the project belongs to another organization")
		}
		_, err = tx.Exec(ctx, "UPDATE projects SET organization_id = $2 WHERE id = $1", project, o.ID)
		return err
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// removeOrganizationProject is for owners of the project, which owners of the
// organization are too.
func (a *api) removeOrganizationProject(w http.ResponseWriter, r *http.Request) error {
	project, err := pathID(r, "project_id")
	if err != nil {
		return err
	}
	err = a.inOrganization(r, 0, func(ctx context.Context, tx pgx.Tx, o organization) error {
		p, _, err := authorize(ctx, tx, project, caller(r), owner)
		if err != nil {
			return err
		}
		if p.Organization == nil || p.Organization.ID != o.ID {
			return httpx.ErrNotFound
		}
		if err := release(ctx, tx, o.ID, &project); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, "UPDATE projects SET organization_id = NULL WHERE id = $1", project)
		return err
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// myOrganizations lists those the caller belongs to or is invited to. There are
// few, so they need no pages.
func (a *api) myOrganizations(w http.ResponseWriter, r *http.Request) error {
	type mine struct {
		organization
		Role     string `json:"role"`
		Accepted bool   `json:"accepted"`
	}
	rows, _ := a.pool.Query(r.Context(), "SELECT "+organizationColumns+`, role, accepted FROM organizations
		JOIN organization_members ON organization_id = id WHERE user_id = $1 ORDER BY accepted, name, id LIMIT 100`, caller(r).UserID)
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[mine])
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": append([]mine{}, items...), "next_cursor": nil})
	return nil
}

// eraseFromOrganizations takes a deleted account out. Without another owner the
// highest member who accepted takes over; without any, the organization ends.
func eraseFromOrganizations(ctx context.Context, tx pgx.Tx, user uuid.UUID) error {
	rows, _ := tx.Query(ctx, `SELECT id FROM organizations WHERE id IN (SELECT organization_id FROM organization_members WHERE user_id = $1)
		ORDER BY id FOR UPDATE`, user)
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return err
	}
	for _, query := range []string{
		"DELETE FROM organization_members WHERE organization_id = ANY($1) AND user_id = $2",
		`UPDATE organization_members m SET role = 'owner' WHERE organization_id = ANY($1) AND $2::uuid IS NOT NULL
			AND NOT EXISTS (SELECT 1 FROM organization_members o WHERE o.organization_id = m.organization_id AND role = 'owner' AND accepted)
			AND user_id = (SELECT user_id FROM organization_members o WHERE o.organization_id = m.organization_id AND accepted
				ORDER BY CASE role WHEN 'maintainer' THEN 1 WHEN 'uploader' THEN 2 ELSE 3 END, user_id LIMIT 1)`,
		`DELETE FROM organizations o WHERE id = ANY($1) AND $2::uuid IS NOT NULL
			AND NOT EXISTS (SELECT 1 FROM organization_members WHERE organization_id = o.id AND accepted)`,
	} {
		if _, err := tx.Exec(ctx, query, ids, user); err != nil {
			return err
		}
	}
	return nil
}
