// Package auth authenticates and authorizes requests: rate limit, credential,
// CSRF, scope, two-factor state and role, in that order.
//
// A service wires it once:
//
//	client, err := auth.Dial(identityAddr)
//	m := &auth.Middleware{Introspector: client, Limiter: limiter, Name: "catalog", TrustedHops: 1}
//	mux.Handle("POST /v1/projects", m.Protect(auth.Rule{Role: auth.RoleUser, Scope: auth.ScopeProjectWrite}, h))
//	// in h: p, _ := auth.From(r.Context())
package auth

import (
	"context"
	"crypto/subtle"
	"errors"
	"log/slog"
	"math"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/UnknowUser0/modkitsu/platform/event"
	"github.com/UnknowUser0/modkitsu/platform/httpx"
	"github.com/UnknowUser0/modkitsu/platform/ratelimit"
)

// Role is a global role. Project roles are separate and belong to catalog.
type Role string

// Global roles, lowest first.
const (
	RoleUser      Role = "user"
	RoleCreator   Role = "creator"
	RoleModerator Role = "moderator"
	RoleAdmin     Role = "admin"
)

var ranks = map[Role]int{RoleUser: 1, RoleCreator: 2, RoleModerator: 3, RoleAdmin: 4}

// Valid reports whether r is one of the four roles.
func (r Role) Valid() bool { return ranks[r] > 0 }

// AtLeast reports whether r has all the rights of min. Unknown roles have none.
func (r Role) AtLeast(min Role) bool { return ranks[min] > 0 && ranks[r] >= ranks[min] }

// Scopes an API token can carry. A token can do nothing outside them.
const (
	ScopeProfileRead  = "profile:read"
	ScopeProjectRead  = "project:read"
	ScopeProjectWrite = "project:write"
	ScopeVersionWrite = "version:write"
	ScopeSkinWrite    = "skin:write"
	ScopePlayerWrite  = "player:write"
)

// Scopes is the allow-list for new tokens.
var Scopes = []string{ScopeProfileRead, ScopeProjectRead, ScopeProjectWrite, ScopeVersionWrite, ScopeSkinWrite, ScopePlayerWrite}

// SessionCookie holds the session. The __Host- prefix stops sibling domains from planting one.
const SessionCookie = "__Host-session"

// CSRFHeader must repeat the CSRF token on unsafe methods authenticated by cookie.
const CSRFHeader = "X-CSRF-Token"

// Credential is what a request presented; exactly one field is set.
type Credential struct{ Session, Token string }

// Principal is the authenticated caller.
type Principal struct {
	UserID   uuid.UUID
	Username string
	Role     Role // effective: moderator and admin only after MFA
	Scopes   []string
	MFA      bool
	Token    bool // authenticated by API token
	CSRF     string
	// MFAPending marks a session that still owes its second factor.
	MFAPending bool
}

// ErrUnauthenticated means the credential is unknown, expired or revoked.
var ErrUnauthenticated = errors.New("unauthenticated")

// Introspector resolves credentials: identity itself, or a Client for other services.
type Introspector interface {
	Introspect(ctx context.Context, c Credential) (Principal, error)
}

// Rule is what a route requires.
type Rule struct {
	Role Role // minimum effective role
	// Scope an API token needs. Empty means no token may call the route.
	Scope           string
	AllowMFAPending bool
	PerIP           int // extra, stricter per minute limit for this route
	// Quiet is for what changes nothing that a page shows; else open pages of the caller hear of it.
	Quiet bool
}

// Default limits per minute.
const (
	defaultPerIP     = 600
	defaultPerCaller = 300
)

// Middleware protects handlers. Limiter may be nil; zero limits mean the defaults.
type Middleware struct {
	Introspector Introspector
	Limiter      *ratelimit.Limiter
	Name         string // keeps the counters of different services apart
	PerIP        int
	PerCaller    int
	// TrustedHops is the number of reverse proxies in front of the service that
	// append to X-Forwarded-For. 0 ignores the header.
	TrustedHops int
}

type ctxKey struct{}

// From returns the caller of a request that passed Protect.
func From(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(ctxKey{}).(Principal)
	return p, ok
}

// Public rate limits an anonymous route. perIP > 0 adds a stricter limit.
func (m *Middleware) Public(perIP int, next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if m.limitIP(w, r, perIP) {
			next(w, r)
		}
	})
}

// Protect runs next only for an authenticated caller that satisfies rule.
func (m *Middleware) Protect(rule Rule, next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The answer is for this caller alone.
		w.Header().Set("Cache-Control", "no-store")
		// Before introspection, so guessing credentials is limited too.
		if !m.limitIP(w, r, rule.PerIP) {
			return
		}
		cred, ok := credential(r)
		if !ok {
			unauthenticated(w)
			return
		}
		p, err := m.Introspector.Introspect(r.Context(), cred)
		switch {
		case errors.Is(err, ErrUnauthenticated):
			unauthenticated(w)
			return
		case err != nil:
			slog.ErrorContext(r.Context(), "authentication failed", "error", err)
			httpx.WriteProblem(w, http.StatusServiceUnavailable, "auth_unavailable", "cannot verify credentials right now")
			return
		}
		// The credential decides how the request is treated, not the answer.
		p.Token = cred.Token != ""

		if p.MFAPending && !rule.AllowMFAPending {
			forbidden(w, "mfa_required", "complete two-factor authentication first")
			return
		}
		if m.Limiter != nil && p.UserID != uuid.Nil {
			key := "user:" + p.UserID.String()
			if p.Token {
				key = "token:" + hash(cred.Token)
			}
			if !m.allow(w, r, key, orDefault(m.PerCaller, defaultPerCaller)) {
				return
			}
		}
		if !p.Token && !safe(r.Method) &&
			(p.CSRF == "" || subtle.ConstantTimeCompare([]byte(r.Header.Get(CSRFHeader)), []byte(p.CSRF)) != 1) {
			forbidden(w, "csrf_invalid", "missing or wrong "+CSRFHeader+" header")
			return
		}
		if p.Token && (rule.Scope == "" || !slices.Contains(p.Scopes, rule.Scope)) {
			forbidden(w, "insufficient_scope", "this API token cannot call this endpoint")
			return
		}
		if !p.Role.AtLeast(rule.Role) {
			forbidden(w, "forbidden", "your role does not allow this")
			return
		}
		r = r.WithContext(context.WithValue(r.Context(), ctxKey{}, p))
		if rule.Quiet || safe(r.Method) {
			next(w, r)
			return
		}
		s := &watched{ResponseWriter: w}
		next(s, r)
		if s.status < http.StatusBadRequest {
			event.Changed(r.Context(), p.UserID)
		}
	})
}

// watched remembers how a request ended; 0 is as good as 200.
type watched struct {
	http.ResponseWriter
	status int
}

func (w *watched) WriteHeader(status int) {
	if w.status < http.StatusOK { // 1xx may come before
		w.status = status
	}
	w.ResponseWriter.WriteHeader(status)
}

// Unwrap is for http.ResponseController.
func (w *watched) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// credential never falls back to the cookie when an Authorization header is present.
func credential(r *http.Request) (Credential, bool) {
	if h := r.Header.Get("Authorization"); len(r.Header.Values("Authorization")) > 0 {
		scheme, token, _ := strings.Cut(h, " ")
		if !strings.EqualFold(scheme, "Bearer") || token == "" {
			return Credential{}, false
		}
		return Credential{Token: token}, true
	}
	c, err := r.Cookie(SessionCookie)
	if err != nil || c.Value == "" {
		return Credential{}, false
	}
	return Credential{Session: c.Value}, true
}

func safe(method string) bool {
	return method == http.MethodGet || method == http.MethodHead || method == http.MethodOptions
}

func (m *Middleware) limitIP(w http.ResponseWriter, r *http.Request, strict int) bool {
	if m.Limiter == nil {
		return true
	}
	ip := m.ClientIP(r)
	if strict > 0 && !m.allow(w, r, "strict:"+r.Pattern+":"+ip, strict) {
		return false
	}
	return m.allow(w, r, "ip:"+ip, orDefault(m.PerIP, defaultPerIP))
}

func (m *Middleware) allow(w http.ResponseWriter, r *http.Request, key string, limit int) bool {
	ok, retry := m.Limiter.Allow(r.Context(), m.Name+":"+key, limit, time.Minute)
	if !ok {
		w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(retry.Seconds()))))
		httpx.WriteProblem(w, http.StatusTooManyRequests, "rate_limited", "too many requests")
	}
	return ok
}

// ClientIP is the address rate limits count against; IPv6 is grouped by /64.
func (m *Middleware) ClientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	// Only the entries our own proxies appended can be trusted.
	parts := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	if m.TrustedHops > 0 && len(parts) >= m.TrustedHops {
		if a, err := netip.ParseAddr(strings.TrimSpace(parts[len(parts)-m.TrustedHops])); err == nil {
			host = a.String()
		}
	}
	a, err := netip.ParseAddr(host)
	if err != nil {
		return host
	}
	if a = a.Unmap(); a.Is6() {
		p, _ := a.Prefix(64)
		return p.Addr().String()
	}
	return a.String()
}

func orDefault(n, def int) int {
	if n > 0 {
		return n
	}
	return def
}

func unauthenticated(w http.ResponseWriter) {
	w.Header().Set("WWW-Authenticate", "Bearer")
	httpx.WriteProblem(w, http.StatusUnauthorized, "unauthenticated", "sign in or send a valid API token")
}

func forbidden(w http.ResponseWriter, code, detail string) {
	httpx.WriteProblem(w, http.StatusForbidden, code, detail)
}
