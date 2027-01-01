package main

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	identityv1 "github.com/UnknowUser0/modkitsu/api/proto/identity/v1"
	"github.com/UnknowUser0/modkitsu/platform/auth"
	"github.com/UnknowUser0/modkitsu/platform/db"
	"github.com/UnknowUser0/modkitsu/platform/httpx"
	"github.com/UnknowUser0/modkitsu/platform/visitor"
)

type api struct {
	pool     *pgxpool.Pool
	filesURL string
	visitors *visitor.Hasher
	clientIP func(*http.Request) string
	identity identityv1.IdentityServiceClient
	modrinth modrinthClient
}

// Project roles, which are separate from the global ones.
const (
	viewer = iota + 1
	uploader
	maintainer
	owner
)

var projectRoles = map[string]int{"viewer": viewer, "uploader": uploader, "maintainer": maintainer, "owner": owner}

// route is one endpoint: public and rate limited, optionally authenticated, or protected by rule.
type route struct {
	pattern  string
	rule     *auth.Rule
	optional string // scope a token needs to be recognised on a public read
	handle   func(http.ResponseWriter, *http.Request) error
}

// routes is the single list of endpoints; the OpenAPI test walks it.
func (a *api) routes() []route {
	project := &auth.Rule{Role: auth.RoleUser, Scope: auth.ScopeProjectWrite}
	version := &auth.Rule{Role: auth.RoleUser, Scope: auth.ScopeVersionWrite}
	read := &auth.Rule{Role: auth.RoleUser, Scope: auth.ScopeProjectRead}
	// No token may change who owns a project.
	session := &auth.Rule{Role: auth.RoleUser}
	admin := &auth.Rule{Role: auth.RoleAdmin}
	return []route{
		{pattern: "POST /v1/projects", rule: project, handle: a.createProject},
		{pattern: "GET /v1/projects", handle: a.listProjects},
		{pattern: "GET /v1/projects/{slug}", optional: auth.ScopeProjectRead, handle: a.getProject},
		{pattern: "PATCH /v1/projects/{id}", rule: project, handle: a.patchProject},
		{pattern: "DELETE /v1/projects/{id}", rule: session, handle: a.deleteProject},
		{pattern: "DELETE /v1/projects/{id}/images/{sha512}", rule: project, handle: a.deleteImage},
		{pattern: "GET /v1/projects/{id}/members", rule: read, handle: a.listMembers},
		{pattern: "PUT /v1/projects/{id}/members", rule: session, handle: a.putMembers},
		{pattern: "POST /v1/projects/{id}/members/accept", rule: session, handle: a.acceptInvitation},
		{pattern: "DELETE /v1/projects/{id}/members/{user_id}", rule: session, handle: a.deleteMember},
		{pattern: "GET /v1/me/invitations", rule: session, handle: a.myInvitations},
		{pattern: "GET /v1/projects/{id}/versions", optional: auth.ScopeProjectRead, handle: a.listVersions},
		{pattern: "POST /v1/projects/{id}/versions", rule: version, handle: a.createVersion},
		{pattern: "POST /v1/versions/{id}/submit", rule: version, handle: a.submitVersion},
		{pattern: "GET /v1/versions/{id}/download", optional: auth.ScopeProjectRead, handle: a.download},
		{pattern: "POST /v1/files/lookup", handle: a.lookup},
		{pattern: "GET /v1/me/projects", rule: read, handle: a.myProjects},
		{pattern: "GET /v1/me/modrinth/projects", rule: session, handle: a.listModrinth},
		{pattern: "POST /v1/me/modrinth/projects/{modrinth_id}/copy", rule: session, handle: a.copyModrinth},
		{pattern: "GET /v1/tags", handle: a.listTags},
		{pattern: "POST /v1/tags", rule: admin, handle: a.createTag},
		{pattern: "PATCH /v1/tags/{kind}/{tag_id}", rule: admin, handle: a.patchTag},
		{pattern: "DELETE /v1/tags/{kind}/{tag_id}", rule: admin, handle: a.deleteTag},
		{pattern: "GET /v1/season", handle: a.getSeason},
		{pattern: "PATCH /v1/season", rule: admin, handle: a.patchSeason},
		{pattern: "GET /v1/news", handle: a.listNews},
		{pattern: "GET /v1/news/{slug}", optional: auth.ScopeProjectRead, handle: a.getNews},
		{pattern: "GET /v1/news/{slug}/banner", optional: auth.ScopeProjectRead, handle: a.getNewsBanner},
		{pattern: "GET /v1/admin/news", rule: admin, handle: a.listAllNews},
		{pattern: "POST /v1/admin/news", rule: admin, handle: a.createNews},
		{pattern: "PUT /v1/admin/news/{id}", rule: admin, handle: a.putNews},
		{pattern: "DELETE /v1/admin/news/{id}", rule: admin, handle: a.deleteNews},
		{pattern: "PUT /v1/admin/news/{id}/banner", rule: admin, handle: a.putNewsBanner},
		{pattern: "POST /v1/organizations", rule: session, handle: a.createOrganization},
		{pattern: "GET /v1/organizations/{slug}", optional: auth.ScopeProjectRead, handle: a.getOrganization},
		{pattern: "PATCH /v1/organizations/{id}", rule: session, handle: a.patchOrganization},
		{pattern: "DELETE /v1/organizations/{id}", rule: session, handle: a.deleteOrganization},
		{pattern: "PUT /v1/organizations/{id}/members", rule: session, handle: a.putOrganizationMembers},
		{pattern: "POST /v1/organizations/{id}/members/accept", rule: session, handle: a.joinOrganization},
		{pattern: "DELETE /v1/organizations/{id}/members/{user_id}", rule: session, handle: a.leaveOrganization},
		{pattern: "PUT /v1/organizations/{id}/projects/{project_id}", rule: session, handle: a.addOrganizationProject},
		{pattern: "DELETE /v1/organizations/{id}/projects/{project_id}", rule: session, handle: a.removeOrganizationProject},
		{pattern: "GET /v1/me/organizations", rule: session, handle: a.myOrganizations},
	}
}

func (a *api) register(mux *http.ServeMux, m *auth.Middleware) {
	for _, r := range a.routes() {
		h := httpx.Handle(r.handle)
		switch {
		case r.rule != nil:
			mux.Handle(r.pattern, m.Protect(*r.rule, func(w http.ResponseWriter, req *http.Request) {
				w.Header().Set("Cache-Control", "no-store")
				h(w, req)
			}))
		case r.optional != "":
			mux.Handle(r.pattern, m.Optional(r.optional, h))
		default:
			mux.Handle(r.pattern, m.Public(0, h))
		}
	}
}

// caller is the zero Principal for anonymous requests.
func caller(r *http.Request) auth.Principal {
	p, _ := auth.From(r.Context())
	return p
}

func staff(p auth.Principal) bool { return p.Role.AtLeast(auth.RoleModerator) }

// querier is a pool or a transaction.
type querier interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}

// memberRole is 0 for non-members, which includes the invited. Members of the
// project's organization have their role there.
func memberRole(ctx context.Context, q querier, project, user uuid.UUID) (int, error) {
	var role string
	err := q.QueryRow(ctx, "SELECT role FROM project_team WHERE project_id = $1 AND user_id = $2", project, user).Scan(&role)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	return projectRoles[role], err
}

// visible reports whether a project exists as far as the caller is concerned.
func visible(visibility string, role int, p auth.Principal) bool {
	return visibility == "public" || visibility == "unlisted" || role > 0 || staff(p)
}

// authorize locks the project for the transaction and requires at least need.
// A caller who may not see the project cannot tell it apart from a missing one.
func authorize(ctx context.Context, tx pgx.Tx, id uuid.UUID, p auth.Principal, need int) (project, int, error) {
	pr, err := loadProject(ctx, tx, "id = $1 FOR UPDATE", id)
	if err != nil {
		return pr, 0, err
	}
	role, err := memberRole(ctx, tx, id, p.UserID)
	switch {
	case err != nil:
		return pr, 0, err
	case !visible(pr.Visibility, role, p):
		return pr, role, httpx.ErrNotFound
	case role < need:
		return pr, role, httpx.ErrForbidden
	}
	return pr, role, nil
}

// pathID treats a malformed id like an unknown one.
func pathID(r *http.Request, name string) (uuid.UUID, error) {
	id, err := uuid.Parse(r.PathValue(name))
	if err != nil {
		return id, httpx.ErrNotFound
	}
	return id, nil
}

// pageSize reads ?limit=, 1 to 100.
func pageSize(r *http.Request) (int, error) {
	v := r.URL.Query().Get("limit")
	if v == "" {
		return 20, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 || n > 100 {
		return 0, httpx.Invalid("invalid_limit", "limit must be 1 to 100")
	}
	return n, nil
}

// page is the list envelope. rows holds one more than the limit if there is more.
func page[T any](w http.ResponseWriter, rows []T, limit int, cursor func(T) string) {
	var next *string
	if len(rows) > limit {
		rows = rows[:limit]
		c := cursor(rows[limit-1])
		next = &c
	}
	if rows == nil {
		rows = []T{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": rows, "next_cursor": next})
}

// idempotent claims the key of a create request, see db.Idempotent.
func idempotent(r *http.Request, tx pgx.Tx, key string, request any, id uuid.UUID) (uuid.UUID, bool, error) {
	existing, replay, err := db.Idempotent(r.Context(), tx, caller(r).UserID, r.Pattern+" "+r.URL.Path, key, request, id)
	if errors.Is(err, db.ErrKeyReused) {
		err = httpx.Conflict("idempotency_conflict", err.Error())
	}
	return existing, replay, err
}

func isNoRows(err error) bool { return errors.Is(err, pgx.ErrNoRows) }

func uniqueViolation(err error) bool {
	e, ok := errors.AsType[*pgconn.PgError](err)
	return ok && e.Code == "23505"
}
