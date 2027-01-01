package main

// Friends see when each other plays, and under which code a world of theirs is open.
// A launcher says so once a minute, only where its owner switched that on.

import (
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/UnknowUser0/modkitsu/platform/event"
	"github.com/UnknowUser0/modkitsu/platform/httpx"
)

const (
	maxFriends     = 200 // of one account, asked for or accepted
	friendsPerHour = 20  // new requests of one account, so that asking is not a way to pester
)

var (
	worldCode  = regexp.MustCompile(`^([A-Z0-9]{8})?$`)
	serverCode = regexp.MustCompile(`^[a-z0-9-]{1,64}$`) // of the public page of a game server
)

type friend struct {
	ID uuid.UUID `json:"user_id" db:"user_id"`
	// State: friend; asked, by the caller; asks, the caller.
	State   string `json:"state"`
	Online  bool   `json:"online"`
	Playing string `json:"playing"`
	Code    string `json:"code"`
	// Nickname is what the caller calls them, or empty.
	Nickname string     `json:"nickname"`
	LastSeen *time.Time `json:"last_seen" db:"last_seen"` // of a friend who appeared once and is not there now
}

// between finds the rows of two people, $1 and $2, whoever asked.
const between = "(from_id = $1 AND to_id = $2) OR (from_id = $2 AND to_id = $1)"

func (a *api) myFriends(w http.ResponseWriter, r *http.Request) error {
	// Somebody who was silent for three minutes is gone, and only friends see anything. A request of a
	// blocked person is kept and not shown, so that they do not learn of the block.
	rows, _ := a.pool.Query(r.Context(), `
		SELECT f.user_id, f.state, coalesce(here, false) AS online,
			CASE WHEN here THEN p.playing ELSE '' END AS playing, CASE WHEN here THEN p.code ELSE '' END AS code,
			coalesce(n.nickname, '') AS nickname, CASE WHEN here THEN NULL ELSE p.seen_at END AS last_seen
		FROM (
			SELECT CASE WHEN from_id = $1 THEN to_id ELSE from_id END AS user_id,
				CASE WHEN accepted THEN 'friend' WHEN from_id = $1 THEN 'asked' ELSE 'asks' END AS state
			FROM friends WHERE from_id = $1 OR to_id = $1
		) f
		LEFT JOIN presence p ON p.user_id = f.user_id AND f.state = 'friend'
		CROSS JOIN LATERAL (SELECT NOT p.gone AND p.seen_at > now() - interval '3 minutes' AS here) h
		LEFT JOIN friend_notes n ON n.user_id = $1 AND n.friend_id = f.user_id
		WHERE NOT EXISTS (SELECT 1 FROM blocks b WHERE b.user_id = $1 AND b.blocked_id = f.user_id)
		ORDER BY online DESC, f.state, f.user_id LIMIT $2`, caller(r).UserID, 2*maxFriends)
	items, err := pgx.CollectRows(rows, pgx.RowToStructByName[friend])
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "next_cursor": nil})
	return nil
}

// room says whether somebody can have one more on their list.
func room(ctx context.Context, tx pgx.Tx, user uuid.UUID) error {
	var have int
	if err := tx.QueryRow(ctx, "SELECT count(*) FROM friends WHERE from_id = $1 OR to_id = $1", user).Scan(&have); err != nil {
		return err
	}
	if have >= maxFriends {
		return httpx.Conflict("too_many_friends", "the list is full; remove somebody first")
	}
	return nil
}

func blocked(ctx context.Context, tx pgx.Tx, by, who uuid.UUID) (yes bool, err error) {
	err = tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM blocks WHERE user_id = $1 AND blocked_id = $2)", by, who).Scan(&yes)
	return yes, err
}

// takes says whether other wants a request from me.
func takes(ctx context.Context, tx pgx.Tx, other, me uuid.UUID) error {
	var yes bool
	err := tx.QueryRow(ctx, `SELECT CASE coalesce((SELECT requests FROM friend_settings WHERE user_id = $1), 'everyone')
		WHEN 'everyone' THEN true WHEN 'nobody' THEN false ELSE EXISTS (
			SELECT 1 FROM friends a JOIN friends b
			ON (CASE WHEN a.from_id = $1 THEN a.to_id ELSE a.from_id END) = (CASE WHEN b.from_id = $2 THEN b.to_id ELSE b.from_id END)
			WHERE a.accepted AND b.accepted AND $1 IN (a.from_id, a.to_id) AND $2 IN (b.from_id, b.to_id)
		) END`, other, me).Scan(&yes)
	if err == nil && !yes {
		return &httpx.Error{Status: http.StatusForbidden, Code: "not_accepting", Detail: "they do not take requests from you"}
	}
	return err
}

// answeredTo tells that the request of from to to needs no notice anymore.
func answeredTo(ctx context.Context, tx pgx.Tx, from, to uuid.UUID) error {
	_, err := event.Enqueue(ctx, tx, friendAnswered, map[string]uuid.UUID{"from_id": from, "to_id": to})
	return err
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
		if mine, err := blocked(ctx, tx, me, other); err != nil || mine {
			return cmp.Or(err, error(httpx.Conflict("blocked", "unblock them first")))
		}
		tag, err := tx.Exec(ctx, "UPDATE friends SET accepted = true WHERE from_id = $1 AND to_id = $2 AND NOT accepted", other, me)
		if err != nil {
			return err
		} else if tag.RowsAffected() > 0 {
			return answeredTo(ctx, tx, other, me)
		}
		var known bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM friends WHERE "+between+")", me, other).Scan(&known); err != nil || known {
			return err
		}
		theirs, err := blocked(ctx, tx, other, me)
		if err != nil {
			return err
		}
		if !theirs {
			if err := takes(ctx, tx, other, me); err != nil {
				return err
			}
		}
		if err := room(ctx, tx, me); err != nil {
			return err
		}
		if a.limiter != nil {
			if ok, retry := a.limiter.Allow(ctx, "community:friend:"+me.String(), friendsPerHour, time.Hour); !ok {
				w.Header().Set("Retry-After", strconv.Itoa(int(retry.Seconds())+1))
				return &httpx.Error{Status: http.StatusTooManyRequests, Code: "rate_limited", Detail: "too many requests; try again later"}
			}
		}
		if _, err = tx.Exec(ctx, "INSERT INTO friends (from_id, to_id) VALUES ($1, $2) ON CONFLICT DO NOTHING", me, other); err != nil || theirs {
			return err
		}
		_, err = event.Enqueue(ctx, tx, friendAsked, map[string]uuid.UUID{"from_id": me, "to_id": other})
		return err
	})
	if err != nil {
		return err
	}
	event.Changed(r.Context(), me, other)
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// part ends whatever there is between two people: a friendship, or a request in either direction.
func part(ctx context.Context, tx pgx.Tx, me, other uuid.UUID) error {
	rows, _ := tx.Query(ctx, "DELETE FROM friends WHERE "+between+" RETURNING from_id, accepted", me, other)
	from, accepted := uuid.Nil, false
	var gone []uuid.UUID
	if _, err := pgx.ForEachRow(rows, []any{&from, &accepted}, func() error {
		if !accepted {
			gone = append(gone, from)
		}
		return nil
	}); err != nil {
		return err
	}
	for _, asker := range gone {
		to := me
		if asker == me {
			to = other
		}
		if err := answeredTo(ctx, tx, asker, to); err != nil {
			return err
		}
	}
	_, err := tx.Exec(ctx, "DELETE FROM friend_notes WHERE (user_id = $1 AND friend_id = $2) OR (user_id = $2 AND friend_id = $1)", me, other)
	return err
}

// unfriend also declines a request and takes one back.
func (a *api) unfriend(w http.ResponseWriter, r *http.Request) error {
	other, err := pathID(r)
	if err != nil {
		return err
	}
	me := caller(r).UserID
	if err := a.keep(r.Context(), me, func(tx pgx.Tx) error { return part(r.Context(), tx, me, other) }); err != nil {
		return err
	}
	event.Changed(r.Context(), me, other)
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (a *api) myBlocks(w http.ResponseWriter, r *http.Request) error {
	rows, _ := a.pool.Query(r.Context(), "SELECT blocked_id FROM blocks WHERE user_id = $1 ORDER BY blocked_id LIMIT $2", caller(r).UserID, maxFriends)
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return err
	}
	items := []map[string]uuid.UUID{}
	for _, id := range ids {
		items = append(items, map[string]uuid.UUID{"user_id": id})
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "next_cursor": nil})
	return nil
}

// block ends what there is with somebody, and keeps them from asking.
func (a *api) block(w http.ResponseWriter, r *http.Request) error {
	other, err := pathID(r)
	if err != nil {
		return err
	}
	me := caller(r).UserID
	if other == me {
		return httpx.Invalid("invalid_friend", "you cannot block yourself")
	}
	err = a.keep(r.Context(), me, func(tx pgx.Tx) error {
		ctx := r.Context()
		var have int
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM blocks WHERE user_id = $1", me).Scan(&have); err != nil {
			return err
		} else if have >= maxFriends {
			return httpx.Conflict("too_many_blocks", "the list is full; unblock somebody first")
		}
		if _, err := tx.Exec(ctx, "INSERT INTO blocks (user_id, blocked_id) VALUES ($1, $2) ON CONFLICT DO NOTHING", me, other); err != nil {
			return err
		}
		return part(ctx, tx, me, other)
	})
	if err != nil {
		return err
	}
	event.Changed(r.Context(), me, other)
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (a *api) unblock(w http.ResponseWriter, r *http.Request) error {
	other, err := pathID(r)
	if err != nil {
		return err
	}
	if _, err := a.pool.Exec(r.Context(), "DELETE FROM blocks WHERE user_id = $1 AND blocked_id = $2", caller(r).UserID, other); err != nil {
		return err
	}
	event.Changed(r.Context(), caller(r).UserID)
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (a *api) friendSettings(w http.ResponseWriter, r *http.Request) error {
	var requests string
	if err := a.pool.QueryRow(r.Context(), "SELECT coalesce((SELECT requests FROM friend_settings WHERE user_id = $1), 'everyone')",
		caller(r).UserID).Scan(&requests); err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"requests": requests})
	return nil
}

func (a *api) setFriendSettings(w http.ResponseWriter, r *http.Request) error {
	in, ok := httpx.DecodeJSON[struct {
		Requests string `json:"requests"`
	}](w, r)
	if !ok {
		return nil
	}
	if !slices.Contains([]string{"everyone", "friends_of_friends", "nobody"}, in.Requests) {
		return httpx.Invalid("invalid_requests", "requests is everyone, friends_of_friends or nobody")
	}
	me := caller(r).UserID
	err := a.keep(r.Context(), me, func(tx pgx.Tx) error {
		_, err := tx.Exec(r.Context(), `INSERT INTO friend_settings (user_id, requests) VALUES ($1, $2)
			ON CONFLICT (user_id) DO UPDATE SET requests = $2`, me, in.Requests)
		return err
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// myInvite is the caller's link, made the first time it is asked for.
func (a *api) myInvite(w http.ResponseWriter, r *http.Request) error {
	me := caller(r).UserID
	var code string
	err := a.keep(r.Context(), me, func(tx pgx.Tx) error {
		ctx := r.Context()
		if _, err := tx.Exec(ctx, "INSERT INTO friend_invites (code, user_id) VALUES ($1, $2) ON CONFLICT (user_id) DO NOTHING", rand.Text(), me); err != nil {
			return err
		}
		return tx.QueryRow(ctx, "SELECT code FROM friend_invites WHERE user_id = $1", me).Scan(&code)
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"code": code})
	return nil
}

// dropInvite ends the link; the next one asked for is another.
func (a *api) dropInvite(w http.ResponseWriter, r *http.Request) error {
	if _, err := a.pool.Exec(r.Context(), "DELETE FROM friend_invites WHERE user_id = $1", caller(r).UserID); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// invitedBy says whose link it is. A link of somebody who blocked the caller does not exist for them.
func invitedBy(ctx context.Context, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, code string, me uuid.UUID) (who uuid.UUID, err error) {
	err = q.QueryRow(ctx, `SELECT user_id FROM friend_invites i WHERE code = $1 AND NOT EXISTS
		(SELECT 1 FROM blocks b WHERE (b.user_id = i.user_id AND b.blocked_id = $2) OR (b.user_id = $2 AND b.blocked_id = i.user_id))`, code, me).Scan(&who)
	if errors.Is(err, pgx.ErrNoRows) {
		err = httpx.ErrNotFound
	}
	return who, err
}

func (a *api) readInvite(w http.ResponseWriter, r *http.Request) error {
	who, err := invitedBy(r.Context(), a.pool, r.PathValue("code"), caller(r).UserID)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]uuid.UUID{"user_id": who})
	return nil
}

// takeInvite makes friends at once: one shared the link, the other takes it.
func (a *api) takeInvite(w http.ResponseWriter, r *http.Request) error {
	me := caller(r).UserID
	var other uuid.UUID
	err := a.keep(r.Context(), me, func(tx pgx.Tx) (err error) {
		ctx := r.Context()
		if other, err = invitedBy(ctx, tx, r.PathValue("code"), me); err != nil {
			return err
		}
		if other == me {
			return httpx.Invalid("invalid_friend", "this is your own link")
		}
		tag, err := tx.Exec(ctx, "UPDATE friends SET accepted = true WHERE "+between, me, other)
		if err != nil {
			return err
		} else if tag.RowsAffected() > 0 {
			return cmp.Or(answeredTo(ctx, tx, other, me), answeredTo(ctx, tx, me, other))
		}
		if err := cmp.Or(room(ctx, tx, me), room(ctx, tx, other)); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, "INSERT INTO friends (from_id, to_id, accepted) VALUES ($1, $2, true)", other, me)
		return err
	})
	if err != nil {
		return err
	}
	event.Changed(r.Context(), me, other)
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// friendOf is the other end of the path, who has to be a friend of the caller.
func (a *api) friendOf(r *http.Request) (uuid.UUID, error) {
	other, err := pathID(r)
	if err != nil {
		return other, err
	}
	var yes bool
	if err := a.pool.QueryRow(r.Context(), "SELECT EXISTS (SELECT 1 FROM friends WHERE accepted AND ("+between+"))",
		caller(r).UserID, other).Scan(&yes); err != nil {
		return other, err
	} else if !yes {
		return other, httpx.ErrNotFound
	}
	return other, nil
}

// nickname names a friend for the caller; empty takes the name away.
func (a *api) nickname(w http.ResponseWriter, r *http.Request) error {
	in, ok := httpx.DecodeJSON[struct {
		Nickname string `json:"nickname"`
	}](w, r)
	if !ok {
		return nil
	}
	name := strings.TrimSpace(in.Nickname)
	if len([]rune(name)) > 40 {
		return httpx.Invalid("invalid_nickname", "a nickname takes 40 characters")
	}
	other, err := a.friendOf(r)
	if err != nil {
		return err
	}
	me := caller(r).UserID
	err = a.keep(r.Context(), me, func(tx pgx.Tx) error {
		if name == "" {
			_, err := tx.Exec(r.Context(), "DELETE FROM friend_notes WHERE user_id = $1 AND friend_id = $2", me, other)
			return err
		}
		_, err := tx.Exec(r.Context(), `INSERT INTO friend_notes (user_id, friend_id, nickname) VALUES ($1, $2, $3)
			ON CONFLICT (user_id, friend_id) DO UPDATE SET nickname = $3`, me, other, name)
		return err
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// invite asks a friend to come and play, in a world that is open or on a server.
func (a *api) invite(w http.ResponseWriter, r *http.Request) error {
	in, ok := httpx.DecodeJSON[struct {
		Kind string `json:"kind"`
		Code string `json:"code"`
	}](w, r)
	if !ok {
		return nil
	}
	world := in.Kind == "world" && len(in.Code) == 8 && worldCode.MatchString(in.Code)
	if !world && (in.Kind != "server" || !serverCode.MatchString(in.Code)) {
		return httpx.Invalid("invalid_invitation", "kind is world or server, with its code")
	}
	other, err := a.friendOf(r)
	if err != nil {
		return err
	}
	me := caller(r).UserID
	if a.limiter != nil {
		if ok, retry := a.limiter.Allow(r.Context(), "community:invite:"+me.String(), friendsPerHour, time.Hour); !ok {
			w.Header().Set("Retry-After", strconv.Itoa(int(retry.Seconds())+1))
			return &httpx.Error{Status: http.StatusTooManyRequests, Code: "rate_limited", Detail: "too many invitations; try again later"}
		}
	}
	err = a.keep(r.Context(), me, func(tx pgx.Tx) error {
		_, err := event.Enqueue(r.Context(), tx, friendInvited, map[string]string{"from_id": me.String(), "to_id": other.String(), "kind": in.Kind, "code": in.Code})
		return err
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// friendIDs are the accepted friends of somebody.
func (a *api) friendIDs(ctx context.Context, user uuid.UUID) ([]uuid.UUID, error) {
	rows, _ := a.pool.Query(ctx, "SELECT CASE WHEN from_id = $1 THEN to_id ELSE from_id END FROM friends WHERE accepted AND (from_id = $1 OR to_id = $1)", user)
	return pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
}

// moved tells the friends that somebody came, went or does something else.
func (a *api) moved(ctx context.Context, user uuid.UUID) error {
	friends, err := a.friendIDs(ctx, user)
	if err == nil {
		event.Changed(ctx, friends...)
	}
	return err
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
	var news bool // a launcher says it every minute, and friends hear only of a change
	err := a.keep(r.Context(), me, func(tx pgx.Tx) error {
		err := tx.QueryRow(r.Context(), `SELECT NOT EXISTS (SELECT 1 FROM presence WHERE user_id = $1 AND NOT gone
			AND playing = $2 AND code = $3 AND seen_at > now() - interval '3 minutes')`, me, in.Playing, in.Code).Scan(&news)
		if err != nil {
			return err
		}
		_, err = tx.Exec(r.Context(), `INSERT INTO presence (user_id, playing, code) VALUES ($1, $2, $3)
			ON CONFLICT (user_id) DO UPDATE SET playing = $2, code = $3, seen_at = now(), gone = false`, me, in.Playing, in.Code)
		return err
	})
	if err != nil {
		return err
	}
	if news {
		if err := a.moved(r.Context(), me); err != nil {
			return err
		}
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (a *api) disappear(w http.ResponseWriter, r *http.Request) error {
	me := caller(r).UserID
	tag, err := a.pool.Exec(r.Context(), "UPDATE presence SET gone = true, playing = '', code = '', seen_at = now() WHERE user_id = $1 AND NOT gone", me)
	if err != nil {
		return err
	}
	if tag.RowsAffected() > 0 {
		if err := a.moved(r.Context(), me); err != nil {
			return err
		}
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
