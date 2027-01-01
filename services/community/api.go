package main

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	catalogv1 "github.com/UnknowUser0/modkitsu/api/proto/catalog/v1"
	"github.com/UnknowUser0/modkitsu/platform/auth"
	"github.com/UnknowUser0/modkitsu/platform/db"
	"github.com/UnknowUser0/modkitsu/platform/event"
	"github.com/UnknowUser0/modkitsu/platform/httpx"
	"github.com/UnknowUser0/modkitsu/platform/ratelimit"
)

const (
	maxComment        = 10_000 // characters
	commentsPerMinute = 5      // per account, whatever addresses it uses
)

type api struct {
	pool    *pgxpool.Pool
	catalog catalogv1.CatalogServiceClient
	limiter *ratelimit.Limiter
}

type route struct {
	pattern string
	rule    *auth.Rule // nil: anyone may read, and may see more when signed in
	handle  func(http.ResponseWriter, *http.Request) error
}

// routes is the single list of endpoints; the OpenAPI test walks it. None takes
// an API token.
func (a *api) routes() []route {
	user := &auth.Rule{Role: auth.RoleUser}
	return []route{
		{"GET /v1/projects/{id}/follow", user, a.following},
		{"PUT /v1/projects/{id}/follow", user, a.follow},
		{"DELETE /v1/projects/{id}/follow", user, a.unfollow},
		{"GET /v1/me/follows", user, a.myFollows},
		{"GET /v1/followers", nil, a.followers},
		{"GET /v1/collections", nil, a.listCollections},
		{"POST /v1/collections", user, a.createCollection},
		{"GET /v1/collections/{id}", nil, a.getCollection},
		{"PATCH /v1/collections/{id}", user, a.patchCollection},
		{"DELETE /v1/collections/{id}", user, a.deleteCollection},
		{"PUT /v1/collections/{id}/projects/{project_id}", user, a.collect},
		{"DELETE /v1/collections/{id}/projects/{project_id}", user, a.drop},
		{"GET /v1/projects/{id}/comments", nil, a.comments},
		{"POST /v1/projects/{id}/comments", &auth.Rule{Role: auth.RoleUser, PerIP: 20}, a.comment},
		{"DELETE /v1/comments/{id}", user, a.removeComment},
		{"POST /v1/logs", &auth.Rule{Role: auth.RoleUser, PerIP: 20}, a.shareLog},
		{"GET /v1/logs/{id}", nil, a.readLog},
		{"DELETE /v1/logs/{id}", user, a.deleteLog},
		{"GET /v1/me/logs", user, a.myLogs},
		{"POST /v1/shared-instances", &auth.Rule{Role: auth.RoleUser, PerIP: 120}, a.shareInstance},
		{"GET /v1/shared-instances/{code}", nil, a.readShared},
		{"PUT /v1/shared-instances/{id}", user, a.changeShared},
		{"DELETE /v1/shared-instances/{id}", user, a.unshare},
		{"GET /v1/me/shared-instances", user, a.myShared},
		{"GET /v1/me/friends", user, a.myFriends},
		{"PUT /v1/me/friends/{id}", &auth.Rule{Role: auth.RoleUser, PerIP: 60}, a.befriend},
		{"DELETE /v1/me/friends/{id}", user, a.unfriend},
		{"PUT /v1/me/friends/{id}/note", user, a.nickname},
		{"POST /v1/me/friends/{id}/invite", user, a.invite},
		{"GET /v1/me/blocks", user, a.myBlocks},
		{"PUT /v1/me/blocks/{id}", user, a.block},
		{"DELETE /v1/me/blocks/{id}", user, a.unblock},
		{"GET /v1/me/friend-settings", user, a.friendSettings},
		{"PUT /v1/me/friend-settings", user, a.setFriendSettings},
		{"GET /v1/me/friend-invite", user, a.myInvite},
		{"DELETE /v1/me/friend-invite", user, a.dropInvite},
		{"GET /v1/friend-invites/{code}", user, a.readInvite},
		{"POST /v1/friend-invites/{code}", &auth.Rule{Role: auth.RoleUser, PerIP: 30}, a.takeInvite},
		{"PUT /v1/me/presence", user, a.appear},
		{"DELETE /v1/me/presence", user, a.disappear},
	}
}

func (a *api) register(mux *http.ServeMux, m *auth.Middleware) {
	for _, r := range a.routes() {
		h := httpx.Handle(r.handle)
		if r.rule == nil {
			if strings.HasPrefix(r.pattern, "GET /v1/collections") || strings.HasPrefix(r.pattern, "GET /v1/logs") ||
				strings.HasPrefix(r.pattern, "GET /v1/shared-instances") {
				mux.Handle(r.pattern, m.Optional("", h)) // no token has the empty scope
			} else {
				mux.Handle(r.pattern, m.Public(0, h))
			}
			continue
		}
		mux.Handle(r.pattern, m.Protect(*r.rule, func(w http.ResponseWriter, req *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			h(w, req)
		}))
	}
}

func caller(r *http.Request) auth.Principal {
	p, _ := auth.From(r.Context())
	return p
}

func pathID(r *http.Request) (uuid.UUID, error) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		return id, httpx.ErrNotFound
	}
	return id, nil
}

// paging reads ?limit= (1 to 100) and ?cursor=, an id before which to continue.
func paging(r *http.Request) (limit int, before uuid.UUID, err error) {
	limit, before = 20, uuid.Max
	q := r.URL.Query()
	if v := q.Get("limit"); v != "" {
		if limit, err = strconv.Atoi(v); err != nil || limit < 1 || limit > 100 {
			return 0, before, httpx.Invalid("invalid_limit", "limit must be 1 to 100")
		}
	}
	if v := q.Get("cursor"); v != "" {
		if before, err = uuid.Parse(v); err != nil {
			return 0, before, httpx.Invalid("invalid_cursor", "cursor is not one this list returned")
		}
	}
	return limit, before, nil
}

// page is the list envelope. rows holds one more than the limit if there is more.
func page[T any](w http.ResponseWriter, rows []T, limit int, cursor func(T) uuid.UUID) {
	var next *uuid.UUID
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

// project asks catalog about a project the caller wants to take part in. Drafts
// and hidden projects take nothing, from anyone.
func (a *api) project(ctx context.Context, id uuid.UUID) (*catalogv1.ProjectAccess, error) {
	p, err := a.access(ctx, id, uuid.Nil)
	if err == nil && p.Visibility != "public" && p.Visibility != "unlisted" {
		return nil, httpx.ErrNotFound
	}
	return p, err
}

func (a *api) access(ctx context.Context, project, user uuid.UUID) (*catalogv1.ProjectAccess, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	req := &catalogv1.GetProjectAccessRequest{ProjectId: project.String()}
	if user != uuid.Nil {
		req.UserId = user.String()
	}
	p, err := a.catalog.GetProjectAccess(ctx, req)
	if status.Code(err) == codes.NotFound {
		return nil, httpx.ErrNotFound
	}
	return p, err
}

// keep runs a write for a user whose account still exists.
func (a *api) keep(ctx context.Context, user uuid.UUID, write func(pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		if gone, err := event.Erased(ctx, tx, user); err != nil {
			return err
		} else if gone {
			return httpx.ErrNotFound
		}
		return write(tx)
	})
}

func (a *api) follow(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	if _, err := a.project(r.Context(), id); err != nil {
		return err
	}
	user := caller(r).UserID
	err = a.keep(r.Context(), user, func(tx pgx.Tx) error {
		_, err := tx.Exec(r.Context(), "INSERT INTO follows (user_id, project_id) VALUES ($1, $2) ON CONFLICT DO NOTHING", user, id)
		return err
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// unfollow works for any project, whatever became of it.
func (a *api) unfollow(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	if _, err := a.pool.Exec(r.Context(), "DELETE FROM follows WHERE user_id = $1 AND project_id = $2", caller(r).UserID, id); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (a *api) following(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var yes bool
	if err := a.pool.QueryRow(r.Context(), "SELECT EXISTS (SELECT 1 FROM follows WHERE user_id = $1 AND project_id = $2)",
		caller(r).UserID, id).Scan(&yes); err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]bool{"following": yes})
	return nil
}

func (a *api) myFollows(w http.ResponseWriter, r *http.Request) error {
	limit, before, err := paging(r)
	if err != nil {
		return err
	}
	type followed struct {
		ProjectID uuid.UUID `json:"project_id"`
		CreatedAt time.Time `json:"followed_at"`
	}
	rows, _ := a.pool.Query(r.Context(), `SELECT project_id, created_at FROM follows
		WHERE user_id = $1 AND project_id < $2 ORDER BY project_id DESC LIMIT $3`, caller(r).UserID, before, limit+1)
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[followed])
	if err != nil {
		return err
	}
	page(w, items, limit, func(f followed) uuid.UUID { return f.ProjectID })
	return nil
}

type comment struct {
	ID         uuid.UUID `json:"id"`
	ProjectID  uuid.UUID `json:"project_id"`
	AuthorID   uuid.UUID `json:"author_id"`
	AuthorName string    `json:"author_name"`
	Body       string    `json:"body_md"` // stored raw, sanitized where it is rendered
	CreatedAt  time.Time `json:"created_at"`
}

const commentColumns = "id, project_id, author_id, author_name, body_md, created_at"

func (a *api) comments(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	limit, before, err := paging(r)
	if err != nil {
		return err
	}
	if _, err := a.project(r.Context(), id); err != nil {
		return err
	}
	rows, _ := a.pool.Query(r.Context(), "SELECT "+commentColumns+` FROM comments
		WHERE project_id = $1 AND id < $2 AND deleted_at IS NULL ORDER BY id DESC LIMIT $3`, id, before, limit+1)
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[comment])
	if err != nil {
		return err
	}
	page(w, items, limit, func(c comment) uuid.UUID { return c.ID })
	return nil
}

type commentData struct {
	CommentID uuid.UUID `json:"comment_id"`
	ProjectID uuid.UUID `json:"project_id"`
	AuthorID  uuid.UUID `json:"author_id"`
}

func (a *api) comment(w http.ResponseWriter, r *http.Request) error {
	project, err := pathID(r)
	if err != nil {
		return err
	}
	in, ok := httpx.DecodeJSON[struct {
		Body string `json:"body_md"`
	}](w, r)
	if !ok {
		return nil
	}
	key, err := httpx.IdempotencyKey(r)
	if err != nil {
		return err
	}
	if !utf8.ValidString(in.Body) || strings.ContainsRune(in.Body, 0) || strings.TrimSpace(in.Body) == "" ||
		utf8.RuneCountInString(in.Body) > maxComment {
		return httpx.Invalid("invalid_body", "a comment has 1 to 10000 characters")
	}
	me := caller(r)
	if a.limiter != nil {
		if ok, retry := a.limiter.Allow(r.Context(), "community:comment:"+me.UserID.String(), commentsPerMinute, time.Minute); !ok {
			w.Header().Set("Retry-After", strconv.Itoa(int(retry.Seconds())+1))
			return &httpx.Error{Status: http.StatusTooManyRequests, Code: "rate_limited", Detail: "too many comments; wait a minute"}
		}
	}
	if _, err := a.project(r.Context(), project); err != nil {
		return err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	var c comment
	var replay bool
	err = a.keep(r.Context(), me.UserID, func(tx pgx.Tx) error {
		ctx := r.Context()
		id, replay, err = db.Idempotent(ctx, tx, me.UserID, r.Pattern+" "+r.URL.Path, key, in, id)
		if errors.Is(err, db.ErrKeyReused) {
			return httpx.Conflict("idempotency_conflict", err.Error())
		} else if err != nil {
			return err
		}
		if !replay {
			if _, err := tx.Exec(ctx, "INSERT INTO comments (id, project_id, author_id, author_name, body_md) VALUES ($1, $2, $3, $4, $5)",
				id, project, me.UserID, me.Username, in.Body); err != nil {
				return err
			}
			if _, err := event.Enqueue(ctx, tx, commentCreated, commentData{id, project, me.UserID}); err != nil {
				return err
			}
		}
		rows, _ := tx.Query(ctx, "SELECT "+commentColumns+" FROM comments WHERE id = $1", id)
		c, err = pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[comment])
		return err
	})
	if err != nil {
		return err
	}
	code := http.StatusCreated
	if replay {
		code = http.StatusOK
	}
	httpx.WriteJSON(w, code, c)
	return nil
}

// removeComment hides a comment: for its author, a maintainer of the project or
// a moderator.
func (a *api) removeComment(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	me := caller(r)
	var author, project uuid.UUID
	err = a.pool.QueryRow(r.Context(), "SELECT author_id, project_id FROM comments WHERE id = $1 AND deleted_at IS NULL", id).
		Scan(&author, &project)
	if errors.Is(err, pgx.ErrNoRows) {
		return httpx.ErrNotFound
	} else if err != nil {
		return err
	}
	byStaff := false
	if author != me.UserID {
		p, err := a.access(r.Context(), project, me.UserID)
		if err != nil && !errors.Is(err, httpx.ErrNotFound) {
			return err
		}
		if role := p.GetRole(); role != "owner" && role != "maintainer" {
			if !me.Role.AtLeast(auth.RoleModerator) {
				return httpx.ErrForbidden
			}
			byStaff = true
		}
	}
	err = pgx.BeginFunc(r.Context(), a.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(r.Context(), "UPDATE comments SET deleted_at = now(), deleted_by = $2 WHERE id = $1 AND deleted_at IS NULL",
			id, me.UserID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return httpx.ErrNotFound
		}
		if byStaff {
			_, err = tx.Exec(r.Context(), "INSERT INTO audit_log (actor_id, action, target_id) VALUES ($1, 'comment.remove', $2)", me.UserID, id)
		}
		return err
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
