// Package ratelimit counts requests in fixed windows in Redis.
package ratelimit

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/redis/go-redis/v9"
)

const timeout = 300 * time.Millisecond // a slow limiter must not slow every request

// Limiter is safe for concurrent use.
type Limiter struct{ rdb *redis.Client }

// New does not connect; an unreachable server only makes Allow fail open.
func New(url string) (*Limiter, error) {
	o, err := redis.ParseURL(url)
	if err != nil {
		return nil, fmt.Errorf("parse redis url: invalid") // the URL can hold a password
	}
	o.DialTimeout, o.ReadTimeout, o.WriteTimeout = timeout, timeout, timeout
	o.MaxRetries, o.DialerRetries = -1, 1
	o.ContextTimeoutEnabled = true
	return &Limiter{redis.NewClient(o)}, nil
}

// Allow counts one request against key. When it is refused, retry is the time
// left in the window. If Redis fails, the request is allowed: the edge limit
// still applies, and an outage of a cache must not be an outage of the platform.
func (l *Limiter) Allow(ctx context.Context, key string, limit int, window time.Duration) (ok bool, retry time.Duration) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var n *redis.IntCmd
	var ttl *redis.DurationCmd
	_, err := l.rdb.TxPipelined(ctx, func(p redis.Pipeliner) error {
		n = p.Incr(ctx, "rl:"+key)
		p.ExpireNX(ctx, "rl:"+key, window)
		ttl = p.PTTL(ctx, "rl:"+key)
		return nil
	})
	if err != nil {
		slog.WarnContext(ctx, "rate limit unavailable, allowing request", "error", err)
		return true, 0
	}
	if n.Val() <= int64(limit) {
		return true, 0
	}
	return false, max(ttl.Val(), time.Millisecond)
}
