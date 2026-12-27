package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/color"
	_ "image/gif" // register the decoders
	"image/jpeg"
	_ "image/png"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/UnknowUser0/modkitsu/platform/httpx"
)

const (
	avatarSize      = 256
	maxAvatarBytes  = 1 << 20
	maxAvatarPixels = 1 << 22 // bounds what decoding allocates; a small file can claim any size
)

var errNotAnImage = errors.New("not a PNG, JPEG or GIF of at most 4 megapixels")

// makeAvatar cuts the middle square out of an image and scales it down. Coding it
// anew drops everything else a file can carry, such as where a photo was taken.
func makeAvatar(raw []byte) ([]byte, error) {
	c, _, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || c.Width < 1 || c.Height < 1 || int64(c.Width)*int64(c.Height) > maxAvatarPixels {
		return nil, errNotAnImage
	}
	src, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, errNotAnImage
	}
	b := src.Bounds()
	side := min(b.Dx(), b.Dy())
	left, top := b.Min.X+(b.Dx()-side)/2, b.Min.Y+(b.Dy()-side)/2
	size := min(side, avatarSize)
	dst := image.NewRGBA(image.Rect(0, 0, size, size))
	for y := range size {
		for x := range size {
			// The mean of the pixels that fall into this one, on white where they are transparent.
			var r, g, bl, n uint64
			for sy := top + y*side/size; sy < top+(y+1)*side/size; sy++ {
				for sx := left + x*side/size; sx < left+(x+1)*side/size; sx++ {
					pr, pg, pb, pa := src.At(sx, sy).RGBA()
					white := uint64(0xffff - pa)
					r, g, bl, n = r+uint64(pr)+white, g+uint64(pg)+white, bl+uint64(pb)+white, n+1
				}
			}
			dst.SetRGBA(x, y, color.RGBA{uint8(r / n >> 8), uint8(g / n >> 8), uint8(bl / n >> 8), 255})
		}
	}
	var out bytes.Buffer
	err = jpeg.Encode(&out, dst, &jpeg.Options{Quality: 85})
	return out.Bytes(), err
}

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
		raw, err := io.ReadAll(io.LimitReader(res.Body, maxAvatarBytes))
		if err != nil {
			return err
		}
		picture, err := makeAvatar(raw)
		if err != nil {
			return err
		}
		_, err = a.saveAvatar(ctx, user, picture)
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
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxAvatarBytes))
	if err != nil {
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			httpx.WriteProblem(w, http.StatusRequestEntityTooLarge, "body_too_large", "the picture may have at most 1 MiB")
			return
		}
		httpx.WriteProblem(w, http.StatusBadRequest, "invalid_body", "could not read the picture")
		return
	}
	picture, err := makeAvatar(raw)
	if err != nil {
		invalid(w, "invalid_image", "the picture must be a PNG, JPEG or GIF of at most 4 megapixels")
		return
	}
	path, err := a.saveAvatar(r.Context(), caller(r).UserID, picture)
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
