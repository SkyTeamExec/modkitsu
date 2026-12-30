package main

import (
	"crypto/rand"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/UnknowUser0/modkitsu/platform/auth"
	"github.com/UnknowUser0/modkitsu/platform/httpx"
)

var tagPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,29}$`)

type listing struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	Address     string    `json:"address"`
	Description string    `json:"description"`
	Tags        []string  `json:"tags"`
	Verified    bool      `json:"verified"`
	CreatedAt   time.Time `json:"created_at"`
	// VerifyCode is told to the owner only.
	VerifyCode string    `json:"verify_code,omitempty"`
	Owner      uuid.UUID `json:"-"`
}

const listingColumns = "id, name, address, description, tags, verified_at IS NOT NULL, created_at, verify_code, owner_id"

// view hides what only the owner may see.
func (l listing) view(r *http.Request) listing {
	if l.Owner != caller(r).UserID {
		l.VerifyCode = ""
	}
	return l
}

type listingInput struct {
	Name        *string   `json:"name"`
	Address     *string   `json:"address"`
	Description *string   `json:"description"`
	Tags        *[]string `json:"tags"`
}

func (in *listingInput) check() error {
	if in.Name != nil {
		*in.Name = strings.TrimSpace(*in.Name)
		if !text(*in.Name, 1, 80) {
			return httpx.Invalid("invalid_name", "name must be 1 to 80 characters")
		}
	}
	if in.Address != nil {
		a, ok := normalize(*in.Address)
		if !ok {
			return httpx.Invalid("invalid_address", "address must be a domain name or a public IP, with an optional port")
		}
		*in.Address = a
	}
	if in.Description != nil && !text(*in.Description, 0, 2000) {
		return httpx.Invalid("invalid_description", "description must be at most 2000 characters")
	}
	if in.Tags != nil {
		if len(*in.Tags) > 5 {
			return httpx.Invalid("invalid_tags", "at most 5 tags")
		}
		for _, t := range *in.Tags {
			if !tagPattern.MatchString(t) {
				return httpx.Invalid("invalid_tags", "a tag is 1 to 30 of a-z, 0-9 and -")
			}
		}
	}
	return nil
}

func exists(err error) error {
	if e, ok := errors.AsType[*pgconn.PgError](err); ok && e.Code == "23505" {
		return httpx.Conflict("listing_exists", "you already listed this address")
	}
	return err
}

func (a *api) createListing(w http.ResponseWriter, r *http.Request) error {
	if err := a.open(r); err != nil {
		return err
	}
	in, ok := httpx.DecodeJSON[listingInput](w, r)
	if !ok {
		return nil
	}
	if in.Name == nil {
		return httpx.Invalid("invalid_name", "name must be 1 to 80 characters")
	}
	if in.Address == nil {
		in.Address = new(string)
	}
	if err := in.check(); err != nil {
		return err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	l := listing{ID: id, Name: *in.Name, Address: *in.Address, Tags: []string{},
		VerifyCode: "mk-" + strings.ToLower(rand.Text()[:16]), Owner: caller(r).UserID}
	if in.Description != nil {
		l.Description = *in.Description
	}
	if in.Tags != nil && *in.Tags != nil {
		l.Tags = *in.Tags
	}
	ctx := r.Context()
	err = pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		if err := lockOwner(ctx, tx, l.Owner); err != nil {
			return err
		}
		p, err := planOf(ctx, tx, l.Owner)
		if err != nil {
			return err
		}
		var have int
		var again bool
		if err := tx.QueryRow(ctx, "SELECT count(*), count(*) FILTER (WHERE address = $2) > 0 FROM listings WHERE owner_id = $1",
			l.Owner, l.Address).Scan(&have, &again); err != nil {
			return err
		}
		if again {
			return httpx.Conflict("listing_exists", "you already listed this address")
		}
		if err := within(p.Limits.Listings, have, "listings"); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `INSERT INTO listings (id, owner_id, name, address, description, tags, verify_code)
			VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING created_at`,
			l.ID, l.Owner, l.Name, l.Address, l.Description, l.Tags, l.VerifyCode).Scan(&l.CreatedAt)
	})
	if err != nil {
		return exists(err)
	}
	httpx.WriteJSON(w, http.StatusCreated, l)
	return nil
}

func (a *api) listListings(w http.ResponseWriter, r *http.Request) error {
	if err := a.open(r); err != nil {
		return err
	}
	limit, before, err := paging(r)
	if err != nil {
		return err
	}
	q := r.URL.Query()
	mine := q.Get("mine") == "true"
	me := caller(r).UserID
	if mine && me == uuid.Nil {
		return &httpx.Error{Status: http.StatusUnauthorized, Code: "unauthenticated", Detail: "sign in to see your listings"}
	}
	search, tag := q.Get("q"), q.Get("tag")
	if !text(search, 0, 80) || !text(tag, 0, 30) {
		return httpx.Invalid("invalid_query", "q or tag is too long")
	}
	// strpos, not LIKE: the query is text, never a pattern.
	rows, _ := a.pool.Query(r.Context(), `SELECT `+listingColumns+` FROM listings
		WHERE id < $1
		AND (CASE WHEN $2 THEN owner_id = $3 ELSE verified_at IS NOT NULL END)
		AND ($4 = '' OR strpos(lower(name || ' ' || address), lower($4)) > 0)
		AND ($5 = '' OR tags @> ARRAY[$5]::text[])
		ORDER BY id DESC LIMIT $6`, before, mine, me, search, tag, limit+1)
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[listing])
	if err != nil {
		return err
	}
	var next *uuid.UUID
	if len(items) > limit {
		items = items[:limit]
		next = &items[limit-1].ID
	}
	for i := range items {
		items[i] = items[i].view(r)
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "next_cursor": next})
	return nil
}

// find reads the listing of the path. Unverified ones exist only for their owner.
func (a *api) find(r *http.Request) (l listing, err error) {
	id, err := pathID(r)
	if err != nil {
		return l, err
	}
	rows, _ := a.pool.Query(r.Context(), "SELECT "+listingColumns+" FROM listings WHERE id = $1", id)
	l, err = pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[listing])
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !l.Verified && l.Owner != caller(r).UserID) {
		return l, httpx.ErrNotFound
	}
	return l, err
}

// own is find for a change: anybody else's listing is not there to be changed.
func (a *api) own(r *http.Request) (listing, error) {
	l, err := a.find(r)
	if err == nil && l.Owner != caller(r).UserID {
		return l, httpx.ErrNotFound
	}
	return l, err
}

func (a *api) getListing(w http.ResponseWriter, r *http.Request) error {
	if err := a.open(r); err != nil {
		return err
	}
	l, err := a.find(r)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, l.view(r))
	return nil
}

func (a *api) patchListing(w http.ResponseWriter, r *http.Request) error {
	if err := a.open(r); err != nil {
		return err
	}
	l, err := a.own(r)
	if err != nil {
		return err
	}
	in, ok := httpx.DecodeJSON[listingInput](w, r)
	if !ok {
		return nil
	}
	if err := in.check(); err != nil {
		return err
	}
	// A new address has to be proven again.
	rows, _ := a.pool.Query(r.Context(), `UPDATE listings SET name = coalesce($3, name), address = coalesce($4, address),
		description = coalesce($5, description), tags = coalesce($6, tags),
		verified_at = CASE WHEN coalesce($4, address) = address THEN verified_at END
		WHERE id = $1 AND owner_id = $2 RETURNING `+listingColumns, l.ID, l.Owner, in.Name, in.Address, in.Description, in.Tags)
	l, err = pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[listing])
	if errors.Is(err, pgx.ErrNoRows) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return exists(err)
	}
	httpx.WriteJSON(w, http.StatusOK, l)
	return nil
}

func (a *api) deleteListing(w http.ResponseWriter, r *http.Request) error {
	// Not behind the switch: what somebody published they can always take down.
	l, err := a.find(r)
	if err != nil {
		return err
	}
	p := caller(r)
	moderator := p.Role.AtLeast(auth.RoleModerator)
	if l.Owner != p.UserID && !moderator {
		return httpx.ErrNotFound
	}
	ctx := r.Context()
	err = pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "DELETE FROM listings WHERE id = $1", l.ID); err != nil {
			return err
		}
		if l.Owner == p.UserID {
			return nil
		}
		return audit(ctx, tx, p.UserID, "listing.remove", l.ID, map[string]string{"address": l.Address})
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (a *api) verifyListing(w http.ResponseWriter, r *http.Request) error {
	if err := a.open(r); err != nil {
		return err
	}
	l, err := a.own(r)
	if err != nil {
		return err
	}
	in, ok := httpx.DecodeJSON[struct {
		Method string `json:"method"`
	}](w, r)
	if !ok {
		return nil
	}
	proven, err := a.proven(r.Context(), in.Method, l.Address, l.VerifyCode)
	if err != nil {
		return err
	}
	if !proven {
		return httpx.Conflict("not_verified", "the code was not found yet; a DNS record can take a few minutes")
	}
	ctx := r.Context()
	err = pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		// The newest proof wins: whoever controls the address now holds it.
		if _, err := tx.Exec(ctx, "UPDATE listings SET verified_at = NULL WHERE address = $1 AND id <> $2", l.Address, l.ID); err != nil {
			return err
		}
		// The address is checked again: it may have changed while it was proven.
		tag, err := tx.Exec(ctx, "UPDATE listings SET verified_at = now() WHERE id = $1 AND address = $2", l.ID, l.Address)
		if err == nil && tag.RowsAffected() == 0 {
			return httpx.ErrNotFound
		}
		return err
	})
	if err != nil {
		return err
	}
	l.Verified = true
	httpx.WriteJSON(w, http.StatusOK, l)
	return nil
}
