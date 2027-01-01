package main

import (
	"context"
	"log/slog"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/UnknowUser0/modkitsu/platform/auth"
	"github.com/UnknowUser0/modkitsu/platform/httpx"
)

type command = func(context.Context, *pgxpool.Pool, []string) error

type api struct {
	pool *pgxpool.Pool
	settings
}

// route is one endpoint. A nil rule means anonymous.
type route struct {
	pattern string
	rule    *auth.Rule
	handle  http.HandlerFunc
}

// routes is the single list of endpoints; the access matrix and OpenAPI tests walk it.
func (a *api) routes() []route {
	// Only sessions unless a scope is named: a token must not manage its account.
	user := &auth.Rule{Role: auth.RoleUser}
	sensitive := &auth.Rule{Role: auth.RoleUser, PerIP: a.AuthPerIP}
	skins := &auth.Rule{Role: auth.RoleUser, Scope: auth.ScopeSkinWrite}
	player := &auth.Rule{Role: auth.RoleUser, Scope: auth.ScopePlayerWrite}
	return []route{
		{"GET /v1/auth/providers", nil, a.listProviders},
		{"GET /v1/auth/{provider}/start", nil, a.start},
		{"GET /v1/auth/{provider}/callback", nil, a.callback},
		{"GET /v1/auth/pending", nil, a.getPending},
		{"POST /v1/auth/pending", nil, a.separate},
		{"POST /v1/auth/logout", &auth.Rule{Role: auth.RoleUser, AllowMFAPending: true}, a.logout},
		{"POST /v1/auth/mfa", &auth.Rule{Role: auth.RoleUser, AllowMFAPending: true, PerIP: a.AuthPerIP}, a.verifyMFA},
		{"GET /v1/me", &auth.Rule{Role: auth.RoleUser, AllowMFAPending: true, Scope: auth.ScopeProfileRead}, a.me},
		{"PATCH /v1/me", user, a.patchMe},
		{"PUT /v1/me/avatar", user, a.putAvatar},
		{"DELETE /v1/me/avatar", user, a.deleteAvatar},
		{"DELETE /v1/me", user, a.deleteMe},
		{"GET /v1/me/export", user, a.export},
		{"POST /v1/me/mfa/totp", sensitive, a.enrollTOTP},
		{"POST /v1/me/mfa/totp/confirm", sensitive, a.confirmTOTP},
		{"DELETE /v1/me/mfa/totp", user, a.disableTOTP},
		{"GET /v1/me/accounts", user, a.listAccounts},
		{"POST /v1/me/accounts/pending", sensitive, a.linkPending},
		{"POST /v1/me/accounts/{provider}", sensitive, a.startLink},
		{"DELETE /v1/me/accounts/{provider}", user, a.unlink},
		{"GET /v1/me/sessions", user, a.listSessions},
		{"DELETE /v1/me/sessions", user, a.endOtherSessions},
		{"DELETE /v1/me/sessions/{id}", user, a.endSession},
		{"GET /v1/me/tokens", user, a.listTokens},
		{"POST /v1/me/tokens", user, a.createToken},
		{"DELETE /v1/me/tokens/{id}", user, a.deleteToken},
		{"POST /v1/auth/launcher", sensitive, a.allowLauncher},
		{"POST /v1/auth/launcher/token", nil, a.launcherToken},
		{"DELETE /v1/auth/launcher/token", &auth.Rule{Role: auth.RoleUser, Scope: auth.ScopeProfileRead}, a.endLauncherToken},
		{"GET /v1/me/skins", skins, a.listSkins(false)},
		{"POST /v1/me/skins", skins, a.addSkin},
		{"PUT /v1/me/skins/active", skins, a.wearSkin(false)},
		{"DELETE /v1/me/skins/{id}", skins, a.deleteSkin(false)},
		{"GET /v1/me/capes", skins, a.listSkins(true)},
		{"POST /v1/me/capes", skins, a.addCape},
		{"PUT /v1/me/capes/active", skins, a.wearSkin(true)},
		{"DELETE /v1/me/capes/active", skins, a.takeOffCape},
		{"DELETE /v1/me/capes/{id}", skins, a.deleteSkin(true)},
		{"POST /v1/me/offline-lease", &auth.Rule{Role: player.Role, Scope: player.Scope, Quiet: true}, a.leaseOffline},
		{"GET /v1/users/{user}/skin", nil, a.getWornSkin},
		{"GET /v1/users/{user}/skins/{id}", nil, a.getSkin},
		{"GET /v1/users", &auth.Rule{Role: auth.RoleAdmin}, a.listUsers},
		{"GET /v1/me/user-suggestions", &auth.Rule{Role: auth.RoleUser, PerIP: 120, Quiet: true}, a.suggestUsers},
		{"GET /v1/users/{user}", nil, a.getUser},
		{"GET /v1/users/{user}/avatar", nil, a.getAvatar},
		{"PUT /v1/users/{id}/role", &auth.Rule{Role: auth.RoleAdmin}, a.setRole},
	}
}

func (a *api) register(mux *http.ServeMux, m *auth.Middleware) {
	for _, r := range a.routes() {
		var h http.Handler
		if r.rule == nil {
			// Signing in is limited more strictly than looking at people or at the ways to sign in.
			limit := a.AuthPerIP
			if strings.HasPrefix(r.pattern, "GET /v1/users/") || r.pattern == "GET /v1/auth/providers" {
				limit = 0
			}
			h = m.Public(limit, r.handle)
		} else {
			h = m.Protect(*r.rule, r.handle)
		}
		mux.Handle(r.pattern, http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			// Nearly everything here is private to one caller; pictures say otherwise.
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("Referrer-Policy", "no-referrer")
			h.ServeHTTP(w, req)
		}))
	}
}

// caller is only used behind Protect, which always sets the principal.
func caller(r *http.Request) auth.Principal {
	p, _ := auth.From(r.Context())
	return p
}

func notFound(w http.ResponseWriter) {
	httpx.WriteProblem(w, http.StatusNotFound, "not_found", "no such resource")
}

// internalError logs the cause and keeps it out of the response.
func internalError(w http.ResponseWriter, r *http.Request, err error) {
	slog.ErrorContext(r.Context(), "request failed", "error", err)
	httpx.WriteProblem(w, http.StatusInternalServerError, "internal_error", "something went wrong")
}
