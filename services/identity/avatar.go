package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/UnknowUser0/modkitsu/platform/httpx"
	"github.com/UnknowUser0/modkitsu/platform/picture"
)

const avatarSize = 256

// makeAvatar cuts the middle square out of an image and scales it down.
func makeAvatar(raw []byte) ([]byte, error) { return picture.Cover(raw, avatarSize, avatarSize) }

// avatarHosts are where the providers keep pictures, next to their own API.
var avatarHosts = []string{"avatars.githubusercontent.com", "cdn.discordapp.com", "secure.gravatar.com", "cdn.modrinth.com",
	"avatars.steamstatic.com", "avatars.akamai.steamstatic.com", "avatars.fastly.steamstatic.com", "avatars.cloudflare.steamstatic.com"}

// allowedAvatar keeps the address in a provider's answer from sending us elsewhere,
// such as into our own network.
func allowedAvatar(p providerConfig, address string) bool {
	u, err := url.Parse(address)
	if err != nil || u.User != nil {
		return false
	}
	api, err := url.Parse(p.UserURL)
	if err == nil && u.Host != "" && u.Scheme == api.Scheme && u.Host == api.Host {
		return true
	}
	return u.Scheme == "https" && slices.Contains(avatarHosts, u.Host)
}

var avatarClient = &http.Client{Timeout: 4 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

// importAvatar copies the provider's picture for whoever never had one. Signing in
// goes on without it if that fails; the next time tries again.
func (a *api) importAvatar(ctx context.Context, user uuid.UUID, p providerConfig, address string) {
	if !allowedAvatar(p, address) {
		return
	}
	err := func() error {
		var known bool
		if err := a.pool.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM user_avatars WHERE user_id = $1)", user).Scan(&known); err != nil || known {
			return err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
		if err != nil {
			return err
		}
		res, err := avatarClient.Do(req)
		if err != nil {
			return errors.New("not reachable") // the error would name the account
		}
		defer func() { _ = res.Body.Close() }()
		if res.StatusCode != http.StatusOK {
			return fmt.Errorf("status %d", res.StatusCode)
		}
		raw, err := io.ReadAll(io.LimitReader(res.Body, picture.MaxBytes))
		if err != nil {
			return err
		}
		small, err := makeAvatar(raw)
		if err != nil {
			return err
		}
		_, err = a.saveAvatar(ctx, user, small)
		return err
	}()
	if err != nil {
		slog.WarnContext(ctx, "picture not copied", "error", err)
	}
}

// saveAvatar stores a picture, or with nil that there shall be none, and returns
// its path. The path changes with the picture, so it can be cached for good.
func (a *api) saveAvatar(ctx context.Context, user uuid.UUID, picture []byte) (path string, err error) {
	if picture != nil {
		sum := sha256.Sum256(picture)
		path = "/v1/users/" + user.String() + "/avatar?v=" + hex.EncodeToString(sum[:6])
	}
	return path, pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		// The row lock keeps a deletion of the account from passing in between.
		tag, err := tx.Exec(ctx, "UPDATE users SET avatar_url = $2 WHERE id = $1 AND deleted_at IS NULL", user, path)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return errNoUser
		}
		_, err = tx.Exec(ctx, `INSERT INTO user_avatars (user_id, jpeg) VALUES ($1, $2)
			ON CONFLICT (user_id) DO UPDATE SET jpeg = excluded.jpeg, updated_at = now()`, user, picture)
		return err
	})
}

func (a *api) putAvatar(w http.ResponseWriter, r *http.Request) {
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, picture.MaxBytes))
	if err != nil {
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			httpx.WriteProblem(w, http.StatusRequestEntityTooLarge, "body_too_large", "the picture may have at most 1 MiB")
			return
		}
		httpx.WriteProblem(w, http.StatusBadRequest, "invalid_body", "could not read the picture")
		return
	}
	small, err := makeAvatar(raw)
	if err != nil {
		invalid(w, "invalid_image", "the picture must be a PNG, JPEG or GIF of at most 4 megapixels")
		return
	}
	path, err := a.saveAvatar(r.Context(), caller(r).UserID, small)
	if err != nil {
		internalError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"avatar_url": path})
}

func (a *api) deleteAvatar(w http.ResponseWriter, r *http.Request) {
	if _, err := a.saveAvatar(r.Context(), caller(r).UserID, nil); err != nil {
		internalError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *api) getAvatar(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("user"))
	if err != nil {
		notFound(w)
		return
	}
	var picture []byte
	err = a.pool.QueryRow(r.Context(), "SELECT jpeg FROM user_avatars WHERE user_id = $1 AND jpeg IS NOT NULL", id).Scan(&picture)
	switch {
	case isNoRows(err):
		notFound(w)
		return
	case err != nil:
		internalError(w, r, err)
		return
	}
	// Without the version in it, the address may show another picture tomorrow.
	cache := "no-cache"
	if r.URL.Query().Has("v") {
		cache = "public, max-age=31536000, immutable"
	}
	w.Header().Set("Cache-Control", cache)
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(picture)
}
