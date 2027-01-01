package main

// Friends see when each other plays, and under which code a world of theirs is open.
// A launcher says so once a minute, only where its owner switched that on.

import (
	"net/http"
	"regexp"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/UnknowUser0/modkitsu/platform/event"
	"github.com/UnknowUser0/modkitsu/platform/httpx"
)

const maxFriends = 200 // of one account, asked for or accepted

var worldCode = regexp.MustCompile(`^([A-Z0-9]{8})?$`)

type friend struct {
	ID uuid.UUID `json:"user_id" db:"user_id"`
	// State: friend; asked, by the caller; asks, the caller.
	State   string `json:"state"`
	Online  bool   `json:"online"`
	Playing string `json:"playing"`
	Code    string `json:"code"`
}

func (a *api) myFriends(w http.ResponseWriter, r *http.Request) error {
	// Somebody who was silent for three minutes is gone, and only friends see anything.
	rows, _ := a.pool.Query(r.Context(), `
		SELECT f.user_id, f.state, p.user_id IS NOT NULL AS online, coalesce(p.playing, '') AS playing, coalesce(p.code, '') AS code
		FROM (
			SELECT CASE WHEN from_id = $1 THEN to_id ELSE from_id END AS user_id,
				CASE WHEN accepted THEN 'friend' WHEN from_id = $1 THEN 'asked' ELSE 'asks' END AS state
			FROM friends WHERE from_id = $1 OR to_id = $1
		) f
		LEFT JOIN presence p ON p.user_id = f.user_id AND f.state = 'friend' AND p.seen_at > now() - interval '3 minutes'
		ORDER BY online DESC, f.state, f.user_id LIMIT $2`, caller(r).UserID, 2*maxFriends)
	items, err := pgx.CollectRows(rows, pgx.RowToStructByName[friend])
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "next_cursor": nil})
	return nil
}

// befriend asks somebody, or accepts who already asked.
func (a *api) befriend(w http.ResponseWriter, r *http.Request) error {
	other, err := pathID(r)
	if err != nil {
		return err
	}
	me := caller(r).UserID
	if other == me {
		return httpx.Invalid("invalid_friend", "you cannot be your own friend here")
	}
	err = a.keep(r.Context(), me, func(tx pgx.Tx) error {
		ctx := r.Context()
		tag, err := tx.Exec(ctx, "UPDATE friends SET accepted = true WHERE from_id = $1 AND to_id = $2", other, me)
		if err != nil || tag.RowsAffected() > 0 {
			return err
		}
		var have int
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM friends WHERE from_id = $1 OR to_id = $1", me).Scan(&have); err != nil {
			return err
		}
		if have >= maxFriends {
			return httpx.Conflict("too_many_friends", "the list is full; remove somebody first")
		}
		tag, err = tx.Exec(ctx, "INSERT INTO friends (from_id, to_id) VALUES ($1, $2) ON CONFLICT DO NOTHING", me, other)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		_, err = event.Enqueue(ctx, tx, friendAsked, map[string]uuid.UUID{"from_id": me, "to_id": other})
		return err
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// unfriend also declines a request and takes one back.
func (a *api) unfriend(w http.ResponseWriter, r *http.Request) error {
	other, err := pathID(r)
	if err != nil {
		return err
	}
	if _, err := a.pool.Exec(r.Context(), "DELETE FROM friends WHERE (from_id = $1 AND to_id = $2) OR (from_id = $2 AND to_id = $1)", caller(r).UserID, other); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (a *api) appear(w http.ResponseWriter, r *http.Request) error {
	in, ok := httpx.DecodeJSON[struct {
		Playing string `json:"playing"`
		Code    string `json:"code"`
	}](w, r)
	if !ok {
		return nil
	}
	if len([]rune(in.Playing)) > 80 || !worldCode.MatchString(in.Code) {
		return httpx.Invalid("invalid_presence", "playing takes 80 characters, and code is that of a world or empty")
	}
	me := caller(r).UserID
	err := a.keep(r.Context(), me, func(tx pgx.Tx) error {
		_, err := tx.Exec(r.Context(), `INSERT INTO presence (user_id, playing, code) VALUES ($1, $2, $3)
			ON CONFLICT (user_id) DO UPDATE SET playing = $2, code = $3, seen_at = now()`, me, in.Playing, in.Code)
		return err
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (a *api) disappear(w http.ResponseWriter, r *http.Request) error {
	if _, err := a.pool.Exec(r.Context(), "DELETE FROM presence WHERE user_id = $1", caller(r).UserID); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
