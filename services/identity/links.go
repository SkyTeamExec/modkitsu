package main

import (
	"errors"
	"net/http"
	"net/url"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/UnknowUser0/modkitsu/platform/auth"
	"github.com/UnknowUser0/modkitsu/platform/httpx"
)

// accountsPage is where the web app manages these; linking always ends there.
const accountsPage = "/settings/accounts"

var errLastWayIn = errors.New("the last way to sign in")

// usable are the providers people can sign in with here.
func (a *api) usable() []string {
	names := make([]string, 0, len(a.Providers))
	for name := range a.Providers {
		names = append(names, name)
	}
	return names
}

// listAccounts names the providers the caller can sign in with. We keep nothing
// else about those accounts that would be worth showing.
func (a *api) listAccounts(w http.ResponseWriter, r *http.Request) {
	rows, _ := a.pool.Query(r.Context(), "SELECT provider FROM oauth_accounts WHERE user_id = $1 ORDER BY provider", caller(r).UserID)
	items, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		internalError(w, r, err)
		return
	}
	if items == nil {
		items = []string{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

// startLink sends the caller to a provider to add it to their account. It is a POST
// with the CSRF token: were it a link, another site could add its own account.
func (a *api) startLink(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("provider")
	p, ok := a.Providers[name]
	if !ok {
		notFound(w)
		return
	}
	to, err := a.leave(w, name, p, accountsPage, caller(r).UserID)
	if err != nil {
		internalError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"url": to})
}

// finishLink adds what the provider confirmed. Whoever comes back must still be
// signed in as the one who left, two-factor included.
func (a *api) finishLink(w http.ResponseWriter, r *http.Request, f flow, prof profile) {
	ctx := r.Context()
	c, err := r.Cookie(auth.SessionCookie)
	if err != nil {
		a.backToAccounts(w, r, f, "expired")
		return
	}
	who, err := store{a.pool}.Introspect(ctx, auth.Credential{Session: c.Value})
	switch {
	case errors.Is(err, auth.ErrUnauthenticated), err == nil && (who.UserID != f.Link || who.MFAPending):
		a.backToAccounts(w, r, f, "expired")
		return
	case err != nil:
		internalError(w, r, err)
		return
	}
	problem := ""
	err = pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `INSERT INTO oauth_accounts (provider, provider_user_id, user_id, email) VALUES ($1, $2, $3, $4)
			ON CONFLICT (provider, provider_user_id) DO NOTHING`, f.Provider, prof.id, f.Link, prof.email)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 1 {
			return audit(ctx, tx, &f.Link, "account.linked", &f.Link, map[string]string{"provider": f.Provider})
		}
		// Nobody's account is taken from them: it stays where it was.
		var mine bool
		if err := tx.QueryRow(ctx, "SELECT user_id = $3 FROM oauth_accounts WHERE provider = $1 AND provider_user_id = $2",
			f.Provider, prof.id, f.Link).Scan(&mine); err != nil {
			return err
		}
		if !mine {
			problem = "taken"
		}
		return nil
	})
	if e, ok := errors.AsType[*pgconn.PgError](err); ok && e.Code == "23505" {
		// Another account of the same provider is linked already.
		problem, err = "second", nil
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	a.backToAccounts(w, r, f, problem)
}

// backToAccounts ends a flow on the settings page, which explains the problem if there is one.
func (a *api) backToAccounts(w http.ResponseWriter, r *http.Request, f flow, problem string) {
	q := url.Values{"linked": {f.Provider}}
	if problem != "" {
		q = url.Values{"problem": {problem}, "provider": {f.Provider}}
	}
	http.Redirect(w, r, a.WebURL+f.Redirect+"?"+q.Encode(), http.StatusSeeOther)
}

// unlink removes a provider, but never the last one that still lets the caller in.
func (a *api) unlink(w http.ResponseWriter, r *http.Request) {
	ctx, me, name := r.Context(), caller(r).UserID, r.PathValue("provider")
	err := pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		// One at a time, or two requests could each leave the other's.
		if _, err := tx.Exec(ctx, "SELECT 1 FROM users WHERE id = $1 FOR UPDATE", me); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, "DELETE FROM oauth_accounts WHERE user_id = $1 AND provider = $2", me, name)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return pgx.ErrNoRows
		}
		var left bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM oauth_accounts WHERE user_id = $1 AND provider = ANY($2))",
			me, a.usable()).Scan(&left); err != nil {
			return err
		}
		if !left {
			return errLastWayIn
		}
		return audit(ctx, tx, &me, "account.unlinked", &me, map[string]string{"provider": name})
	})
	switch {
	case errors.Is(err, errLastWayIn):
		httpx.WriteProblem(w, http.StatusConflict, "last_account", "link another provider first, or you could not sign in any more")
	case isNoRows(err):
		notFound(w)
	case err != nil:
		internalError(w, r, err)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}
