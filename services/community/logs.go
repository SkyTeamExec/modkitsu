package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/netip"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats.go/jetstream"

	"github.com/UnknowUser0/modkitsu/platform/auth"
	"github.com/UnknowUser0/modkitsu/platform/httpx"
)

// maxLogs is how many logs one account shares at a time.
const maxLogs = 50

type sharedLog struct {
	ID        uuid.UUID `json:"id"`
	Title     string    `json:"title"`
	CreatedAt time.Time `json:"created_at"`
	ExpiresAt time.Time `json:"expires_at"`
}

func (a *api) shareLog(w http.ResponseWriter, r *http.Request) error {
	in, ok := httpx.DecodeJSON[struct {
		Title string `json:"title"`
		Text  string `json:"text"`
	}](w, r)
	if !ok {
		return nil
	}
	title := strings.TrimSpace(in.Title)
	if n := utf8.RuneCountInString(title); n < 1 || n > 100 || strings.ContainsFunc(title, unicode.IsControl) {
		return httpx.Invalid("invalid_title", "title must be 1 to 100 characters on one line")
	}
	text := strings.ReplaceAll(in.Text, "\x00", "")
	if strings.TrimSpace(text) == "" {
		return httpx.Invalid("invalid_text", "the log is empty")
	}
	me := caller(r).UserID
	// Random in full, unlike the ids of other things: it is all that keeps a log from strangers.
	id, err := uuid.NewRandom()
	if err != nil {
		return err
	}
	var out sharedLog
	err = a.keep(r.Context(), me, func(tx pgx.Tx) error {
		ctx := r.Context()
		var have int
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM logs WHERE owner_id = $1 AND expires_at > now()", me).Scan(&have); err != nil {
			return err
		}
		if have >= maxLogs {
			return httpx.Conflict("too_many_logs", "you share 50 logs already; delete one of them first")
		}
		rows, _ := tx.Query(ctx, "INSERT INTO logs (id, owner_id, title, body) VALUES ($1, $2, $3, $4) RETURNING id, title, created_at, expires_at",
			id, me, title, hide(text))
		var err error
		out, err = pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[sharedLog])
		return err
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, out)
	return nil
}

func (a *api) readLog(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var owner uuid.UUID
	var out struct {
		sharedLog
		Text string `json:"text"`
		Mine bool   `json:"mine"`
	}
	err = a.pool.QueryRow(r.Context(), "SELECT id, title, created_at, expires_at, body, owner_id FROM logs WHERE id = $1 AND expires_at > now()", id).
		Scan(&out.ID, &out.Title, &out.CreatedAt, &out.ExpiresAt, &out.Text, &owner)
	if errors.Is(err, pgx.ErrNoRows) {
		return httpx.ErrNotFound
	} else if err != nil {
		return err
	}
	// Not who shared it: that is nobody's business but theirs.
	out.Mine = owner == caller(r).UserID
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, out)
	return nil
}

func (a *api) myLogs(w http.ResponseWriter, r *http.Request) error {
	rows, _ := a.pool.Query(r.Context(), "SELECT id, title, created_at, expires_at FROM logs WHERE owner_id = $1 AND expires_at > now() ORDER BY created_at DESC, id",
		caller(r).UserID)
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[sharedLog])
	if err != nil {
		return err
	}
	page(w, items, maxLogs, nil)
	return nil
}

// deleteLog is for whoever shared it and for moderators.
func (a *api) deleteLog(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	me := caller(r)
	err = pgx.BeginFunc(r.Context(), a.pool, func(tx pgx.Tx) error {
		var owner uuid.UUID
		err := tx.QueryRow(r.Context(), "SELECT owner_id FROM logs WHERE id = $1 AND expires_at > now() FOR UPDATE", id).Scan(&owner)
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.ErrNotFound
		} else if err != nil {
			return err
		}
		if owner != me.UserID {
			if !me.Role.AtLeast(auth.RoleModerator) {
				return httpx.ErrForbidden
			}
			if _, err := tx.Exec(r.Context(), "INSERT INTO audit_log (actor_id, action, target_id) VALUES ($1, 'log.remove', $2)", me.UserID, id); err != nil {
				return err
			}
		}
		_, err = tx.Exec(r.Context(), "DELETE FROM logs WHERE id = $1", id)
		return err
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// sweep deletes the logs whose time is over. Nobody could read them any more before that.
func sweep(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Exec(ctx, "DELETE FROM logs WHERE expires_at <= now()")
	return err
}

func sweepLogs(ctx context.Context, pool *pgxpool.Pool, _ jetstream.JetStream) {
	tick := time.NewTicker(time.Hour)
	defer tick.Stop()
	for {
		if err := sweep(ctx, pool); err != nil && ctx.Err() == nil {
			slog.ErrorContext(ctx, "delete old logs", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

const hidden = "[hidden]"

// What a log says about somebody that a helper does not need. The part in the first group stays.
var private = []*regexp.Regexp{
	regexp.MustCompile(`(?i)(--accessToken[ ,=]+)[^\s,\]]+`),
	regexp.MustCompile(`(?i)(\btoken:)[^:)\s]+`),
	regexp.MustCompile(`(?i)(\bBearer )[\w.~+/=-]+`),
	regexp.MustCompile(`()\beyJ[\w-]{8,}\.[\w-]+\.[\w-]*`),
	regexp.MustCompile(`(?i)(\b(?:password|passwd|secret|api[_-]?key|(?:access|refresh|auth)[_-]?token)"?\s*[:=]\s*"?)[^\s",;]+`),
	regexp.MustCompile(`()\b[\w.%+-]+@[\w-]+(?:\.[\w-]+)*\.[A-Za-z]{2,}\b`),
	// The folder of a person has their name, which on Windows may have spaces in it.
	regexp.MustCompile(`(?i)(\b[A-Z]:[\\/]+Users[\\/]+)[^\\/:*?"<>|\r\n]+`),
	regexp.MustCompile(`((?:^|[^\w.])/(?:home|Users)/)[^/\s:"']+`),
}

var (
	ipv4 = regexp.MustCompile(`[\w.+-]*\d{1,3}(?:\.\d{1,3}){3}[\w.+-]*`)
	ipv6 = regexp.MustCompile(`(?i)[\w:.]*:[0-9a-f]{0,4}:[\w:.]*`)
)

// hide leaves out of a log what a helper does not need: what signs somebody in, mail addresses, the name
// in the folders of a computer, and addresses on the internet.
func hide(log string) string {
	for _, p := range private {
		log = p.ReplaceAllString(log, "${1}"+hidden)
	}
	log = ipv4.ReplaceAllStringFunc(log, func(found string) string {
		// A version of something, such as 21.0.13.1+2, is none; nor is it one with letters beside it.
		bare := strings.TrimRight(found, ".")
		return outside(found, bare)
	})
	return ipv6.ReplaceAllStringFunc(log, func(found string) string {
		// Code has a::b in it as well.
		if strings.Count(found, ":") < 3 {
			return found
		}
		return outside(found, strings.TrimRight(found, ".:"))
	})
}

// outside hides an address that others can reach. One at home says nothing and may be what helps.
func outside(found, address string) string {
	ip, err := netip.ParseAddr(address)
	if err != nil || ip.IsPrivate() || ip.IsLoopback() || ip.IsUnspecified() || ip.IsLinkLocalUnicast() || ip.IsMulticast() {
		return found
	}
	return hidden + strings.TrimPrefix(found, address)
}
