package main

import (
	"context"
	"crypto/subtle"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	catalogv1 "github.com/UnknowUser0/modkitsu/api/proto/catalog/v1"
	"github.com/UnknowUser0/modkitsu/platform/auth"
	"github.com/UnknowUser0/modkitsu/platform/httpx"
	"github.com/UnknowUser0/modkitsu/platform/visitor"
)

type api struct {
	pool     *pgxpool.Pool
	catalog  catalogv1.CatalogServiceClient
	visitors *visitor.Hasher
	clientIP func(*http.Request) string
	token    string
}

type route struct {
	pattern string
	rule    *auth.Rule // nil: no account, see the handler
	handle  func(http.ResponseWriter, *http.Request) error
}

// routes is the single list of endpoints; the OpenAPI test walks it.
func (a *api) routes() []route {
	return []route{
		// Only for the web server: the gateway does not route it.
		{"POST /v1/views", nil, a.recordView},
		{"GET /v1/projects/{id}/stats", &auth.Rule{Role: auth.RoleUser, Scope: auth.ScopeProjectRead}, a.stats},
	}
}

func (a *api) register(mux *http.ServeMux, m *auth.Middleware) {
	for _, r := range a.routes() {
		h := httpx.Handle(r.handle)
		if r.rule == nil {
			// Limited by the address of the visitor, which the web server passes on.
			mux.Handle(r.pattern, m.Public(0, h))
			continue
		}
		mux.Handle(r.pattern, m.Protect(*r.rule, h))
	}
}

// recordView counts one page view for the visitor the web server speaks of.
// The address is hashed here and then forgotten.
func (a *api) recordView(w http.ResponseWriter, r *http.Request) error {
	if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+a.token)) != 1 {
		httpx.WriteProblem(w, http.StatusUnauthorized, "unauthenticated", "views are recorded by the web server")
		return nil
	}
	in, ok := httpx.DecodeJSON[struct {
		ProjectID string `json:"project_id"`
	}](w, r)
	if !ok {
		return nil
	}
	project, err := uuid.Parse(in.ProjectID)
	if err != nil {
		return httpx.Invalid("invalid_project", "project_id must be an id")
	}
	if !visitor.Bot(r.UserAgent()) {
		hash, err := a.visitors.Hash(r.Context(), a.clientIP(r))
		if err != nil {
			return err
		}
		country := r.Header.Get("CF-IPCountry")
		if len(country) != 2 {
			country = ""
		}
		if _, err := a.pool.Exec(r.Context(), `INSERT INTO pending_events (id, kind, occurred_at, project_id, country, source, visitor_hash)
			VALUES (uuidv7(), 'view', now(), $1, $2, 'web', $3)`, project, country, hash); err != nil {
			return err
		}
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

const (
	defaultDays = 30
	maxDays     = 365
)

// stats are the closed days of a project, newest first, for its team. A day
// that is not closed yet has no numbers.
func (a *api) stats(w http.ResponseWriter, r *http.Request) error {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		return httpx.ErrNotFound
	}
	days := defaultDays
	if v := r.URL.Query().Get("days"); v != "" {
		if days, err = strconv.Atoi(v); err != nil || days < 1 || days > maxDays {
			return httpx.Invalid("invalid_days", "days is 1 to 365")
		}
	}
	p, _ := auth.From(r.Context())
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	access, err := a.catalog.GetProjectAccess(ctx, &catalogv1.GetProjectAccessRequest{ProjectId: id.String(), UserId: p.UserID.String()})
	if status.Code(err) == codes.NotFound || (err == nil && access.Role == "") {
		return httpx.ErrNotFound
	} else if err != nil {
		slog.ErrorContext(r.Context(), "project access", "error", err)
		httpx.WriteProblem(w, http.StatusServiceUnavailable, "unavailable", "cannot check the team right now")
		return nil
	}
	type day struct {
		Day       string `json:"day"`
		Downloads int64  `json:"downloads"`
		Views     int64  `json:"views"`
	}
	rows, _ := a.pool.Query(r.Context(), `SELECT c.day::text, coalesce(s.downloads, 0), coalesce(s.views, 0)
		FROM closed_days c LEFT JOIN daily_stats s ON s.day = c.day AND s.project_id = $1
		WHERE c.day > (now() AT TIME ZONE 'utc')::date - $2::int - 1 ORDER BY c.day DESC LIMIT $2`, id, days)
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[day])
	if err != nil {
		return err
	}
	var totals struct {
		Downloads int64 `json:"downloads"`
		Views     int64 `json:"views"`
	}
	for _, d := range items {
		totals.Downloads += d.Downloads
		totals.Views += d.Views
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "totals": totals, "next_cursor": nil})
	return nil
}
