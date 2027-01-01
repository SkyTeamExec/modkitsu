package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/UnknowUser0/modkitsu/platform/auth"
	"github.com/UnknowUser0/modkitsu/platform/httpx"
	"github.com/UnknowUser0/modkitsu/platform/picture"
)

// newsPost is one post of the news. Date is the day it is published from; without one it is a draft.
type newsPost struct {
	ID      uuid.UUID `json:"id"`
	Slug    string    `json:"slug"`
	Title   string    `json:"title"`
	Summary string    `json:"summary"`
	Body    string    `json:"body,omitempty"`
	Date    *string   `json:"date"`
	Banner  string    `json:"banner"`
}

type newsInput struct {
	Title   string  `json:"title"`
	Summary string  `json:"summary"`
	Body    string  `json:"body"`
	Date    *string `json:"date"`
}

const (
	newsColumns = "id, slug, title, summary, body, to_char(published_on, 'YYYY-MM-DD'), banner"
	// published is what everybody may read: a day that has come, counted in UTC.
	published = "published_on <= (now() AT TIME ZONE 'UTC')::date"
)

func newsInputFrom(w http.ResponseWriter, r *http.Request) (newsInput, bool, error) {
	in, ok := httpx.DecodeJSON[newsInput](w, r)
	if !ok {
		return in, false, nil
	}
	for _, field := range []struct {
		value *string
		name  string
		max   int
	}{{&in.Title, "title", 120}, {&in.Summary, "summary", 300}, {&in.Body, "text", 50000}} {
		*field.value = strings.TrimSpace(*field.value)
		if n := utf8.RuneCountInString(*field.value); n == 0 || n > field.max {
			return in, false, httpx.Invalid("invalid_post", "the "+field.name+" has 1 to "+strconv.Itoa(field.max)+" characters")
		}
	}
	if in.Date != nil {
		if _, err := time.Parse(time.DateOnly, *in.Date); err != nil {
			return in, false, httpx.Invalid("invalid_post", "the day is written as 2027-01-31")
		}
	}
	return in, true, nil
}

func (a *api) writeNews(w http.ResponseWriter, r *http.Request, where string) error {
	// The lists leave the texts out.
	columns := strings.Replace(newsColumns, "body", "''", 1)
	rows, _ := a.pool.Query(r.Context(), "SELECT "+columns+" FROM news "+where+
		" ORDER BY published_on DESC NULLS FIRST, created_at DESC, slug DESC LIMIT 200")
	posts, err := pgx.CollectRows(rows, pgx.RowToStructByPos[newsPost])
	if err != nil {
		return err
	}
	// shortcut: the newest 200 in one answer; page them when there are more.
	page(w, posts, 200, func(p newsPost) string { return p.Slug })
	return nil
}

func (a *api) listNews(w http.ResponseWriter, r *http.Request) error {
	return a.writeNews(w, r, "WHERE "+published)
}

func (a *api) listAllNews(w http.ResponseWriter, r *http.Request) error {
	return a.writeNews(w, r, "")
}

func oneNews(row pgx.Rows) (newsPost, error) {
	p, err := pgx.CollectExactlyOneRow(row, pgx.RowToStructByPos[newsPost])
	if errors.Is(err, pgx.ErrNoRows) {
		err = httpx.ErrNotFound
	}
	return p, err
}

// readable is what narrows a query to what the caller may read: administrators see drafts too.
func readable(r *http.Request) string {
	if caller(r).Role.AtLeast(auth.RoleAdmin) {
		return ""
	}
	return " AND " + published
}

func (a *api) getNews(w http.ResponseWriter, r *http.Request) error {
	rows, _ := a.pool.Query(r.Context(), "SELECT "+newsColumns+" FROM news WHERE slug = $1"+readable(r), r.PathValue("slug"))
	p, err := oneNews(rows)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, p)
	return nil
}

func (a *api) createNews(w http.ResponseWriter, r *http.Request) error {
	in, ok, err := newsInputFrom(w, r)
	if !ok {
		return err
	}
	base := strings.Join(strings.FieldsFunc(strings.ToLower(in.Title), func(c rune) bool {
		return (c < 'a' || c > 'z') && (c < '0' || c > '9')
	}), "-")
	if base = strings.TrimRight(base[:min(len(base), 60)], "-"); len(base) < 3 {
		base = "post"
	}
	var p newsPost
	err = pgx.BeginFunc(r.Context(), a.pool, func(tx pgx.Tx) error {
		// Two posts of one title are made one after the other.
		if _, err := tx.Exec(r.Context(), "SELECT pg_advisory_xact_lock(hashtext('news'))"); err != nil {
			return err
		}
		slug := base
		for n := 2; ; n++ {
			var taken bool
			if err := tx.QueryRow(r.Context(), "SELECT EXISTS (SELECT FROM news WHERE slug = $1)", slug).Scan(&taken); err != nil {
				return err
			}
			if !taken {
				break
			}
			slug = base + "-" + strconv.Itoa(n)
		}
		rows, _ := tx.Query(r.Context(), `INSERT INTO news (slug, title, summary, body, published_on)
			VALUES ($1, $2, $3, $4, $5::text::date) RETURNING `+newsColumns, slug, in.Title, in.Summary, in.Body, in.Date)
		if p, err = oneNews(rows); err != nil {
			return err
		}
		return auditTag(r, tx, "news.create", slug)
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, p)
	return nil
}

// changeNews runs one statement on the post of the path, and writes it down.
func (a *api) changeNews(r *http.Request, action, query string, args ...any) (p newsPost, err error) {
	id, err := pathID(r, "id")
	if err != nil {
		return p, err
	}
	err = pgx.BeginFunc(r.Context(), a.pool, func(tx pgx.Tx) error {
		rows, _ := tx.Query(r.Context(), query+" RETURNING "+newsColumns, append([]any{id}, args...)...)
		if p, err = oneNews(rows); err != nil {
			return err
		}
		return auditTag(r, tx, action, p.Slug)
	})
	return p, err
}

// putNews replaces the words and the day. The address stays, so that links keep working.
func (a *api) putNews(w http.ResponseWriter, r *http.Request) error {
	in, ok, err := newsInputFrom(w, r)
	if !ok {
		return err
	}
	p, err := a.changeNews(r, "news.update", `UPDATE news SET title = $2, summary = $3, body = $4,
		published_on = $5::text::date WHERE id = $1`, in.Title, in.Summary, in.Body, in.Date)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, p)
	return nil
}

func (a *api) deleteNews(w http.ResponseWriter, r *http.Request) error {
	if _, err := a.changeNews(r, "news.delete", "DELETE FROM news WHERE id = $1"); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (a *api) putNewsBanner(w http.ResponseWriter, r *http.Request) error {
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, picture.MaxBytes))
	if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
		return &httpx.Error{Status: http.StatusRequestEntityTooLarge, Code: "body_too_large", Detail: "the picture may have at most 1 MiB"}
	}
	if err != nil {
		return httpx.Invalid("invalid_image", "could not read the picture")
	}
	jpeg, err := picture.Cover(raw, 1200, 630)
	if err != nil {
		return httpx.Invalid("invalid_image", "the picture must be a PNG, JPEG or GIF of at most 4 megapixels")
	}
	sum := sha256.Sum256(jpeg)
	p, err := a.changeNews(r, "news.banner", `UPDATE news SET jpeg = $2,
		banner = '/v1/news/' || slug || '/banner?v=' || $3 WHERE id = $1`, jpeg, hex.EncodeToString(sum[:6]))
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, p)
	return nil
}

func (a *api) getNewsBanner(w http.ResponseWriter, r *http.Request) error {
	var jpeg []byte
	err := a.pool.QueryRow(r.Context(), "SELECT jpeg FROM news WHERE slug = $1 AND jpeg IS NOT NULL"+readable(r),
		r.PathValue("slug")).Scan(&jpeg)
	if errors.Is(err, pgx.ErrNoRows) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	// Not kept by anybody in between: a post can go back to being a draft.
	w.Header().Set("Cache-Control", "private, max-age=3600")
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, err = w.Write(jpeg)
	return err
}
