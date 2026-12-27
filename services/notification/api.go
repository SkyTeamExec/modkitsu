package main

import (
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/UnknowUser0/modkitsu/platform/auth"
	"github.com/UnknowUser0/modkitsu/platform/event"
	"github.com/UnknowUser0/modkitsu/platform/httpx"
)

type api struct {
	pool *pgxpool.Pool
	live *live
}

type route struct {
	pattern string
	open    bool // also for who is not signed in
	handle  func(http.ResponseWriter, *http.Request) error
}

// routes is the single list of endpoints; the OpenAPI test walks it. All are
// the caller's own, for sessions only, except news about a public project.
func (a *api) routes() []route {
	return []route{
		{"GET /v1/me/notifications", false, a.inbox},
		{"POST /v1/me/notifications/read", false, a.read},
		{"GET /v1/me/notification-preferences", false, a.preferences},
		{"PUT /v1/me/notification-preferences", false, a.setPreferences},
		{"GET /v1/live", true, a.live.events},
		{"GET /v1/live/ticket", true, a.live.ticket},
	}
}

func (a *api) register(mux *http.ServeMux, m *auth.Middleware) {
	for _, r := range a.routes() {
		h := httpx.Handle(r.handle)
		serve := func(w http.ResponseWriter, req *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			h(w, req)
		}
		mine := m.Protect(auth.Rule{Role: auth.RoleUser}, serve)
		if !r.open {
			mux.Handle(r.pattern, mine)
			continue
		}
		anyone := m.Public(0, serve)
		mux.HandleFunc(r.pattern, func(w http.ResponseWriter, req *http.Request) {
			// A sign-in that has ended is an error, so that the page finds out.
			if _, err := req.Cookie(auth.SessionCookie); err == nil {
				mine.ServeHTTP(w, req)
				return
			}
			anyone.ServeHTTP(w, req)
		})
	}
}

func userID(r *http.Request) uuid.UUID {
	p, _ := auth.From(r.Context())
	return p.UserID
}

type message struct {
	ID        uuid.UUID `json:"id"`
	Kind      string    `json:"kind"`
	Message   string    `json:"message"`
	Link      string    `json:"link"` // a path on the site
	CreatedAt time.Time `json:"created_at"`
	Read      bool      `json:"read"`
}

func (a *api) inbox(w http.ResponseWriter, r *http.Request) error {
	limit, before := 20, uuid.Max
	q, err := r.URL.Query(), error(nil)
	if v := q.Get("limit"); v != "" {
		if limit, err = strconv.Atoi(v); err != nil || limit < 1 || limit > 100 {
			return httpx.Invalid("invalid_limit", "limit must be 1 to 100")
		}
	}
	if v := q.Get("cursor"); v != "" {
		if before, err = uuid.Parse(v); err != nil {
			return httpx.Invalid("invalid_cursor", "cursor is not one this list returned")
		}
	}
	rows, _ := a.pool.Query(r.Context(), `SELECT id, kind, message, link, created_at, read_at IS NOT NULL
		FROM deliveries WHERE user_id = $1 AND channel = 'inbox' AND id < $2 ORDER BY id DESC LIMIT $3`, userID(r), before, limit+1)
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[message])
	if err != nil {
		return err
	}
	var unread int
	if err := a.pool.QueryRow(r.Context(), "SELECT count(*) FROM deliveries WHERE user_id = $1 AND channel = 'inbox' AND read_at IS NULL",
		userID(r)).Scan(&unread); err != nil {
		return err
	}
	var next *uuid.UUID
	if len(items) > limit {
		items = items[:limit]
		next = &items[limit-1].ID
	}
	if items == nil {
		items = []message{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "next_cursor": next, "unread": unread})
	return nil
}

// read marks the given notifications, or all of them.
func (a *api) read(w http.ResponseWriter, r *http.Request) error {
	in, ok := httpx.DecodeJSON[struct {
		IDs []uuid.UUID `json:"ids"`
	}](w, r)
	if !ok {
		return nil
	}
	if len(in.IDs) > 100 {
		return httpx.Invalid("invalid_ids", "name at most 100, or none for all")
	}
	if _, err := a.pool.Exec(r.Context(), `UPDATE deliveries SET read_at = now()
		WHERE user_id = $1 AND channel = 'inbox' AND read_at IS NULL AND ($2 OR id = ANY($3))`,
		userID(r), len(in.IDs) == 0, in.IDs); err != nil {
		return err
	}
	// The count in this person's other tabs.
	if err := announce(r.Context(), a.pool, "user:"+userID(r).String()); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

type preference struct {
	Kind  string `json:"kind"`
	Email bool   `json:"email"`
	Inbox bool   `json:"inbox"`
}

func (a *api) preferences(w http.ResponseWriter, r *http.Request) error {
	rows, _ := a.pool.Query(r.Context(), `SELECT k.kind, coalesce(p.email, k.kind = 'security'), coalesce(p.inbox, true)
		FROM unnest($2::text[]) WITH ORDINALITY k(kind, n) LEFT JOIN preferences p ON p.user_id = $1 AND p.kind = k.kind
		ORDER BY k.n`, userID(r), kinds)
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[preference])
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
	return nil
}

func (a *api) setPreferences(w http.ResponseWriter, r *http.Request) error {
	in, ok := httpx.DecodeJSON[struct {
		Items []preference `json:"items"`
	}](w, r)
	if !ok {
		return nil
	}
	if slices.ContainsFunc(in.Items, func(p preference) bool { return !slices.Contains(kinds, p.Kind) }) || len(in.Items) > len(kinds) {
		return httpx.Invalid("invalid_kind", "no such kind of notification")
	}
	user := userID(r)
	err := pgx.BeginFunc(r.Context(), a.pool, func(tx pgx.Tx) error {
		ctx := r.Context()
		if gone, err := event.Erased(ctx, tx, user); err != nil {
			return err
		} else if gone {
			return httpx.ErrNotFound
		}
		for _, p := range in.Items {
			if _, err := tx.Exec(ctx, `INSERT INTO preferences (user_id, kind, email, inbox) VALUES ($1, $2, $3, $4)
				ON CONFLICT (user_id, kind) DO UPDATE SET email = EXCLUDED.email, inbox = EXCLUDED.inbox`,
				user, p.Kind, p.Email, p.Inbox); err != nil {
				return err
			}
			// Off means off, also for what is still waiting to be sent.
			if !p.Email {
				if _, err := tx.Exec(ctx, "DELETE FROM deliveries WHERE user_id = $1 AND kind = $2 AND status = 'pending'",
					user, p.Kind); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
