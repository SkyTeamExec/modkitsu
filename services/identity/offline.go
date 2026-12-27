package main

import (
	"context"
	"crypto/md5" //nolint:gosec // the game's own way to make an offline UUID, not a protection
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/UnknowUser0/modkitsu/platform/httpx"
)

// A person can play without Microsoft: on their own, on a LAN or on servers that ask nobody.
// Then the game knows them only by a name and the UUID made from it. ModKitsu hands out that
// name, one per account, so that no two of its people share one and nobody plays under the
// name of somebody else of ModKitsu. Whether they may play at all is the launcher's to check:
// it only offers this next to a Microsoft account that owns the game.

// The names the game takes.
var offlineNamePattern = regexp.MustCompile(`^[A-Za-z0-9_]{3,16}$`)

var errOfflineNameTaken = errors.New("somebody else has this name")

type offlinePlayer struct {
	Name        string     `json:"name"`
	UUID        uuid.UUID  `json:"uuid"`
	RenameAfter *time.Time `json:"rename_after,omitempty"`
}

// offlineUUID is what the game and offline servers make of a name (Java's
// UUID.nameUUIDFromBytes): version 3, so it is never that of a Microsoft account, which are version 4.
func offlineUUID(name string) uuid.UUID {
	sum := md5.Sum([]byte("OfflinePlayer:" + name)) //nolint:gosec // see the import
	sum[6] = sum[6]&0x0f | 0x30
	sum[8] = sum[8]&0x3f | 0x80
	return uuid.UUID(sum)
}

// renameAfter says when another name can be taken: soon after the first one, a mistake can still be undone.
func renameAfter(created, renamed time.Time) *time.Time {
	if time.Since(created) < nameFree {
		return nil
	}
	if until := renamed.Add(nameEvery); time.Now().Before(until) {
		return &until
	}
	return nil
}

func (a *api) getOfflinePlayer(w http.ResponseWriter, r *http.Request) {
	var p offlinePlayer
	var created, renamed time.Time
	err := a.pool.QueryRow(r.Context(), "SELECT name, uuid, created_at, renamed_at FROM offline_players WHERE user_id = $1",
		caller(r).UserID).Scan(&p.Name, &p.UUID, &created, &renamed)
	if isNoRows(err) {
		notFound(w)
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	p.RenameAfter = renameAfter(created, renamed)
	httpx.WriteJSON(w, http.StatusOK, p)
}

// putOfflinePlayer takes a name, or another one. Another name is another player to the game.
func (a *api) putOfflinePlayer(w http.ResponseWriter, r *http.Request) {
	in, ok := httpx.DecodeJSON[struct {
		Name string `json:"name"`
	}](w, r)
	if !ok {
		return
	}
	if !offlineNamePattern.MatchString(in.Name) {
		invalid(w, "invalid_name", "a name has 3 to 16 letters, digits or underscores")
		return
	}
	if slices.Contains(reservedNames, strings.ToLower(in.Name)) {
		invalid(w, "invalid_name", errNameReserved.Error())
		return
	}
	user := caller(r).UserID
	var out offlinePlayer
	err := pgx.BeginFunc(r.Context(), a.pool, func(tx pgx.Tx) error {
		ctx := r.Context()
		var created, renamed time.Time
		err := tx.QueryRow(ctx, "SELECT name, uuid, created_at, renamed_at FROM offline_players WHERE user_id = $1 FOR UPDATE", user).
			Scan(&out.Name, &out.UUID, &created, &renamed)
		switch {
		case isNoRows(err):
		case err != nil:
			return err
		case out.Name == in.Name:
			out.RenameAfter = renameAfter(created, renamed)
			return nil
		default:
			if until := renameAfter(created, renamed); until != nil {
				return renamedError{*until}
			}
		}
		if err := othersName(ctx, tx, user, in.Name); err != nil {
			return err
		}
		out = offlinePlayer{Name: in.Name, UUID: offlineUUID(in.Name)}
		rows, _ := tx.Query(ctx, `INSERT INTO offline_players (user_id, name, uuid) VALUES ($1, $2, $3)
			ON CONFLICT (user_id) DO UPDATE SET name = $2, uuid = $3, renamed_at = now()
			RETURNING created_at, renamed_at`, user, out.Name, out.UUID)
		row, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[struct{ Created, Renamed time.Time }])
		if err != nil {
			return err
		}
		out.RenameAfter = renameAfter(row.Created, row.Renamed)
		return nil
	})
	if e, ok := errors.AsType[renamedError](err); ok {
		httpx.WriteProblem(w, http.StatusConflict, "renamed_recently", "you can take another name from "+e.until.UTC().Format("2 January 2006")+" on")
		return
	}
	if e, ok := errors.AsType[*pgconn.PgError](err); errors.Is(err, errOfflineNameTaken) || ok && e.Code == "23505" {
		httpx.WriteProblem(w, http.StatusConflict, "name_taken", errOfflineNameTaken.Error())
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// othersName keeps the name of somebody else of ModKitsu, and one they gave up a short time ago,
// for them, so that nobody plays as them. Their own name anybody may take.
func othersName(ctx context.Context, tx pgx.Tx, user uuid.UUID, name string) error {
	var taken bool
	err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM users WHERE lower(username) = lower($2) AND id <> $1 AND deleted_at IS NULL)
		OR EXISTS (SELECT 1 FROM former_names WHERE name = lower($2) AND user_id <> $1 AND held_until > now())`, user, name).Scan(&taken)
	if err == nil && taken {
		return errOfflineNameTaken
	}
	return err
}
