package main

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/UnknowUser0/modkitsu/platform/auth"
)

const sessionTTL = 30 * 24 * time.Hour

// newSecret returns 256 random bits for sessions, CSRF and API tokens.
func newSecret() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b) // documented never to fail
	return base64.RawURLEncoding.EncodeToString(b)
}

// digest is what is stored: the secrets are random, so a fast hash is enough.
func digest(secret string) []byte {
	sum := sha256.Sum256([]byte(secret))
	return sum[:]
}

// gcm seals and opens with a random nonce in front; the additional data keeps
// a value from being moved to another purpose or user.
func (a *api) gcm() (cipher.AEAD, error) {
	block, err := aes.NewCipher(a.Key)
	if err != nil {
		return nil, fmt.Errorf("cipher: %w", err)
	}
	return cipher.NewGCMWithRandomNonce(block)
}

func (a *api) seal(plain []byte, purpose string) ([]byte, error) {
	g, err := a.gcm()
	if err != nil {
		return nil, err
	}
	return g.Seal(nil, nil, plain, []byte(purpose)), nil
}

func (a *api) open(sealed []byte, purpose string) ([]byte, error) {
	g, err := a.gcm()
	if err != nil {
		return nil, err
	}
	return g.Open(nil, nil, sealed, []byte(purpose))
}

// store introspects from the database, for this service's own routes and over gRPC.
type store struct{ pool *pgxpool.Pool }

func (s store) Introspect(ctx context.Context, c auth.Credential) (auth.Principal, error) {
	var p auth.Principal
	var enabled, passed bool
	var err error
	switch {
	case c.Token != "":
		p.Token = true
		var id uuid.UUID
		var lastUsed *time.Time
		err = s.pool.QueryRow(ctx, `SELECT t.id, t.last_used_at, t.scopes, u.id, u.username, u.role
			FROM api_tokens t JOIN users u ON u.id = t.user_id
			WHERE t.token_hash = $1 AND t.expires_at > now() AND u.deleted_at IS NULL`, digest(c.Token)).
			Scan(&id, &lastUsed, &p.Scopes, &p.UserID, &p.Username, &p.Role)
		if err == nil && (lastUsed == nil || time.Since(*lastUsed) > time.Minute) {
			if _, err := s.pool.Exec(ctx, "UPDATE api_tokens SET last_used_at = now() WHERE id = $1", id); err != nil {
				return auth.Principal{}, fmt.Errorf("touch token: %w", err)
			}
		}
	case c.Session != "":
		var lastUsed *time.Time
		err = s.pool.QueryRow(ctx, `SELECT s.last_used_at, u.id, u.username, u.role, s.csrf_token, s.mfa_passed, m.confirmed_at IS NOT NULL
			FROM sessions s JOIN users u ON u.id = s.user_id LEFT JOIN mfa_credentials m ON m.user_id = u.id
			WHERE s.token_hash = $1 AND s.expires_at > now() AND u.deleted_at IS NULL`, digest(c.Session)).
			Scan(&lastUsed, &p.UserID, &p.Username, &p.Role, &p.CSRF, &passed, &enabled)
		if err == nil && (lastUsed == nil || time.Since(*lastUsed) > time.Hour) {
			if _, err := s.pool.Exec(ctx, "UPDATE sessions SET last_used_at = now() WHERE token_hash = $1", digest(c.Session)); err != nil {
				return auth.Principal{}, fmt.Errorf("touch session: %w", err)
			}
		}
		p.MFA = enabled && passed
		p.MFAPending = enabled && !passed
	default:
		return auth.Principal{}, auth.ErrUnauthenticated
	}
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return auth.Principal{}, auth.ErrUnauthenticated
	case err != nil:
		return auth.Principal{}, fmt.Errorf("introspect: %w", err)
	}
	p.Role = effective(p.Role, p.MFA)
	return p, nil
}

// effective drops staff rights from anything that did not pass two-factor,
// which includes every API token.
func effective(r auth.Role, mfa bool) auth.Role {
	if !mfa && r.AtLeast(auth.RoleModerator) {
		return auth.RoleCreator
	}
	return r
}

// newSession stores a session and hands its token to the browser.
func (a *api) newSession(ctx context.Context, w http.ResponseWriter, userID uuid.UUID, device string) error {
	token := newSecret()
	_, err := a.pool.Exec(ctx, "INSERT INTO sessions (token_hash, user_id, csrf_token, expires_at, device) VALUES ($1, $2, $3, $4, $5)",
		digest(token), userID, newSecret(), time.Now().Add(sessionTTL), device)
	if err != nil {
		return fmt.Errorf("new session: %w", err)
	}
	setCookie(w, auth.SessionCookie, token, sessionTTL)
	return nil
}

// elevate marks the current session as having passed two-factor and replaces its
// secrets, so whatever was known before is worthless. It returns the new CSRF token.
func elevate(ctx context.Context, tx pgx.Tx, w http.ResponseWriter, r *http.Request) (string, error) {
	old, err := r.Cookie(auth.SessionCookie)
	if err != nil {
		return "", err
	}
	token, csrf := newSecret(), newSecret()
	var expires time.Time
	err = tx.QueryRow(ctx, `UPDATE sessions SET token_hash = $2, csrf_token = $3, mfa_passed = true
		WHERE token_hash = $1 RETURNING expires_at`, digest(old.Value), digest(token), csrf).Scan(&expires)
	if err != nil {
		return "", fmt.Errorf("elevate session: %w", err)
	}
	setCookie(w, auth.SessionCookie, token, time.Until(expires))
	return csrf, nil
}

// setCookie sets a __Host- cookie; a negative maxAge deletes it.
func setCookie(w http.ResponseWriter, name, value string, maxAge time.Duration) {
	seconds := int(maxAge.Seconds())
	if maxAge < 0 {
		seconds = -1
	}
	http.SetCookie(w, &http.Cookie{Name: name, Value: value, Path: "/", MaxAge: seconds,
		HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode})
}

func (a *api) logout(w http.ResponseWriter, r *http.Request) {
	c, err := r.Cookie(auth.SessionCookie)
	if err == nil {
		_, err = a.pool.Exec(r.Context(), "DELETE FROM sessions WHERE token_hash = $1", digest(c.Value))
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	setCookie(w, auth.SessionCookie, "", -1)
	w.WriteHeader(http.StatusNoContent)
}
