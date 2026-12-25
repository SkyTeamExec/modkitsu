package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/UnknowUser0/modkitsu/platform/auth"
	"github.com/UnknowUser0/modkitsu/platform/event"
	"github.com/UnknowUser0/modkitsu/platform/httpx"
)

var errNoUser = errors.New("no such user")

func isNoRows(err error) bool { return errors.Is(err, pgx.ErrNoRows) }

// audit records an action of staff or on the account's security, in the same
// transaction as the change. data must not contain personal data.
func audit(ctx context.Context, tx pgx.Tx, actor *uuid.UUID, action string, target *uuid.UUID, data map[string]string) error {
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	if data == nil {
		data = map[string]string{}
	}
	_, err = tx.Exec(ctx, "INSERT INTO audit_log (id, actor_id, action, target_id, data) VALUES ($1, $2, $3, $4, $5)",
		id, actor, action, target, data)
	if err != nil {
		return fmt.Errorf("audit %s: %w", action, err)
	}
	return nil
}

func (a *api) me(w http.ResponseWriter, r *http.Request) {
	p := caller(r)
	// A session that still owes its second factor learns only what it needs to give it.
	if p.MFAPending {
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"mfa_required": true, "csrf_token": p.CSRF})
		return
	}
	var username, name, avatar string
	var role auth.Role
	var enabled bool
	err := a.pool.QueryRow(r.Context(), `SELECT username, display_name, avatar_url, role,
			EXISTS (SELECT 1 FROM mfa_credentials WHERE user_id = id AND confirmed_at IS NOT NULL)
		FROM users WHERE id = $1`, p.UserID).Scan(&username, &name, &avatar, &role, &enabled)
	if err != nil {
		internalError(w, r, err)
		return
	}
	out := map[string]any{"id": p.UserID, "username": username, "display_name": name, "avatar_url": avatar, "role": role}
	if p.Token {
		out["role"] = p.Role
	} else {
		out["csrf_token"], out["mfa_enabled"], out["mfa_passed"] = p.CSRF, enabled, p.MFA
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// export returns everything stored about the caller except secrets and their hashes.
func (a *api) export(w http.ResponseWriter, r *http.Request) {
	var out json.RawMessage
	err := a.pool.QueryRow(r.Context(), `SELECT jsonb_build_object(
		'user', (SELECT to_jsonb(u) - 'deleted_at' FROM users u WHERE u.id = $1),
		'oauth_accounts', (SELECT coalesce(jsonb_agg(jsonb_build_object('provider', provider, 'provider_user_id', provider_user_id)), '[]')
			FROM oauth_accounts WHERE user_id = $1),
		'sessions', (SELECT coalesce(jsonb_agg(jsonb_build_object('created_at', created_at, 'expires_at', expires_at)), '[]')
			FROM sessions WHERE user_id = $1),
		'api_tokens', (SELECT coalesce(jsonb_agg(jsonb_build_object('id', id, 'name', name, 'scopes', scopes,
			'created_at', created_at, 'expires_at', expires_at, 'last_used_at', last_used_at)), '[]')
			FROM api_tokens WHERE user_id = $1),
		'two_factor_enabled', EXISTS (SELECT 1 FROM mfa_credentials WHERE user_id = $1 AND confirmed_at IS NOT NULL),
		'audit_log', (SELECT coalesce(jsonb_agg(jsonb_build_object('action', action, 'at', at, 'data', data) ORDER BY at), '[]')
			FROM audit_log WHERE actor_id = $1 OR target_id = $1))`, caller(r).UserID).Scan(&out)
	if err != nil {
		internalError(w, r, err)
		return
	}
	w.Header().Set("Content-Disposition", `attachment; filename="modkitsu-account.json"`)
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (a *api) deleteMe(w http.ResponseWriter, r *http.Request) {
	id := caller(r).UserID
	err := pgx.BeginFunc(r.Context(), a.pool, func(tx pgx.Tx) error {
		ctx := r.Context()
		tag, err := tx.Exec(ctx, `UPDATE users SET username = 'deleted-' || id, display_name = '', avatar_url = '',
			role = 'user', deleted_at = now() WHERE id = $1 AND deleted_at IS NULL`, id)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		for _, table := range []string{"oauth_accounts", "sessions", "mfa_credentials", "api_tokens"} {
			if _, err := tx.Exec(ctx, "DELETE FROM "+table+" WHERE user_id = $1", id); err != nil {
				return fmt.Errorf("delete %s: %w", table, err)
			}
		}
		if err := audit(ctx, tx, &id, "user.deleted", &id, nil); err != nil {
			return err
		}
		_, err = event.Enqueue(ctx, tx, userDeleted, map[string]uuid.UUID{"user_id": id})
		return err
	})
	if err != nil {
		internalError(w, r, err)
		return
	}
	setCookie(w, auth.SessionCookie, "", -1)
	w.WriteHeader(http.StatusNoContent)
}

// getUser finds a person by user name or id: teams, reports and appeals hold
// ids, people know names. Only for people signed in, and only what they show.
func (a *api) getUser(w http.ResponseWriter, r *http.Request) {
	who, column := r.PathValue("user"), "lower(username) = lower($1)"
	if id, err := uuid.Parse(who); err == nil {
		who, column = id.String(), "id = $1::uuid"
	} else if !utf8.ValidString(who) || strings.ContainsRune(who, 0) {
		notFound(w)
		return
	}
	var id uuid.UUID
	var username, name string
	err := a.pool.QueryRow(r.Context(), "SELECT id, username, display_name FROM users WHERE deleted_at IS NULL AND "+column, who).
		Scan(&id, &username, &name)
	switch {
	case isNoRows(err):
		notFound(w)
	case err != nil:
		internalError(w, r, err)
	default:
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"id": id, "username": username, "display_name": name})
	}
}

// changeRole updates a role and audits it in one transaction. actor is nil on the command line.
func changeRole(ctx context.Context, pool *pgxpool.Pool, actor *uuid.UUID, target uuid.UUID, role auth.Role) error {
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		var old string
		err := tx.QueryRow(ctx, "SELECT role FROM users WHERE id = $1 AND deleted_at IS NULL FOR UPDATE", target).Scan(&old)
		if isNoRows(err) {
			return errNoUser
		}
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "UPDATE users SET role = $2 WHERE id = $1", target, role); err != nil {
			return err
		}
		return audit(ctx, tx, actor, "user.role_changed", &target, map[string]string{"old": old, "new": string(role)})
	})
}

func (a *api) setRole(w http.ResponseWriter, r *http.Request) {
	target, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		notFound(w)
		return
	}
	in, ok := httpx.DecodeJSON[struct {
		Role auth.Role `json:"role"`
	}](w, r)
	if !ok {
		return
	}
	actor := caller(r).UserID
	switch {
	case !in.Role.Valid():
		invalid(w, "invalid_role", "role must be user, creator, moderator or admin")
		return
	case target == actor:
		// Keeps the last administrator from locking everyone out.
		httpx.WriteProblem(w, http.StatusConflict, "cannot_change_own_role", "ask another administrator")
		return
	}
	switch err := changeRole(r.Context(), a.pool, &actor, target, in.Role); {
	case errors.Is(err, errNoUser):
		notFound(w)
	case err != nil:
		internalError(w, r, err)
	default:
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"id": target, "role": in.Role})
	}
}

// findUser resolves a username for the admin commands. Names are first come,
// first served, so it also returns the provider accounts to show who this is.
func findUser(ctx context.Context, pool *pgxpool.Pool, username string) (id uuid.UUID, accounts string, err error) {
	err = pool.QueryRow(ctx, `SELECT u.id, coalesce(string_agg(o.provider || ':' || o.provider_user_id, ', '), '')
		FROM users u LEFT JOIN oauth_accounts o ON o.user_id = u.id
		WHERE lower(u.username) = lower($1) AND u.deleted_at IS NULL GROUP BY u.id`, username).Scan(&id, &accounts)
	if isNoRows(err) {
		err = fmt.Errorf("no user %q: sign in once first", username)
	}
	return id, accounts, err
}

// grantAdmin is "identity grant-admin <username>", the way to the first admin.
func grantAdmin(ctx context.Context, pool *pgxpool.Pool, args []string) error {
	if len(args) != 1 {
		return errors.New("usage: identity grant-admin <username>")
	}
	id, accounts, err := findUser(ctx, pool, args[0])
	if err != nil {
		return err
	}
	if err := changeRole(ctx, pool, nil, id, auth.RoleAdmin); err != nil {
		return err
	}
	fmt.Printf("granted admin to %s (user %s, %s); rights apply after two-factor is set up\n", args[0], id, accounts)
	return nil
}

// resetMFA is "identity reset-mfa <username>", the only way back for someone who
// lost their authenticator: there are no recovery codes. It signs them out.
func resetMFA(ctx context.Context, pool *pgxpool.Pool, args []string) error {
	if len(args) != 1 {
		return errors.New("usage: identity reset-mfa <username>")
	}
	id, accounts, err := findUser(ctx, pool, args[0])
	if err != nil {
		return err
	}
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, "DELETE FROM mfa_credentials WHERE user_id = $1", id)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return fmt.Errorf("%q has no two-factor to reset", args[0])
		}
		if _, err := tx.Exec(ctx, "DELETE FROM sessions WHERE user_id = $1", id); err != nil {
			return err
		}
		return audit(ctx, tx, nil, "mfa.reset", &id, nil)
	})
	if err != nil {
		return err
	}
	fmt.Printf("reset two-factor of %s (user %s, %s)\n", args[0], id, accounts)
	return nil
}
