package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/UnknowUser0/modkitsu/platform/httpx"
)

// Somebody who signs in with a provider for the first time may have an account already, with the same
// confirmed address at another provider. An address is no proof (it may be somebody else's by now), so it
// opens nothing: they are asked, and to link the two they sign in to the old account first.

const pendingCookie = "__Host-pending"

// pending is who a provider confirmed, sealed in a cookie until they have chosen.
type pending struct {
	Provider, ID, Username, Name, Avatar, Email string
	Redirect                                    string
	Expires                                     time.Time
}

func (p pending) profile() profile { return profile{p.ID, p.Username, p.Name, p.Avatar, p.Email} }

// sameAddress lists the providers of the accounts with this confirmed address that have room for
// another provider. None if the profile is known already.
func (a *api) sameAddress(ctx context.Context, provider string, prof profile) ([]string, error) {
	if prof.email == "" {
		return nil, nil
	}
	rows, _ := a.pool.Query(ctx, `SELECT provider FROM oauth_accounts o
		WHERE lower(email) = lower($1) AND provider = ANY($2)
			AND NOT EXISTS (SELECT 1 FROM oauth_accounts WHERE provider = $3 AND (user_id = o.user_id OR provider_user_id = $4))
		GROUP BY provider ORDER BY array_position($5::text[], provider)`, prof.email, a.usable(), provider, prof.id, providerOrder)
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// askFirst keeps the profile and sends the browser to the page that asks.
func (a *api) askFirst(w http.ResponseWriter, r *http.Request, f flow, prof profile) {
	raw, err := json.Marshal(pending{f.Provider, prof.id, prof.username, prof.name, prof.avatar, prof.email, f.Redirect, time.Now().Add(flowTTL)})
	if err == nil {
		raw, err = a.seal(raw, pendingCookie)
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	setCookie(w, pendingCookie, base64.RawURLEncoding.EncodeToString(raw), flowTTL)
	http.Redirect(w, r, a.WebURL+"/signin/link", http.StatusSeeOther)
}

func (a *api) readPending(r *http.Request) (p pending, ok bool) {
	c, err := r.Cookie(pendingCookie)
	if err != nil {
		return p, false
	}
	raw, err := base64.RawURLEncoding.DecodeString(c.Value)
	if err != nil {
		return p, false
	}
	if raw, err = a.open(raw, pendingCookie); err != nil || json.Unmarshal(raw, &p) != nil {
		return p, false
	}
	_, usable := a.Providers[p.Provider]
	return p, usable && time.Now().Before(p.Expires)
}

// getPending tells the page what to ask. It only goes to the browser of whoever confirmed the address.
func (a *api) getPending(w http.ResponseWriter, r *http.Request) {
	p, ok := a.readPending(r)
	if !ok {
		notFound(w)
		return
	}
	with, err := a.sameAddress(r.Context(), p.Provider, p.profile())
	if err != nil {
		internalError(w, r, err)
		return
	}
	if with == nil {
		with = []string{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"provider": p.Provider, "email": p.Email, "with": with})
}

// separate makes a new account after all. The cookie does not come along from other sites (SameSite).
func (a *api) separate(w http.ResponseWriter, r *http.Request) {
	p, ok := a.readPending(r)
	if !ok {
		if !a.backToSignIn(w, r, "expired", "") {
			notFound(w)
		}
		return
	}
	setCookie(w, pendingCookie, "", -1)
	a.enter(w, r, p.Provider, p.profile(), p.Redirect)
}

// linkPending adds the provider to the account the caller has signed in to since, second factor included.
func (a *api) linkPending(w http.ResponseWriter, r *http.Request) {
	p, ok := a.readPending(r)
	if !ok {
		notFound(w)
		return
	}
	problem, err := a.attach(r.Context(), caller(r).UserID, p.Provider, p.profile())
	if err != nil {
		internalError(w, r, err)
		return
	}
	switch problem {
	case "taken":
		httpx.WriteProblem(w, http.StatusConflict, "account_taken", "it belongs to another account of ModKitsu")
	case "second":
		httpx.WriteProblem(w, http.StatusConflict, "second_account", "this account has another one of the same provider")
	default:
		setCookie(w, pendingCookie, "", -1)
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"redirect": p.Redirect})
	}
}

// attach links a confirmed profile to an account. The problem is taken or second.
func (a *api) attach(ctx context.Context, user uuid.UUID, provider string, prof profile) (problem string, err error) {
	err = pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `INSERT INTO oauth_accounts (provider, provider_user_id, user_id, email) VALUES ($1, $2, $3, $4)
			ON CONFLICT (provider, provider_user_id) DO NOTHING`, provider, prof.id, user, prof.email)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 1 {
			return audit(ctx, tx, &user, "account.linked", &user, map[string]string{"provider": provider})
		}
		// Nobody's account is taken from them: it stays where it was.
		var mine bool
		if err := tx.QueryRow(ctx, "SELECT user_id = $3 FROM oauth_accounts WHERE provider = $1 AND provider_user_id = $2",
			provider, prof.id, user).Scan(&mine); err != nil {
			return err
		}
		if !mine {
			problem = "taken"
		}
		return nil
	})
	if e, ok := errors.AsType[*pgconn.PgError](err); ok && e.Code == "23505" {
		// Another account of the same provider is linked already.
		return "second", nil
	}
	return problem, err
}
