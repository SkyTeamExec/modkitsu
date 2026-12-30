package main

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/UnknowUser0/modkitsu/platform/httpx"
)

const (
	maxSkins     = 30 // and as many capes per user, so the lists need no pagination
	maxSkinBytes = 128 << 10
)

// A cape is one too; slim says nothing about it.
type skin struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	Slim      bool      `json:"slim"`
	Edition   string    `json:"edition"`
	Active    bool      `json:"active"`
	CreatedAt time.Time `json:"created_at"`
	URL       string    `json:"url"`
}

const skinColumns = "id, name, slim, edition, active, created_at, '/v1/users/' || user_id || '/skins/' || id"

// makeSkin accepts what the game does. Coding it anew drops everything else a file can carry.
func makeSkin(raw []byte, heights ...int) ([]byte, error) {
	c, err := png.DecodeConfig(bytes.NewReader(raw))
	if err != nil || c.Width != 64 || !slices.Contains(heights, c.Height) {
		return nil, errors.New("not a skin")
	}
	src, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	// Not premultiplied, or the colours under half transparent pixels would change.
	dst, ok := src.(*image.NRGBA)
	if !ok {
		dst = image.NewNRGBA(src.Bounds())
		draw.Draw(dst, dst.Rect, src, src.Bounds().Min, draw.Src)
	}
	var out bytes.Buffer
	err = png.Encode(&out, dst)
	return out.Bytes(), err
}

// capePixels is the SHA-256 of the pixels of foxCape in web/src/lib/skin/skin.ts, whose test names it too.
// shortcut: the only cape there is; without this check people can upload their own again.
const capePixels = "097dd8d1ff7ddf18e1be9a44d2b0db63112525c4cc83ea727bfd9de70264ba34"

func ourCape(picture []byte) bool {
	img, err := png.Decode(bytes.NewReader(picture))
	if err != nil {
		return false
	}
	pixels, ok := img.(*image.NRGBA)
	return ok && fmt.Sprintf("%x", sha256.Sum256(pixels.Pix)) == capePixels
}

func (a *api) listSkins(cape bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rows, _ := a.pool.Query(r.Context(), "SELECT "+skinColumns+" FROM user_skins WHERE user_id = $1 AND cape = $2 ORDER BY id DESC", caller(r).UserID, cape)
		items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[skin])
		if err != nil {
			internalError(w, r, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
	}
}

func (a *api) addSkin(w http.ResponseWriter, r *http.Request) {
	slim, err := strconv.ParseBool(r.URL.Query().Get("slim"))
	if err != nil {
		invalid(w, "invalid_model", "slim must be true or false")
		return
	}
	edition := r.URL.Query().Get("edition")
	switch edition {
	case "":
		edition = "java"
	case "java", "bedrock":
	default:
		invalid(w, "invalid_edition", "edition must be java or bedrock")
		return
	}
	a.keepSkin(w, r, edition, slim, false)
}

func (a *api) addCape(w http.ResponseWriter, r *http.Request) { a.keepSkin(w, r, "java", false, true) }

func (a *api) keepSkin(w http.ResponseWriter, r *http.Request, edition string, slim, cape bool) {
	name := strings.TrimSpace(r.URL.Query().Get("name"))
	if name == "" || !utf8.ValidString(name) || utf8.RuneCountInString(name) > 64 || strings.ContainsFunc(name, unsafeInName) {
		invalid(w, "invalid_name", "name must be 1 to 64 characters on one line")
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxSkinBytes))
	if err != nil {
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			httpx.WriteProblem(w, http.StatusRequestEntityTooLarge, "body_too_large", "the picture may have at most 128 KiB")
			return
		}
		httpx.WriteProblem(w, http.StatusBadRequest, "invalid_body", "could not read the picture")
		return
	}
	heights, code, says := []int{64, 32}, "invalid_skin", "a skin is a PNG of 64 by 64 or 64 by 32 pixels"
	if cape {
		heights, code, says = []int{32}, "invalid_cape", "a cape is a PNG of 64 by 32 pixels"
	}
	picture, err := makeSkin(raw, heights...)
	if err == nil && cape && !ourCape(picture) {
		err, says = errors.New("not our cape"), "only the cape of ModKitsu can be worn for now"
	}
	if err != nil {
		invalid(w, code, says)
		return
	}
	id, err := uuid.NewV7()
	if err != nil {
		internalError(w, r, err)
		return
	}
	ctx, user := r.Context(), caller(r).UserID
	var made skin
	err = pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		if err := lockUser(ctx, tx, user); err != nil {
			return err
		}
		if cape {
			// Whoever asks again gets the one they have.
			rows, _ := tx.Query(ctx, "SELECT "+skinColumns+" FROM user_skins WHERE user_id = $1 AND cape AND png = $2 LIMIT 1", user, picture)
			var err error
			if made, err = pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[skin]); !isNoRows(err) {
				return err
			}
		}
		rows, _ := tx.Query(ctx, `INSERT INTO user_skins (id, user_id, name, slim, png, cape, edition) SELECT $1, $2, $3, $4, $5, $7, $8
			WHERE (SELECT count(*) FROM user_skins WHERE user_id = $2 AND cape = $7) < $6 RETURNING `+skinColumns, id, user, name, slim, picture, maxSkins, cape, edition)
		made, err = pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[skin])
		return err
	})
	switch {
	case isNoRows(err):
		httpx.WriteProblem(w, http.StatusConflict, "too_many_skins", "delete one before adding another")
	case err != nil:
		internalError(w, r, err)
	default:
		httpx.WriteJSON(w, http.StatusCreated, made)
	}
}

func (a *api) wearSkin(cape bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		in, ok := httpx.DecodeJSON[struct {
			ID uuid.UUID `json:"id"`
		}](w, r)
		if !ok {
			return
		}
		ctx, user := r.Context(), caller(r).UserID
		err := pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
			if err := lockUser(ctx, tx, user); err != nil {
				return err
			}
			// Bedrock takes its skin from a file, so none of those is ever worn here.
			if _, err := tx.Exec(ctx, "UPDATE user_skins SET active = false WHERE user_id = $1 AND cape = $2 AND active", user, cape); err != nil {
				return err
			}
			tag, err := tx.Exec(ctx, "UPDATE user_skins SET active = true WHERE user_id = $1 AND cape = $2 AND id = $3 AND edition = 'java'", user, cape, in.ID)
			if err == nil && tag.RowsAffected() == 0 {
				return pgx.ErrNoRows
			}
			return err
		})
		a.changed(w, r, err)
	}
}

func (a *api) takeOffCape(w http.ResponseWriter, r *http.Request) {
	_, err := a.pool.Exec(r.Context(), "UPDATE user_skins SET active = false WHERE user_id = $1 AND cape AND active", caller(r).UserID)
	a.changed(w, r, err)
}

func (a *api) deleteSkin(cape bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := uuid.Parse(r.PathValue("id"))
		if err != nil {
			notFound(w)
			return
		}
		tag, err := a.pool.Exec(r.Context(), "DELETE FROM user_skins WHERE id = $1 AND user_id = $2 AND cape = $3", id, caller(r).UserID, cape)
		if err == nil && tag.RowsAffected() == 0 {
			err = pgx.ErrNoRows
		}
		a.changed(w, r, err)
	}
}

func (a *api) changed(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case isNoRows(err):
		notFound(w)
	case err != nil:
		internalError(w, r, err)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

// getWornSkin tells everybody which skin somebody wears, and the cape over it if there is one.
func (a *api) getWornSkin(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("user"))
	if err != nil {
		notFound(w)
		return
	}
	var worn struct {
		Slim bool    `json:"slim"`
		URL  string  `json:"url"`
		Cape *string `json:"cape,omitempty"`
	}
	const path = "'/v1/users/' || user_id || '/skins/' || id"
	err = a.pool.QueryRow(r.Context(), "SELECT slim, "+path+", (SELECT "+path+` FROM user_skins WHERE user_id = $1 AND active AND cape)
		FROM user_skins WHERE user_id = $1 AND active AND NOT cape`, id).Scan(&worn.Slim, &worn.URL, &worn.Cape)
	if err != nil {
		a.changed(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, worn)
}

func (a *api) getSkin(w http.ResponseWriter, r *http.Request) {
	user, err := uuid.Parse(r.PathValue("user"))
	id, err2 := uuid.Parse(r.PathValue("id"))
	if err != nil || err2 != nil {
		notFound(w)
		return
	}
	var picture []byte
	if err := a.pool.QueryRow(r.Context(), "SELECT png FROM user_skins WHERE id = $1 AND user_id = $2", id, user).Scan(&picture); err != nil {
		a.changed(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(picture)
}
