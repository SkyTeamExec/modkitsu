// Package visitor tells visitors apart for one day without keeping their
// addresses: a visitor id is a keyed hash of the address with a salt that is
// shared by all replicas and services in Redis and expires with its day.
package visitor

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/redis/go-redis/v9"
)

const timeout = 300 * time.Millisecond // counting must not slow a download

// Hasher is safe for concurrent use.
type Hasher struct {
	rdb *redis.Client
	now func() time.Time
}

// New does not connect.
func New(url string) (*Hasher, error) {
	o, err := redis.ParseURL(url)
	if err != nil {
		return nil, errors.New("parse redis url: invalid") // the URL can hold a password
	}
	o.DialTimeout, o.ReadTimeout, o.WriteTimeout = timeout, timeout, timeout
	o.ContextTimeoutEnabled = true
	return &Hasher{rdb: redis.NewClient(o), now: time.Now}, nil
}

// Hash is the id of the visitor at address ip today (UTC). The salt is never
// kept in the process, so it is gone when Redis lets it expire. Redis must not
// persist it to disk for longer than that.
func (h *Hasher) Hash(ctx context.Context, ip string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	day := h.now().UTC().Truncate(24 * time.Hour)
	key := "visitor:salt:" + day.Format(time.DateOnly)
	salt := make([]byte, 32)
	_, _ = rand.Read(salt) // never fails
	// GET returns the salt that is there, which is another's if they were first.
	var got *redis.StringCmd
	if _, err := h.rdb.TxPipelined(ctx, func(p redis.Pipeliner) error {
		p.SetNX(ctx, key, salt, 0)
		p.ExpireAt(ctx, key, day.Add(24*time.Hour))
		got = p.Get(ctx, key)
		return nil
	}); err != nil {
		return "", fmt.Errorf("salt of the day: %w", err)
	}
	mac := hmac.New(sha256.New, []byte(got.Val()))
	mac.Write([]byte(ip))
	return hex.EncodeToString(mac.Sum(nil)[:16]), nil
}

var bots = regexp.MustCompile(`(?i)bot\b|bot/|crawl|spider|slurp|headless|preview|facebookexternalhit`)

// Bot reports whether a User-Agent names a program that does not stand for a
// person. Launchers and command line tools download for people.
func Bot(userAgent string) bool { return userAgent == "" || bots.MatchString(userAgent) }
