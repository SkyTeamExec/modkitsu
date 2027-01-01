package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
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
	var renamed *time.Time
	err := a.pool.QueryRow(r.Context(), `SELECT username, display_name, avatar_url, role, renamed_at,
			EXISTS (SELECT 1 FROM mfa_credentials WHERE user_id = id AND confirmed_at IS NOT NULL)
		FROM users WHERE id = $1`, p.UserID).Scan(&username, &name, &avatar, &role, &renamed, &enabled)
	if err != nil {
		internalError(w, r, err)
		return
	}
	out := map[string]any{"id": p.UserID, "username": username, "display_name": name, "avatar_url": avatar, "role": role}
	if renamed != nil && time.Since(*renamed) < nameEvery {
		out["rename_after"] = renamed.Add(nameEvery)
	}
	if p.Token {
		out["role"] = p.Role
	} else {
		email, err := contact(r.Context(), a.pool, p.UserID)
		if err != nil {
			internalError(w, r, err)
			return
		}
		out["email"] = email
		out["csrf_token"], out["mfa_enabled"], out["mfa_passed"] = p.CSRF, enabled, p.MFA
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// export returns everything stored about the caller except secrets and their hashes.
func (a *api) export(w http.ResponseWriter, r *http.Request) {
	var out json.RawMessage
	err := a.pool.QueryRow(r.Context(), `SELECT jsonb_build_object(
		'user', (SELECT to_jsonb(u) - 'deleted_at' FROM users u WHERE u.id = $1),
		'oauth_accounts', (SELECT coalesce(jsonb_agg(jsonb_build_object('provider', provider, 'provider_user_id', provider_user_id, 'email', email)), '[]')
			FROM oauth_accounts WHERE user_id = $1),
		'picture_jpeg_base64', (SELECT translate(encode(jpeg, 'base64'), E'\\n', '') FROM user_avatars WHERE user_id = $1),
		'sessions', (SELECT coalesce(jsonb_agg(jsonb_build_object('device', device, 'created_at', created_at,
			'expires_at', expires_at, 'last_used_at', last_used_at)), '[]')
			FROM sessions WHERE user_id = $1),
		'api_tokens', (SELECT coalesce(jsonb_agg(jsonb_build_object('id', id, 'name', name, 'scopes', scopes,
			'created_at', created_at, 'expires_at', expires_at, 'last_used_at', last_used_at)), '[]')
			FROM api_tokens WHERE user_id = $1),
		'skins', (SELECT coalesce(jsonb_agg(jsonb_build_object('name', name, 'slim', slim, 'cape', cape, 'active', active, 'created_at', created_at,
			'png_base64', translate(encode(png, 'base64'), E'\\n', '')) ORDER BY id), '[]') FROM user_skins WHERE user_id = $1),
		'offline_player', (SELECT jsonb_build_object('name', name, 'uuid', uuid, 'renamed_at', renamed_at) FROM offline_players WHERE user_id = $1),
		'former_offline_names', (SELECT coalesce(jsonb_agg(name), '[]') FROM former_offline_names WHERE user_id = $1),
		'former_names', (SELECT coalesce(jsonb_agg(jsonb_build_object('name', name, 'held_until', held_until)), '[]') FROM former_names WHERE user_id = $1),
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
		for _, table := range []string{"oauth_accounts", "user_avatars", "sessions", "mfa_credentials", "api_tokens", "former_names", "user_skins", "offline_players", "former_offline_names"} {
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
// ids, people know names. Everybody may see it, so it is only what they show.
func (a *api) getUser(w http.ResponseWriter, r *http.Request) {
	who, column := r.PathValue("user"), "lower(username) = lower($1)"
	if id, err := uuid.Parse(who); err == nil {
		who, column = id.String(), "id = $1::uuid"
	} else if !utf8.ValidString(who) || strings.ContainsRune(who, 0) {
		notFound(w)
		return
	}
	rows, _ := a.pool.Query(r.Context(), "SELECT id, username, display_name, avatar_url, created_at FROM users WHERE deleted_at IS NULL AND "+column, who)
	found, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[person])
	switch {
	case isNoRows(err):
		notFound(w)
	case err != nil:
		internalError(w, r, err)
	default:
		httpx.WriteJSON(w, http.StatusOK, found)
	}
}

type person struct {
	ID          uuid.UUID `json:"id"`
	Username    string    `json:"username"`
	DisplayName string    `json:"display_name"`
	AvatarURL   string    `json:"avatar_url"`
	CreatedAt   time.Time `json:"created_at"`
}

// suggestUsers completes the start of a user name, for one who looks for somebody they know.
func (a *api) suggestUsers(w http.ResponseWriter, r *http.Request) {
	prefix := r.URL.Query().Get("q")
	// Two letters at least, so that this does not list everybody.
	if len(prefix) < 2 || len(prefix) > 32 || !utf8.ValidString(prefix) || strings.ContainsRune(prefix, 0) {
		invalid(w, "invalid_query", "q must be 2 to 32 letters of the start of a user name")
		return
	}
	rows, _ := a.pool.Query(r.Context(), `SELECT id, username, display_name, avatar_url, created_at FROM users
		WHERE deleted_at IS NULL AND starts_with(lower(username), lower($1)) ORDER BY lower(username) LIMIT 6`, prefix)
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[person])
	if err != nil {
		internalError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "next_cursor": nil})
}

// listUsers is for administrators, who look for the person whose role they change.
func (a *api) listUsers(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit, after := 20, q.Get("cursor")
	if v := q.Get("limit"); v != "" {
		var err error
		if limit, err = strconv.Atoi(v); err != nil || limit < 1 || limit > 100 {
			invalid(w, "invalid_limit", "limit must be 1 to 100")
			return
		}
	}
	if after != "" && !usernamePattern.MatchString(after) {
		invalid(w, "invalid_cursor", "cursor is not one this list returned")
		return
	}
	prefix := q.Get("q")
	if !utf8.ValidString(prefix) || strings.ContainsRune(prefix, 0) || len(prefix) > 64 {
		invalid(w, "invalid_query", "q must be the start of a user name")
		return
	}
	type listed struct {
		person
		Role       auth.Role  `json:"role"`
		Providers  []string   `json:"providers"`
		MFA        bool       `json:"mfa"`
		LastSignIn *time.Time `json:"last_sign_in"` // of the sessions that have not ended
	}
	rows, _ := a.pool.Query(r.Context(), `SELECT id, username, display_name, avatar_url, created_at, role,
			ARRAY(SELECT provider FROM oauth_accounts o WHERE o.user_id = users.id ORDER BY provider),
			EXISTS (SELECT 1 FROM mfa_credentials m WHERE m.user_id = users.id AND confirmed_at IS NOT NULL),
			(SELECT max(s.created_at) FROM sessions s WHERE s.user_id = users.id AND s.expires_at > now())
		FROM users
		WHERE deleted_at IS NULL AND lower(username) > $1 AND starts_with(lower(username), lower($2))
		ORDER BY lower(username) LIMIT $3`, after, prefix, limit+1)
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[listed])
	if err != nil {
		internalError(w, r, err)
		return
	}
	var next *string
	if len(items) > limit {
		items = items[:limit]
		last := strings.ToLower(items[limit-1].Username)
		next = &last
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "next_cursor": next})
}

var usernamePattern = regexp.MustCompile(`^[A-Za-z0-9_-]{3,32}$`)

// reservedNames would let a person pass for the site or for the makers of the game.
var reservedNames = []string{"admin", "administrator", "mod", "moderator", "modkitsu", "minecraft", "mojang", "official", "root", "staff", "support", "system"}

const (
	nameHeld  = 30 * 24 * time.Hour // how long a name that was given up stays with its owner
	nameEvery = 7 * 24 * time.Hour  // how long until a name can change again
	nameFree  = 24 * time.Hour      // how long somebody new may look for a name
)

var (
	errNameHeld     = errors.New("somebody else gave up this name a short time ago")
	errNameReserved = errors.New("this name is reserved")
)

type renamedError struct{ until time.Time }

func (e renamedError) Error() string { return "renamed until " + e.until.String() }

// holdName keeps the old name of somebody for them. Both names are in lower case. It runs after the change, so that
// two people who want one name have waited for each other at the unique index.
func holdName(ctx context.Context, tx pgx.Tx, user uuid.UUID, old, name string, created time.Time) error {
	var held bool
	if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM former_names WHERE name = $1 AND user_id <> $2 AND held_until > now())", name, user).Scan(&held); err != nil {
		return err
	}
	if held {
		return errNameHeld
	}
	var renamed *time.Time
	if err := tx.QueryRow(ctx, "SELECT renamed_at FROM users WHERE id = $1", user).Scan(&renamed); err != nil {
		return err
	}
	back, err := tx.Exec(ctx, "DELETE FROM former_names WHERE name = $1", name)
	switch {
	case err != nil:
		return err
	case renamed != nil && time.Since(*renamed) < nameEvery:
		// Going back is no new name, so it does not count as one.
		if back.RowsAffected() > 0 {
			return nil
		}
		return renamedError{renamed.Add(nameEvery)}
	case time.Since(created) < nameFree:
		return nil
	}
	if _, err = tx.Exec(ctx, "UPDATE users SET renamed_at = now() WHERE id = $1", user); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO former_names (user_id, name, held_until) VALUES ($1, $2, $3)
		ON CONFLICT (name) DO UPDATE SET user_id = excluded.user_id, held_until = excluded.held_until`, user, old, time.Now().Add(nameHeld))
	return err
}

// patchMe changes how a person is called.
func (a *api) patchMe(w http.ResponseWriter, r *http.Request) {
	in, ok := httpx.DecodeJSON[struct {
		Username    *string `json:"username"`
		DisplayName *string `json:"display_name"`
	}](w, r)
	if !ok {
		return
	}
	if in.Username != nil {
		// Whoever is called like an id would be found in place of its owner.
		if _, err := uuid.Parse(*in.Username); err == nil || !usernamePattern.MatchString(*in.Username) || strings.HasPrefix(strings.ToLower(*in.Username), "deleted-") {
			invalid(w, "invalid_username", "username must be 3 to 32 of A-Z, a-z, 0-9, _ and -")
			return
		}
	}
	if in.DisplayName != nil {
		*in.DisplayName = strings.TrimSpace(*in.DisplayName)
		if utf8.RuneCountInString(*in.DisplayName) > 64 || strings.ContainsFunc(*in.DisplayName, unsafeInName) {
			invalid(w, "invalid_display_name", "display_name must be at most 64 characters on one line")
			return
		}
	}
	ctx, user := r.Context(), caller(r).UserID
	var changed person
	err := pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		var old string
		if err := tx.QueryRow(ctx, "SELECT username FROM users WHERE id = $1 FOR UPDATE", user).Scan(&old); err != nil {
			return err
		}
		rows, _ := tx.Query(ctx, `UPDATE users SET username = coalesce($2, username), display_name = coalesce($3, display_name)
			WHERE id = $1 RETURNING id, username, display_name, avatar_url, created_at`, user, in.Username, in.DisplayName)
		var err error
		if changed, err = pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[person]); err != nil || strings.EqualFold(changed.Username, old) {
			return err // the same name, perhaps with other capitals
		}
		name := strings.ToLower(changed.Username)
		if slices.Contains(reservedNames, name) {
			return errNameReserved
		}
		return holdName(ctx, tx, user, strings.ToLower(old), name, changed.CreatedAt)
	})
	if errors.Is(err, errNameReserved) {
		invalid(w, "invalid_username", err.Error())
		return
	}
	if e, ok := errors.AsType[renamedError](err); ok {
		httpx.WriteProblem(w, http.StatusConflict, "renamed_recently", "you can take another name from "+e.until.UTC().Format("2 January 2006")+" on, or your old one now")
		return
	}
	if e, ok := errors.AsType[*pgconn.PgError](err); errors.Is(err, errNameHeld) || ok && e.Code == "23505" {
		httpx.WriteProblem(w, http.StatusConflict, "username_taken", "somebody else has this name")
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, changed)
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
