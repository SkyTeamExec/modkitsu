package main

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/UnknowUser0/modkitsu/platform/auth"
	"github.com/UnknowUser0/modkitsu/platform/httpx"
)

// The first match counts: most browsers also name the ones they descend from.
var (
	browsers = [][2]string{{"Edg", "Edge"}, {"OPR/", "Opera"}, {"SamsungBrowser/", "Samsung Internet"},
		{"Firefox/", "Firefox"}, {"FxiOS/", "Firefox"}, {"CriOS/", "Chrome"}, {"Chrome/", "Chrome"}, {"Safari/", "Safari"}}
	systems = [][2]string{{"Windows", "Windows"}, {"Android", "Android"}, {"iPhone", "iPhone"}, {"iPad", "iPad"},
		{"Macintosh", "macOS"}, {"CrOS", "ChromeOS"}, {"Linux", "Linux"}}
)

// device names a browser and system, as in "Firefox on Windows", or is empty.
func device(userAgent string) string {
	find := func(names [][2]string) string {
		for _, n := range names {
			if strings.Contains(userAgent, n[0]) {
				return n[1]
			}
		}
		return ""
	}
	browser, system := find(browsers), find(systems)
	if browser != "" && system != "" {
		return browser + " on " + system
	}
	return browser + system
}

type session struct {
	ID         uuid.UUID `json:"id"`
	Device     string    `json:"device"`
	Current    bool      `json:"current"`
	CreatedAt  time.Time `json:"created_at"`
	LastUsedAt time.Time `json:"last_used_at"`
	ExpiresAt  time.Time `json:"expires_at"`
}

// current is the digest of the session that asks. Only sessions reach its callers.
func current(r *http.Request) []byte {
	c, err := r.Cookie(auth.SessionCookie)
	if err != nil {
		return nil
	}
	return digest(c.Value)
}

func (a *api) listSessions(w http.ResponseWriter, r *http.Request) {
	// shortcut: the latest 100, a cursor if somebody has more
	rows, _ := a.pool.Query(r.Context(), `SELECT id, device, token_hash = $2 AS current, created_at, coalesce(last_used_at, created_at) AS used, expires_at
		FROM sessions WHERE user_id = $1 AND expires_at > now() ORDER BY current DESC, used DESC, id LIMIT 100`, caller(r).UserID, current(r))
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[session])
	if err != nil {
		internalError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "next_cursor": nil})
}

func (a *api) endSession(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		notFound(w)
		return
	}
	// user_id in the condition: another user's session looks like a missing one.
	var own bool
	err = a.pool.QueryRow(r.Context(), `WITH gone AS (DELETE FROM sessions WHERE id = $1 AND user_id = $2 AND token_hash <> $3)
		SELECT token_hash = $3 FROM sessions WHERE id = $1 AND user_id = $2`, id, caller(r).UserID, current(r)).Scan(&own)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		notFound(w)
	case err != nil:
		internalError(w, r, err)
	case own:
		httpx.WriteProblem(w, http.StatusConflict, "current_session", "sign out to end the session you are using")
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

// endOtherSessions leaves only the session that asks.
func (a *api) endOtherSessions(w http.ResponseWriter, r *http.Request) {
	if _, err := a.pool.Exec(r.Context(), "DELETE FROM sessions WHERE user_id = $1 AND token_hash <> $2", caller(r).UserID, current(r)); err != nil {
		internalError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
