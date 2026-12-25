package main

import (
	"context"
	"net/http"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/UnknowUser0/modkitsu/platform/event"
	"github.com/UnknowUser0/modkitsu/platform/httpx"
)

const (
	maxMembers = 50 // so the list needs no pagination
	allShares  = 10000
)

type member struct {
	UserID uuid.UUID `json:"user_id"`
	Role   string    `json:"role"`
	Share  int       `json:"share_bps"`
	// Accepted is output only: false while the person is only invited.
	Accepted bool `json:"accepted"`
}

func writeMembers(w http.ResponseWriter, r *http.Request, q querier, id uuid.UUID) error {
	rows, _ := q.Query(r.Context(), "SELECT user_id, role, share_bps, accepted FROM project_members WHERE project_id = $1 ORDER BY user_id", id)
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[member])
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "next_cursor": nil})
	return nil
}

func (a *api) listMembers(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	return pgx.BeginFunc(r.Context(), a.pool, func(tx pgx.Tx) error {
		if _, _, err := authorize(r.Context(), tx, id, caller(r), owner); err != nil {
			return err
		}
		return writeMembers(w, r, tx, id)
	})
}

// putMembers replaces the whole team, which keeps the shares summing to 100%.
// Newcomers are invited: they count for nothing until they accept.
// ponytail: does not ask identity whether an id exists; an invitation to nobody
// is never accepted.
func (a *api) putMembers(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	in, ok := httpx.DecodeJSON[struct {
		Members []member `json:"members"`
	}](w, r)
	if !ok {
		return nil
	}
	if len(in.Members) == 0 || len(in.Members) > maxMembers {
		return httpx.Invalid("invalid_members", "a project has 1 to 50 members")
	}
	seen, total, ids := map[uuid.UUID]bool{}, 0, []uuid.UUID{}
	for _, m := range in.Members {
		if m.UserID == uuid.Nil || seen[m.UserID] || projectRoles[m.Role] == 0 || m.Share < 0 || m.Share > allShares {
			return httpx.Invalid("invalid_members", "each member needs a distinct user_id, a role and share_bps of 0 to 10000")
		}
		seen[m.UserID] = true
		total += m.Share
		ids = append(ids, m.UserID)
	}
	if total != allShares {
		return httpx.Invalid("invalid_shares", "share_bps must add up to 10000")
	}
	err = pgx.BeginFunc(r.Context(), a.pool, func(tx pgx.Tx) error {
		ctx := r.Context()
		if _, _, err := authorize(ctx, tx, id, caller(r), owner); err != nil {
			return err
		}
		if gone, err := event.Erased(ctx, tx, ids...); err != nil {
			return err
		} else if gone {
			return httpx.Invalid("invalid_members", "one of these accounts was deleted")
		}
		rows, _ := tx.Query(ctx, "SELECT user_id FROM project_members WHERE project_id = $1 AND accepted", id)
		accepted, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
		if err != nil {
			return err
		}
		owners := 0
		for _, m := range in.Members {
			switch ok := slices.Contains(accepted, m.UserID); {
			case !ok && m.Share != 0:
				return httpx.Invalid("invalid_shares", "a share can only go to somebody who accepted the invitation")
			case ok && m.Role == "owner":
				owners++
			}
		}
		if owners == 0 {
			return httpx.Invalid("invalid_members", "a project needs an owner who accepted")
		}
		if _, err := tx.Exec(ctx, "DELETE FROM project_members WHERE project_id = $1", id); err != nil {
			return err
		}
		for _, m := range in.Members {
			if _, err := tx.Exec(ctx, "INSERT INTO project_members (project_id, user_id, role, share_bps, accepted) VALUES ($1, $2, $3, $4, $5)",
				id, m.UserID, m.Role, m.Share, slices.Contains(accepted, m.UserID)); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	return writeMembers(w, r, a.pool, id)
}

// acceptInvitation makes the invited caller a member.
func (a *api) acceptInvitation(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	tag, err := a.pool.Exec(r.Context(), "UPDATE project_members SET accepted = true WHERE project_id = $1 AND user_id = $2",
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

// myInvitations lists the teams the caller was asked into. There are few, so
// they need no pages.
func (a *api) myInvitations(w http.ResponseWriter, r *http.Request) error {
	type invitation struct {
		ProjectID uuid.UUID `json:"project_id"`
		Slug      string    `json:"slug"`
		Title     string    `json:"title"`
		Role      string    `json:"role"`
	}
	rows, _ := a.pool.Query(r.Context(), `SELECT p.id, p.slug, p.title, m.role FROM project_members m
		JOIN projects p ON p.id = m.project_id WHERE m.user_id = $1 AND NOT m.accepted ORDER BY p.id DESC LIMIT 100`, caller(r).UserID)
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[invitation])
	if err != nil {
		return err
	}
	if items == nil {
		items = []invitation{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "next_cursor": nil})
	return nil
}

// removeMember takes a person out of a team. Their share goes to an owner who
// stays; without one it reports last_owner.
func removeMember(ctx context.Context, tx pgx.Tx, project, user uuid.UUID) error {
	var share int
	err := tx.QueryRow(ctx, "DELETE FROM project_members WHERE project_id = $1 AND user_id = $2 RETURNING share_bps",
		project, user).Scan(&share)
	if isNoRows(err) {
		return httpx.ErrNotFound
	} else if err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `UPDATE project_members SET share_bps = share_bps + $2
		WHERE project_id = $1 AND user_id = (SELECT user_id FROM project_members
			WHERE project_id = $1 AND role = 'owner' AND accepted ORDER BY user_id LIMIT 1)`, project, share)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return httpx.Conflict("last_owner", "make someone else an owner first")
	}
	return nil
}

// deleteMember removes a member, by an owner or by the person leaving or
// declining.
func (a *api) deleteMember(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	target, err := pathID(r, "user_id")
	if err != nil {
		return err
	}
	me := caller(r)
	err = pgx.BeginFunc(r.Context(), a.pool, func(tx pgx.Tx) error {
		ctx := r.Context()
		// One's own row needs no role: the invited have none.
		if target != me.UserID {
			if _, _, err := authorize(ctx, tx, id, me, owner); err != nil {
				return err
			}
		} else if _, err := tx.Exec(ctx, "SELECT 1 FROM projects WHERE id = $1 FOR UPDATE", id); err != nil {
			return err
		}
		return removeMember(ctx, tx, id, target)
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
