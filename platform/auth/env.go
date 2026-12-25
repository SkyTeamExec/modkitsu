package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strconv"

	"github.com/google/uuid"

	"github.com/UnknowUser0/modkitsu/platform/ratelimit"
)

// Env is what a resource service needs to authenticate its callers.
type Env struct {
	IdentityAddr, RedisURL string
	TrustedHops            int
	PerIP, PerCaller       int // per minute, 0 for the default
}

// LoadEnv reads IDENTITY_ADDR, REDIS_URL and TRUSTED_PROXY_HOPS.
func LoadEnv() (Env, error) {
	e := Env{IdentityAddr: os.Getenv("IDENTITY_ADDR"), RedisURL: os.Getenv("REDIS_URL")}
	var errs []error
	if e.IdentityAddr == "" {
		errs = append(errs, errors.New("IDENTITY_ADDR is required"))
	}
	if e.RedisURL == "" {
		errs = append(errs, errors.New("REDIS_URL is required"))
	}
	if v := os.Getenv("TRUSTED_PROXY_HOPS"); v != "" {
		var err error
		if e.TrustedHops, err = strconv.Atoi(v); err != nil || e.TrustedHops < 0 {
			errs = append(errs, errors.New("TRUSTED_PROXY_HOPS must be a number"))
		}
	}
	return e, errors.Join(errs...)
}

// Middleware builds the middleware of the service called name. The zero Env
// gives one that can only be used by the migrate command.
func (e Env) Middleware(name string) (*Middleware, error) {
	m := &Middleware{Name: name, TrustedHops: e.TrustedHops, PerIP: e.PerIP, PerCaller: e.PerCaller}
	if e.IdentityAddr != "" {
		c, err := Dial(e.IdentityAddr)
		if err != nil {
			return nil, err
		}
		m.Introspector = c
	}
	if e.RedisURL != "" {
		l, err := ratelimit.New(e.RedisURL)
		if err != nil {
			return nil, fmt.Errorf("rate limiter: %w", err)
		}
		m.Limiter = l
	}
	return m, nil
}

// Optional serves a public read and identifies the caller when it can, so that
// members see more. A bad, expired or out-of-scope credential, or an identity
// outage, leaves the caller anonymous rather than breaking the public page.
func (m *Middleware) Optional(scope string, next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !m.limitIP(w, r, 0) {
			return
		}
		cred, ok := credential(r)
		if ok {
			// The answer may depend on who asks: keep it out of shared caches.
			w.Header().Set("Cache-Control", "private, no-store")
			p, err := m.Introspector.Introspect(r.Context(), cred)
			p.Token = cred.Token != ""
			if err == nil && !p.MFAPending && p.UserID != uuid.Nil && (!p.Token || slices.Contains(p.Scopes, scope)) {
				r = r.WithContext(context.WithValue(r.Context(), ctxKey{}, p))
			}
		}
		w.Header().Add("Vary", "Cookie, Authorization")
		next(w, r)
	})
}
