package main

import (
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/UnknowUser0/modkitsu/platform/auth"
	"github.com/UnknowUser0/modkitsu/platform/httpx"
)

const (
	tokenPrefix      = "mk_" // lets secret scanners recognise a leaked token
	defaultTokenDays = 90
	maxTokenDays     = 365
	maxTokens        = 50 // per user, so the list needs no pagination
)

type apiToken struct {
	ID         uuid.UUID  `json:"id"`
	Name       string     `json:"name"`
	Scopes     []string   `json:"scopes"`
	CreatedAt  time.Time  `json:"created_at"`
	ExpiresAt  time.Time  `json:"expires_at"`
	LastUsedAt *time.Time `json:"last_used_at"`
}

const tokenColumns = "id, name, scopes, created_at, expires_at, last_used_at"

func (a *api) listTokens(w http.ResponseWriter, r *http.Request) {
	rows, _ := a.pool.Query(r.Context(), "SELECT "+tokenColumns+" FROM api_tokens WHERE user_id = $1 ORDER BY id", caller(r).UserID)
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[apiToken])
	if err != nil {
		internalError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "next_cursor": nil})
}

func (a *api) createToken(w http.ResponseWriter, r *http.Request) {
	in, ok := httpx.DecodeJSON[struct {
		Name    string   `json:"name"`
		Scopes  []string `json:"scopes"`
		Expires *int     `json:"expires_in_days"`
	}](w, r)
	if !ok {
		return
	}
	days := defaultTokenDays
	if in.Expires != nil {
		days = *in.Expires
	}
	slices.Sort(in.Scopes)
	scopes := slices.Compact(in.Scopes)
	switch {
	case in.Name == "" || utf8.RuneCountInString(in.Name) > 100 || strings.ContainsRune(in.Name, 0):
		invalid(w, "invalid_name", "name must be 1 to 100 characters")
		return
	case len(scopes) == 0 || slices.ContainsFunc(scopes, func(s string) bool { return !slices.Contains(auth.Scopes, s) }):
		invalid(w, "invalid_scopes", "scopes must be one or more of "+strings.Join(auth.Scopes, ", "))
		return
	case days < 1 || days > maxTokenDays:
		invalid(w, "invalid_expiry", "expires_in_days must be 1 to 365")
		return
	}
	id, err := uuid.NewV7()
	if err != nil {
		internalError(w, r, err)
		return
	}
	userID, secret := caller(r).UserID, tokenPrefix+newSecret()
	var t apiToken
	err = pgx.BeginFunc(r.Context(), a.pool, func(tx pgx.Tx) error {
		// The lock makes the limit hold under concurrent requests.
		if _, err := tx.Exec(r.Context(), "SELECT 1 FROM users WHERE id = $1 FOR UPDATE", userID); err != nil {
			return err
		}
		rows, _ := tx.Query(r.Context(), `INSERT INTO api_tokens (id, user_id, name, token_hash, scopes, expires_at)
			SELECT $1, $2, $3, $4, $5, now() + make_interval(days => $6)
			WHERE (SELECT count(*) FROM api_tokens WHERE user_id = $2) < $7 RETURNING `+tokenColumns,
			id, userID, in.Name, digest(secret), scopes, days, maxTokens)
		t, err = pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[apiToken])
		return err
	})
	switch {
	case isNoRows(err):
		httpx.WriteProblem(w, http.StatusConflict, "too_many_tokens", "delete a token before creating another")
	case err != nil:
		internalError(w, r, err)
	default:
		// The only time the token is ever shown.
		httpx.WriteJSON(w, http.StatusCreated, struct {
			apiToken
			Token string `json:"token"`
		}{t, secret})
	}
}

func (a *api) deleteToken(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		notFound(w)
		return
	}
	// user_id in the condition: another user's token looks like a missing one.
	tag, err := a.pool.Exec(r.Context(), "DELETE FROM api_tokens WHERE id = $1 AND user_id = $2", id, caller(r).UserID)
	switch {
	case err != nil:
		internalError(w, r, err)
	case tag.RowsAffected() == 0:
		notFound(w)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

func invalid(w http.ResponseWriter, code, detail string) {
	httpx.WriteProblem(w, http.StatusUnprocessableEntity, code, detail)
}
