package main

import (
	"context"
	"crypto/ed25519"
	"crypto/md5" //nolint:gosec // the game's own way to make an offline UUID, not a protection
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/UnknowUser0/modkitsu/platform/httpx"
)

// A person can play without a token of Microsoft: on their own, on a LAN or on servers that ask
// nobody. Then the game knows them only by a name and the UUID made from it. ModKitsu chooses that
// name, one per account, from the user name, so that no two of its people share one and nobody plays under
// the name of somebody else of ModKitsu. It signs for the name for a while; the launcher starts
// nothing offline without that (launcher/core/src/offline.rs). Whether they may play at all is the
// launcher's to check: it only offers this next to a Microsoft account that owns the game.

const leaseFor = 7 * 24 * time.Hour

var (
	// The names the game takes.
	offlineHandlePattern = regexp.MustCompile(`^[A-Za-z0-9_]{3,16}$`)
	noncePattern         = regexp.MustCompile(`^[A-Za-z0-9_-]{16,64}$`)
)

// lease says that an account plays offline as Handle until ExpiresAt. Times are in seconds since 1970.
type lease struct {
	AccountID string `json:"account_id"`
	Handle    string `json:"handle"`
	Epoch     int64  `json:"epoch"`
	IssuedAt  int64  `json:"issued_at"`
	ExpiresAt int64  `json:"expires_at"`
	Nonce     string `json:"nonce"`
	Signature string `json:"signature"`
}

// sign covers every field, each on a line of its own. None of them can hold a line break.
func (l *lease) sign(key ed25519.PrivateKey) {
	words := fmt.Sprintf("modkitsu-offline-lease-v1\n%s\n%s\n%d\n%d\n%d\n%s",
		l.AccountID, l.Handle, l.Epoch, l.IssuedAt, l.ExpiresAt, l.Nonce)
	l.Signature = base64.StdEncoding.EncodeToString(ed25519.Sign(key, []byte(words)))
}

// offlineUUID is what the game and offline servers make of a name (Java's
// UUID.nameUUIDFromBytes): version 3, so it is never that of a Microsoft account, which are version 4.
func offlineUUID(name string) uuid.UUID {
	sum := md5.Sum([]byte("OfflinePlayer:" + name)) //nolint:gosec // see the import
	sum[6] = sum[6]&0x0f | 0x30
	sum[8] = sum[8]&0x3f | 0x80
	return uuid.UUID(sum)
}

// offlineHandle makes a name for the game from a user name: that itself at first, then with a number.
func offlineHandle(username string, try int) string {
	name := strings.ReplaceAll(username, "-", "_")
	if try == 0 {
		return name[:min(len(name), 16)]
	}
	n, _ := rand.Int(rand.Reader, big.NewInt(10000)) // never fails
	return fmt.Sprintf("%s_%04d", name[:min(len(name), 11)], n)
}

// leaseOffline signs for the name that the caller plays offline with. The question holds no name:
// a launcher or a script that sends one is refused by DecodeJSON.
func (a *api) leaseOffline(w http.ResponseWriter, r *http.Request) {
	in, ok := httpx.DecodeJSON[struct {
		Nonce string `json:"nonce"`
	}](w, r)
	if !ok {
		return
	}
	if !noncePattern.MatchString(in.Nonce) {
		invalid(w, "invalid_nonce", "a nonce has 16 to 64 letters, digits, dashes or underscores")
		return
	}
	if a.LeaseKey == nil {
		httpx.WriteProblem(w, http.StatusServiceUnavailable, "offline_unavailable", "this server gives out no offline names")
		return
	}
	user, now := caller(r).UserID, time.Now()
	l := lease{AccountID: user.String(), IssuedAt: now.Unix(), ExpiresAt: now.Add(leaseFor).Unix(), Nonce: in.Nonce}
	var err error
	if l.Handle, l.Epoch, err = a.bindHandle(r.Context(), user); err != nil {
		internalError(w, r, err)
		return
	}
	l.sign(a.LeaseKey)
	httpx.WriteJSON(w, http.StatusOK, l)
}

// follows says whether name is one that offlineHandle makes of username.
func follows(name, username string) bool {
	whole := offlineHandle(username, 0)
	rest, ok := strings.CutPrefix(name, whole[:min(len(whole), 11)]+"_")
	return name == whole || ok && len(rest) == 4 && strings.Trim(rest, "0123456789") == ""
}

// bindHandle finds the name of an account. It gives it one the first time, and after a change of the user name.
func (a *api) bindHandle(ctx context.Context, user uuid.UUID) (name string, epoch int64, err error) {
	err = pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		// Locked, so that two launchers that ask at once get the same name.
		var username string
		if err := tx.QueryRow(ctx, "SELECT username FROM users WHERE id = $1 AND deleted_at IS NULL FOR UPDATE", user).Scan(&username); err != nil {
			return err
		}
		err := tx.QueryRow(ctx, "SELECT name, epoch FROM offline_players WHERE user_id = $1", user).Scan(&name, &epoch)
		if err != nil && !isNoRows(err) || err == nil && follows(name, username) {
			return err
		}
		if err == nil {
			if _, err := tx.Exec(ctx, "INSERT INTO former_offline_names (name, user_id) VALUES (lower($1), $2) ON CONFLICT DO NOTHING", name, user); err != nil {
				return err
			}
		}
		for try := range 20 {
			name = offlineHandle(username, try)
			// Not the name of somebody else of ModKitsu, nor one they gave up a short time ago, nor one they played with.
			err := tx.QueryRow(ctx, `INSERT INTO offline_players (user_id, name, uuid) SELECT $1, $2, $3
				WHERE NOT EXISTS (SELECT 1 FROM users WHERE lower(username) = lower($2) AND id <> $1 AND deleted_at IS NULL)
				AND NOT EXISTS (SELECT 1 FROM former_names WHERE name = lower($2) AND user_id <> $1 AND held_until > now())
				AND NOT EXISTS (SELECT 1 FROM former_offline_names WHERE name = lower($2) AND user_id <> $1)
				AND NOT EXISTS (SELECT 1 FROM offline_players WHERE lower(name) = lower($2) AND user_id <> $1)
				ON CONFLICT (user_id) DO UPDATE SET name = excluded.name, uuid = excluded.uuid, epoch = offline_players.epoch + 1, renamed_at = now()
				RETURNING epoch`, user, name, offlineUUID(name)).Scan(&epoch)
			if !isNoRows(err) {
				return err
			}
		}
		return errors.New("no free offline name for " + username)
	})
	return name, epoch, err
}
