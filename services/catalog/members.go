package main

import (
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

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
}

func writeMembers(w http.ResponseWriter, r *http.Request, q querier, id uuid.UUID) error {
	rows, _ := q.Query(r.Context(), "SELECT user_id, role, share_bps FROM project_members WHERE project_id = $1 ORDER BY user_id", id)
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
// ponytail: adds users without their consent and without checking that they
// exist; an invitation flow needs the notification service.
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
	seen, total, owners := map[uuid.UUID]bool{}, 0, 0
	for _, m := range in.Members {
		if m.UserID == uuid.Nil || seen[m.UserID] || projectRoles[m.Role] == 0 || m.Share < 0 || m.Share > allShares {
			return httpx.Invalid("invalid_members", "each member needs a distinct user_id, a role and share_bps of 0 to 10000")
		}
		seen[m.UserID] = true
		total += m.Share
		if m.Role == "owner" {
			owners++
		}
	}
	switch {
	case total != allShares:
		return httpx.Invalid("invalid_shares", "share_bps must add up to 10000")
	case owners == 0:
		return httpx.Invalid("invalid_members", "a project needs an owner")
	}
	err = pgx.BeginFunc(r.Context(), a.pool, func(tx pgx.Tx) error {
		if _, _, err := authorize(r.Context(), tx, id, caller(r), owner); err != nil {
			return err
		}
		if _, err := tx.Exec(r.Context(), "DELETE FROM project_members WHERE project_id = $1", id); err != nil {
			return err
		}
		for _, m := range in.Members {
			if _, err := tx.Exec(r.Context(), "INSERT INTO project_members (project_id, user_id, role, share_bps) VALUES ($1, $2, $3, $4)",
				id, m.UserID, m.Role, m.Share); err != nil {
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

// deleteMember removes a member, by an owner or by the member leaving. The
// share goes to an owner who stays.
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
	need := owner
	if target == me.UserID {
		need = viewer
	}
	err = pgx.BeginFunc(r.Context(), a.pool, func(tx pgx.Tx) error {
		if _, _, err := authorize(r.Context(), tx, id, me, need); err != nil {
			return err
		}
		var share int
		err := tx.QueryRow(r.Context(), "DELETE FROM project_members WHERE project_id = $1 AND user_id = $2 RETURNING share_bps",
			id, target).Scan(&share)
		if isNoRows(err) {
			return httpx.ErrNotFound
		} else if err != nil {
			return err
		}
		tag, err := tx.Exec(r.Context(), `UPDATE project_members SET share_bps = share_bps + $2
			WHERE project_id = $1 AND user_id = (SELECT user_id FROM project_members
				WHERE project_id = $1 AND role = 'owner' ORDER BY user_id LIMIT 1)`, id, share)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return httpx.Conflict("last_owner", "make someone else an owner first")
		}
		return nil
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
