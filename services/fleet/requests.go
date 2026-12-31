package main

// Asking to play on a private server, by whoever has its code, and the answer of its owner.

import (
	"context"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/UnknowUser0/modkitsu/platform/event"
	"github.com/UnknowUser0/modkitsu/platform/httpx"
)

const (
	askedInvited  = "invited" // somebody was faster: they only have to accept
	askedPending  = "pending"
	askedDeclined = "declined"

	askAgain     = 7 * 24 * time.Hour // after being declined
	mostRequests = 100                // that wait, for each server
)

// asked is where user stands with a server they may not join; empty if they can ask.
func (a *api) asked(ctx context.Context, server, node, user uuid.UUID) (state string, err error) {
	if user == uuid.Nil {
		return "", nil
	}
	// A member who may not join had that taken away, which is an answer too.
	err = a.pool.QueryRow(ctx, `SELECT coalesce(
		(SELECT CASE WHEN bool_or(accepted_at IS NULL) THEN 'invited' ELSE 'declined' END FROM members
			WHERE user_id = $3 AND scope_id IN ($1, $2) HAVING count(*) > 0),
		(SELECT CASE WHEN declined_at IS NULL THEN 'pending' ELSE 'declined' END FROM join_requests
			WHERE server_id = $1 AND user_id = $3 AND (declined_at IS NULL OR declined_at > now() - $4::interval)), '')`,
		server, node, user, askAgain).Scan(&state)
	return state, err
}

func (a *api) askToJoin(w http.ResponseWriter, r *http.Request) error {
	p, err := a.playableBy(r)
	if err != nil {
		return err
	}
	switch {
	case p.MayJoin:
		return httpx.Conflict("may_join", "you may join this server already")
	case p.Asked == askedInvited:
		return httpx.Conflict("already_invited", "you are invited already; accept it under Your servers")
	case p.Asked == askedDeclined:
		return httpx.Conflict("declined", "the owner of this server said no; you can ask again a week later")
	case p.Asked == askedPending:
		return httpx.Conflict("already_asked", "you have asked already; the owner has not answered yet")
	}
	ctx, me := r.Context(), caller(r).UserID
	err = pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		if err := lockOwner(ctx, tx, me); err != nil {
			return err
		}
		var have int
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM join_requests WHERE server_id = $1 AND declined_at IS NULL", p.ID).Scan(&have); err != nil {
			return err
		}
		if err := atMost(mostRequests, have, "requests to join this server"); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `INSERT INTO join_requests (server_id, user_id) VALUES ($1, $2) ON CONFLICT (server_id, user_id)
			DO UPDATE SET created_at = now(), declined_at = NULL WHERE join_requests.declined_at <= now() - $3::interval`, p.ID, me, askAgain)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 { // pressed twice
			return httpx.Conflict("already_asked", "you have asked already; the owner has not answered yet")
		}
		rows, _ := tx.Query(ctx, `SELECT $2::uuid UNION SELECT user_id FROM members WHERE scope_id IN ($1, $3) AND accepted_at IS NOT NULL
			AND (role = 'admin' OR $4 = ANY(granted)) AND NOT $4 = ANY(revoked)`, p.ID, p.OwnerID, p.NodeID, permMembers)
		people, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
		if err != nil {
			return err
		}
		_, err = event.Enqueue(ctx, tx, alertRaised, alert{Alert: alertAsked, ServerID: &p.ID, UserIDs: people})
		return err
	})
	if err != nil {
		return err
	}
	event.Changed(ctx, append(a.viewers(ctx, p.ID), me)...)
	w.WriteHeader(http.StatusCreated)
	return nil
}

type joinRequest struct {
	UserID    uuid.UUID `json:"user_id"`
	CreatedAt time.Time `json:"created_at"`
}

func (a *api) listRequests(w http.ResponseWriter, r *http.Request) error {
	s, err := a.myServer(r, permMembers)
	if err != nil {
		return err
	}
	rows, _ := a.pool.Query(r.Context(), `SELECT user_id, created_at FROM join_requests
		WHERE server_id = $1 AND declined_at IS NULL ORDER BY created_at, user_id`, s.ID)
	items, err := pgx.CollectRows(rows, pgx.RowToStructByName[joinRequest])
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "next_cursor": nil})
	return nil
}

// answerRequest makes whoever asked a player, or says no.
func (a *api) answerRequest(accept bool) func(http.ResponseWriter, *http.Request) error {
	return func(w http.ResponseWriter, r *http.Request) error {
		s, err := a.myServer(r, permMembers)
		if err != nil {
			return err
		}
		if err := secured(r); err != nil {
			return err
		}
		user, err := uuid.Parse(r.PathValue("user_id"))
		if err != nil {
			return httpx.ErrNotFound
		}
		ctx, me := r.Context(), caller(r).UserID
		err = pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
			if err := lockOwner(ctx, tx, s.OwnerID); err != nil {
				return err
			}
			action, answer := "member.request.decline", "UPDATE join_requests SET declined_at = now() WHERE server_id = $1 AND user_id = $2 AND declined_at IS NULL"
			if accept {
				action, answer = "member.request.accept", "DELETE FROM join_requests WHERE server_id = $1 AND user_id = $2 AND declined_at IS NULL"
			}
			tag, err := tx.Exec(ctx, answer, s.ID, user)
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 0 {
				return httpx.ErrNotFound
			}
			if accept {
				var have int
				if err := tx.QueryRow(ctx, "SELECT count(*) FROM members WHERE scope_id = $1 AND user_id <> $2", s.ID, user).Scan(&have); err != nil {
					return err
				}
				if err := atMost(mostMembers, have, "members"); err != nil {
					return err
				}
				// They wanted in, so an invitation that crossed the request is accepted as it is.
				if _, err := tx.Exec(ctx, `INSERT INTO members (scope, scope_id, user_id, role, invited_by, accepted_at) VALUES ('server', $1, $2, $3, $4, now())
					ON CONFLICT (scope_id, user_id) DO UPDATE SET accepted_at = coalesce(members.accepted_at, now())`, s.ID, user, rolePlayer, me); err != nil {
					return err
				}
				if _, err := event.Enqueue(ctx, tx, alertRaised, alert{Alert: alertAccepted, ServerID: &s.ID, UserIDs: []uuid.UUID{user}}); err != nil {
					return err
				}
			}
			return audit(ctx, tx, me, action, s.ID, map[string]any{"user_id": user})
		})
		if err != nil {
			return err
		}
		event.Changed(ctx, append(a.viewers(ctx, s.ID), user)...)
		w.WriteHeader(http.StatusNoContent)
		return nil
	}
}
