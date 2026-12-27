package main

import (
	"context"
	"errors"
	"net/http"
	"slices"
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
	"github.com/UnknowUser0/modkitsu/platform/httpx"
)

const (
	maxReason      = 2000 // characters
	maxOpenReports = 5    // per reporter, so one account cannot bury the queue
)

type api struct {
	pool    *pgxpool.Pool
	catalog catalogv1.CatalogServiceClient
}

type route struct {
	pattern string
	rule    auth.Rule
	handle  func(http.ResponseWriter, *http.Request) error
}

// routes is the single list of endpoints; the OpenAPI test walks it. None takes
// an API token. A moderator has that role only after two-factor.
func (a *api) routes() []route {
	moderator := auth.Rule{Role: auth.RoleModerator}
	user := auth.Rule{Role: auth.RoleUser}
	return []route{
		{"GET /v1/moderation/summary", moderator, a.summary},
		{"GET /v1/moderation/queue", moderator, a.queue},
		{"GET /v1/moderation/items/{id}", moderator, a.item},
		{"POST /v1/moderation/items/{id}/decision", moderator, a.decideItem},
		{"POST /v1/reports", auth.Rule{Role: auth.RoleUser, PerIP: 10}, a.report},
		{"GET /v1/moderation/reports", moderator, a.reports},
		{"GET /v1/moderation/versions/{id}/decisions", user, a.versionDecisions},
		{"GET /v1/moderation/projects/{id}/decisions", user, a.projectDecisions},
		{"POST /v1/moderation/decisions/{id}/appeal", user, a.appeal},
		{"GET /v1/moderation/appeals", moderator, a.appeals},
		{"POST /v1/moderation/appeals/{id}/decision", moderator, a.decideAppeal},
	}
}

func (a *api) register(mux *http.ServeMux, m *auth.Middleware) {
	for _, r := range a.routes() {
		h := httpx.Handle(r.handle)
		mux.Handle(r.pattern, m.Protect(r.rule, func(w http.ResponseWriter, req *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			h(w, req)
		}))
	}
}

func userID(r *http.Request) uuid.UUID {
	p, _ := auth.From(r.Context())
	return p.UserID
}

func pathID(r *http.Request) (uuid.UUID, error) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		return id, httpx.ErrNotFound
	}
	return id, nil
}

func reason(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" || !utf8.ValidString(s) || strings.ContainsRune(s, 0) || utf8.RuneCountInString(s) > maxReason {
		return s, httpx.Invalid("invalid_reason", "give a reason of at most 2000 characters")
	}
	return s, nil
}

// paging reads limit and cursor. from is the cursor of the first page.
func paging(r *http.Request, from uuid.UUID) (int, uuid.UUID, error) {
	limit, after := 20, from
	q := r.URL.Query()
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 100 {
			return 0, after, httpx.Invalid("invalid_limit", "limit must be 1 to 100")
		}
		limit = n
	}
	if v := q.Get("cursor"); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			return 0, after, httpx.Invalid("invalid_cursor", "cursor is not one this list returned")
		}
		after = id
	}
	return limit, after, nil
}

// page writes at most limit items; one more in items means there is a next page.
func page[T any](w http.ResponseWriter, items []T, limit int, id func(T) uuid.UUID) {
	var next *uuid.UUID
	if len(items) > limit {
		items = items[:limit]
		last := id(items[limit-1])
		next = &last
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "next_cursor": next})
}

type judged struct {
	VersionID *uuid.UUID           `json:"version_id"`
	Files     []file               `json:"files"`
	Findings  map[string][]finding `json:"findings"` // by SHA-512
}

type queued struct {
	item
	Findings map[string][]finding `json:"findings"` // by SHA-512
	Others   []judged             `json:"others"`   // that are published with the project
	Diff     *diff                `json:"diff"`     // against the last published version
	Report   *string              `json:"report"`
}

type diff struct {
	Added   []file `json:"added"`
	Removed []file `json:"removed"`
}

func without(files, others []file) []file {
	out := []file{}
	for _, f := range files {
		if !slices.ContainsFunc(others, func(o file) bool { return o.SHA512 == f.SHA512 && o.Filename == f.Filename }) {
			out = append(out, f)
		}
	}
	return out
}

func findings(ctx context.Context, tx pgx.Tx, files []file) (map[string][]finding, error) {
	all := map[string][]finding{}
	for _, f := range files {
		var found []finding
		err := tx.QueryRow(ctx, "SELECT findings FROM file_verdicts WHERE sha512 = $1", f.SHA512).Scan(&found)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		all[f.SHA512] = found
	}
	return all, nil
}

func describe(ctx context.Context, tx pgx.Tx, it item) (queued, error) {
	q := queued{item: it, Findings: map[string][]finding{}, Others: []judged{}}
	if it.Kind == "report" {
		err := tx.QueryRow(ctx, "SELECT reason FROM reports WHERE item_id = $1", it.ID).Scan(&q.Report)
		return q, err
	}
	if it.Kind == "project" {
		versions, err := loadItems(ctx, tx, "kind = 'version' AND project_id = $1 AND (version_id = $2 OR status = 'waiting') ORDER BY id DESC", it.ProjectID, it.VersionID)
		if err != nil {
			return q, err
		}
		for _, v := range versions {
			found, err := findings(ctx, tx, v.Files)
			if err != nil {
				return q, err
			}
			if it.VersionID != nil && *v.VersionID == *it.VersionID {
				q.Files, q.Findings = v.Files, found
			} else {
				q.Others = append(q.Others, judged{v.VersionID, v.Files, found})
			}
		}
		return q, nil
	}
	var err error
	if q.Findings, err = findings(ctx, tx, it.Files); err != nil {
		return q, err
	}
	var previous []file
	err = tx.QueryRow(ctx, `SELECT files FROM review_items WHERE project_id = $1 AND kind = 'version' AND outcome = 'approved'
		AND id < $2 ORDER BY id DESC LIMIT 1`, it.ProjectID, it.ID).Scan(&previous)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return q, err
	}
	q.Diff = &diff{without(it.Files, previous), without(previous, it.Files)}
	return q, nil
}

// summary counts what waits for a moderator.
func (a *api) summary(w http.ResponseWriter, r *http.Request) error {
	var out struct {
		Projects int `json:"projects"`
		Versions int `json:"versions"`
		Reports  int `json:"reports"`
		Appeals  int `json:"appeals"`
	}
	if err := a.pool.QueryRow(r.Context(), `SELECT count(*) FILTER (WHERE kind = 'project'), count(*) FILTER (WHERE kind = 'version'),
		count(*) FILTER (WHERE kind = 'report'), (SELECT count(*) FROM appeals WHERE status = 'open') FROM review_items WHERE status = 'open'`).
		Scan(&out.Projects, &out.Versions, &out.Reports, &out.Appeals); err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, out)
	return nil
}

// queue lists open items, the oldest first.
func (a *api) queue(w http.ResponseWriter, r *http.Request) error {
	limit, after, err := paging(r, uuid.Nil)
	if err != nil {
		return err
	}
	kind := r.URL.Query().Get("kind")
	if kind != "" && !slices.Contains([]string{"project", "version", "report"}, kind) {
		return httpx.Invalid("invalid_kind", "kind must be project, version or report")
	}
	var out []queued
	err = pgx.BeginFunc(r.Context(), a.pool, func(tx pgx.Tx) error {
		items, err := loadItems(r.Context(), tx, "status = 'open' AND id > $1 AND ($3 = '' OR kind = $3) ORDER BY id LIMIT $2", after, limit+1, kind)
		if err != nil {
			return err
		}
		out = make([]queued, len(items))
		for i, it := range items {
			if out[i], err = describe(r.Context(), tx, it); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	page(w, out, limit, func(q queued) uuid.UUID { return q.ID })
	return nil
}

// item is one entry of the queue, also after its decision.
func (a *api) item(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var out queued
	err = pgx.BeginFunc(r.Context(), a.pool, func(tx pgx.Tx) error {
		items, err := loadItems(r.Context(), tx, "id = $1", id)
		if err != nil {
			return err
		}
		if len(items) == 0 {
			return httpx.ErrNotFound
		}
		out, err = describe(r.Context(), tx, items[0])
		return err
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, out)
	return nil
}

type verdictInput struct {
	Decision string `json:"decision"`
	Reason   string `json:"reason"`
}

func audit(ctx context.Context, tx pgx.Tx, actor uuid.UUID, action string, target uuid.UUID) error {
	_, err := tx.Exec(ctx, "INSERT INTO audit_log (actor_id, action, target_id) VALUES ($1, $2, $3)", actor, action, target)
	return err
}

func (a *api) decideItem(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	in, ok := httpx.DecodeJSON[verdictInput](w, r)
	if !ok {
		return nil
	}
	outcome := map[string]string{"approve": approved, "reject": rejected, "return": returned, "hide": hidden}[in.Decision]
	if outcome == "" {
		return httpx.Invalid("invalid_decision", "decision must be approve, reject, return or hide")
	}
	if in.Reason, err = reason(in.Reason); err != nil {
		return err
	}
	ctx, me := r.Context(), userID(r)
	if err := a.impartial(ctx, me, "SELECT project_id FROM review_items WHERE id = $1", id); err != nil {
		return err
	}
	err = pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		if err := serialize(ctx, tx); err != nil {
			return err
		}
		items, err := loadItems(ctx, tx, "id = $1", id)
		if err != nil {
			return err
		}
		if len(items) == 0 {
			return httpx.ErrNotFound
		}
		it := items[0]
		switch {
		case it.Status != "open":
			return httpx.Conflict("not_open", "this item is not waiting for a decision")
		case it.SubmittedBy != nil && *it.SubmittedBy == me:
			return &httpx.Error{Status: http.StatusForbidden, Code: "own_submission", Detail: "someone else must review what you submitted"}
		// A project is not rejected for good: its team changes it, or it is hidden.
		case (it.Kind == "project" && outcome == rejected) || (it.Kind != "project" && outcome == returned):
			return httpx.Invalid("invalid_decision", "return a project; reject a version")
		case it.Kind == "report" && outcome == approved:
			outcome = "dismissed"
		case it.Kind == "report" && outcome == rejected && it.VersionID == nil:
			return httpx.Invalid("no_version", "the report names no version; dismiss it or hide the project")
		}
		apply := decide
		if it.Kind == "project" {
			apply = decideProject
		}
		if err := apply(ctx, tx, it, &me, outcome, in.Reason); err != nil {
			return err
		}
		return audit(ctx, tx, me, "item."+outcome, it.ID)
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"decision": outcome})
	return nil
}

func (a *api) report(w http.ResponseWriter, r *http.Request) error {
	in, ok := httpx.DecodeJSON[struct {
		ProjectID uuid.UUID  `json:"project_id"`
		VersionID *uuid.UUID `json:"version_id"`
		Reason    string     `json:"reason"`
	}](w, r)
	if !ok {
		return nil
	}
	key, err := httpx.IdempotencyKey(r)
	if err != nil {
		return err
	}
	if in.ProjectID == uuid.Nil {
		return httpx.Invalid("invalid_project", "project_id is required")
	}
	if in.Reason, err = reason(in.Reason); err != nil {
		return err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	ctx, me := r.Context(), userID(r)
	if err := a.reportable(ctx, in.ProjectID, in.VersionID); err != nil {
		return err
	}
	code := http.StatusCreated
	err = pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		if err := serialize(ctx, tx); err != nil { // the limit must hold
			return err
		}
		var replay bool
		if id, replay, err = db.Idempotent(ctx, tx, me, r.URL.Path, key, in, id); errors.Is(err, db.ErrKeyReused) {
			return httpx.Conflict("idempotency_conflict", err.Error())
		} else if err != nil || replay {
			code = http.StatusOK
			return err
		}
		var open int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM reports p JOIN review_items i ON i.id = p.item_id
			WHERE p.reporter_id = $1 AND i.status = 'open'`, me).Scan(&open); err != nil {
			return err
		}
		if open >= maxOpenReports {
			return httpx.Conflict("too_many_reports", "wait until your open reports are decided")
		}
		var itemID uuid.UUID
		if err := tx.QueryRow(ctx, `INSERT INTO review_items (kind, project_id, version_id, submitted_by, status)
			VALUES ('report', $1, $2, $3, 'open') RETURNING id`, in.ProjectID, in.VersionID, me).Scan(&itemID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, "INSERT INTO reports (id, reporter_id, project_id, version_id, reason, item_id) VALUES ($1, $2, $3, $4, $5, $6)",
			id, me, in.ProjectID, in.VersionID, in.Reason, itemID)
		if err != nil {
			return err
		}
		return queueMoved(ctx, tx)
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, code, map[string]any{"id": id})
	return nil
}

type reportRow struct {
	ID         uuid.UUID  `json:"id"`
	ReporterID uuid.UUID  `json:"reporter_id"`
	ProjectID  uuid.UUID  `json:"project_id"`
	VersionID  *uuid.UUID `json:"version_id"`
	Reason     string     `json:"reason"`
	ItemID     uuid.UUID  `json:"item_id"`
	Status     string     `json:"status"`
	CreatedAt  time.Time  `json:"created_at"`
}

// list answers one page of a query with the columns of T, newest first. The
// query takes $1 as the cursor and $2 as the limit.
func list[T any](a *api, w http.ResponseWriter, r *http.Request, id func(T) uuid.UUID, query string, args ...any) error {
	limit, before, err := paging(r, uuid.Max)
	if err != nil {
		return err
	}
	rows, _ := a.pool.Query(r.Context(), query, append([]any{before, limit + 1}, args...)...)
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[T])
	if err != nil {
		return err
	}
	page(w, items, limit, id)
	return nil
}

func (a *api) reports(w http.ResponseWriter, r *http.Request) error {
	return list(a, w, r, func(x reportRow) uuid.UUID { return x.ID },
		`SELECT p.id, p.reporter_id, p.project_id, p.version_id, p.reason, p.item_id, i.status, p.created_at
		FROM reports p JOIN review_items i ON i.id = p.item_id WHERE p.id < $1 ORDER BY p.id DESC LIMIT $2`)
}

type decisionRow struct {
	ID        uuid.UUID  `json:"id"`
	VersionID *uuid.UUID `json:"version_id"`
	Decision  string     `json:"decision"`
	Reason    string     `json:"reason"`
	CreatedAt time.Time  `json:"created_at"`
	// The state of the appeal, if there is one, and what was answered to it.
	Appeal       *string `json:"appeal"`
	AppealReason *string `json:"appeal_reason"`
}

// reportable asks catalog whether the public can see what is reported.
func (a *api) reportable(ctx context.Context, project uuid.UUID, version *uuid.UUID) error {
	req := &catalogv1.CheckReportTargetRequest{ProjectId: project.String()}
	if version != nil {
		req.VersionId = version.String()
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	_, err := a.catalog.CheckReportTarget(ctx, req)
	if status.Code(err) == codes.NotFound {
		return httpx.ErrNotFound
	}
	return err
}

// impartial refuses a moderator who is on the team of the project that query
// finds for id. It asks catalog before the transaction, which holds a lock.
func (a *api) impartial(ctx context.Context, moderator uuid.UUID, query string, id uuid.UUID) error {
	var project uuid.UUID
	if err := a.pool.QueryRow(ctx, query, id).Scan(&project); errors.Is(err, pgx.ErrNoRows) {
		return httpx.ErrNotFound
	} else if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	p, err := a.catalog.GetProjectAccess(ctx, &catalogv1.GetProjectAccessRequest{ProjectId: project.String(), UserId: moderator.String()})
	if status.Code(err) == codes.NotFound {
		return nil // no project, so no team
	} else if err != nil {
		return err
	}
	if p.GetRole() != "" {
		return &httpx.Error{Status: http.StatusForbidden, Code: "own_project", Detail: "a moderator outside the project's team must decide this"}
	}
	return nil
}

// member asks catalog whether the caller belongs to the team: as uploader or
// above for a version, maintainer or above for a project. Catalog checks the
// role before it says that the target takes no uploads.
func (a *api) member(ctx context.Context, user, project uuid.UUID, version *uuid.UUID) error {
	req := &catalogv1.AuthorizeUploadRequest{UserId: user.String(),
		Target: &catalogv1.AuthorizeUploadRequest_ProjectId{ProjectId: project.String()}}
	if version != nil {
		req.Target = &catalogv1.AuthorizeUploadRequest_VersionId{VersionId: version.String()}
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	_, err := a.catalog.AuthorizeUpload(ctx, req)
	switch status.Code(err) {
	case codes.OK, codes.FailedPrecondition:
		return nil
	case codes.NotFound:
		return httpx.ErrNotFound
	case codes.PermissionDenied:
		return httpx.ErrForbidden
	}
	return err
}

// The moderator is not named: appeals go to the queue, not to a person.
const selectDecisions = `SELECT d.id, d.version_id, d.decision, d.reason, d.created_at, p.status, p.decided_reason
	FROM decisions d LEFT JOIN appeals p ON p.decision_id = d.id WHERE `

func (a *api) versionDecisions(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	if err := a.member(r.Context(), userID(r), uuid.Nil, &id); err != nil {
		return err
	}
	return list(a, w, r, func(x decisionRow) uuid.UUID { return x.ID },
		selectDecisions+"d.version_id = $3 AND d.id < $1 ORDER BY d.id DESC LIMIT $2", id)
}

func (a *api) projectDecisions(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	if err := a.member(r.Context(), userID(r), id, nil); err != nil {
		return err
	}
	return list(a, w, r, func(x decisionRow) uuid.UUID { return x.ID },
		selectDecisions+"d.project_id = $3 AND d.decision <> 'dismissed' AND d.id < $1 ORDER BY d.id DESC LIMIT $2", id)
}

func (a *api) appeal(w http.ResponseWriter, r *http.Request) error {
	decision, err := pathID(r)
	if err != nil {
		return err
	}
	in, ok := httpx.DecodeJSON[struct {
		Reason string `json:"reason"`
	}](w, r)
	if !ok {
		return nil
	}
	if in.Reason, err = reason(in.Reason); err != nil {
		return err
	}
	ctx, me := r.Context(), userID(r)
	var project uuid.UUID
	var version *uuid.UUID
	var kind string
	err = a.pool.QueryRow(ctx, "SELECT project_id, version_id, decision FROM decisions WHERE id = $1", decision).
		Scan(&project, &version, &kind)
	if errors.Is(err, pgx.ErrNoRows) {
		return httpx.ErrNotFound
	} else if err != nil {
		return err
	}
	if kind == hidden {
		version = nil // hiding concerns the whole project
	}
	if err := a.member(ctx, me, project, version); err != nil {
		return err
	}
	if kind != rejected && kind != hidden {
		return httpx.Conflict("not_appealable", "only a rejection or a hidden project can be appealed")
	}
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	err = pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `INSERT INTO appeals (id, decision_id, user_id, reason) VALUES ($1, $2, $3, $4)
			ON CONFLICT (decision_id) DO NOTHING`, id, decision, me, in.Reason)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return httpx.Conflict("already_appealed", "this decision has been appealed")
		}
		return queueMoved(ctx, tx)
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{"id": id})
	return nil
}

type appealRow struct {
	ID         uuid.UUID  `json:"id"`
	DecisionID uuid.UUID  `json:"decision_id"`
	UserID     uuid.UUID  `json:"user_id"`
	Reason     string     `json:"reason"`
	ProjectID  uuid.UUID  `json:"project_id"`
	VersionID  *uuid.UUID `json:"version_id"`
	Decision   string     `json:"decision"`
	Decided    string     `json:"decision_reason"`
	CreatedAt  time.Time  `json:"created_at"`
}

func (a *api) appeals(w http.ResponseWriter, r *http.Request) error {
	return list(a, w, r, func(x appealRow) uuid.UUID { return x.ID },
		`SELECT p.id, p.decision_id, p.user_id, p.reason, d.project_id, d.version_id, d.decision, d.reason, p.created_at
		FROM appeals p JOIN decisions d ON d.id = p.decision_id
		WHERE p.status = 'open' AND p.id < $1 ORDER BY p.id DESC LIMIT $2`)
}

func (a *api) decideAppeal(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	in, ok := httpx.DecodeJSON[verdictInput](w, r)
	if !ok {
		return nil
	}
	outcome := map[string]string{"accept": "accepted", "deny": "denied"}[in.Decision]
	if outcome == "" {
		return httpx.Invalid("invalid_decision", "decision must be accept or deny")
	}
	if in.Reason, err = reason(in.Reason); err != nil {
		return err
	}
	ctx, me := r.Context(), userID(r)
	if err := a.impartial(ctx, me, `SELECT i.project_id FROM appeals p JOIN decisions d ON d.id = p.decision_id
		JOIN review_items i ON i.id = d.item_id WHERE p.id = $1`, id); err != nil {
		return err
	}
	err = pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		if err := serialize(ctx, tx); err != nil {
			return err
		}
		var status, was string
		var appellant, itemID uuid.UUID
		var moderator *uuid.UUID
		err := tx.QueryRow(ctx, `SELECT p.status, p.user_id, d.item_id, d.moderator_id, d.decision
			FROM appeals p JOIN decisions d ON d.id = p.decision_id WHERE p.id = $1`, id).
			Scan(&status, &appellant, &itemID, &moderator, &was)
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.ErrNotFound
		} else if err != nil {
			return err
		}
		switch {
		case status != "open":
			return httpx.Conflict("not_open", "this appeal is already decided")
		case (moderator != nil && *moderator == me) || appellant == me:
			return &httpx.Error{Status: http.StatusForbidden, Code: "own_decision", Detail: "another moderator must decide this appeal"}
		}
		if _, err := tx.Exec(ctx, "UPDATE appeals SET status = $2, decided_by = $3, decided_reason = $4, decided_at = now() WHERE id = $1",
			id, outcome, me, in.Reason); err != nil {
			return err
		}
		if outcome == "accepted" {
			if err := overturn(ctx, tx, itemID, was, me, in.Reason); err != nil {
				return err
			}
		}
		if err := queueMoved(ctx, tx); err != nil {
			return err
		}
		return audit(ctx, tx, me, "appeal."+outcome, id)
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": outcome})
	return nil
}

func overturn(ctx context.Context, tx pgx.Tx, itemID uuid.UUID, was string, me uuid.UUID, why string) error {
	items, err := loadItems(ctx, tx, "id = $1", itemID)
	if err != nil {
		return err
	}
	it := items[0]
	if was == hidden {
		if err := decide(ctx, tx, it, &me, restored, why); err != nil {
			return err
		}
		// A version hidden from the queue was never decided on its merits; one
		// rejected since then stays rejected.
		if _, err := tx.Exec(ctx, "UPDATE review_items SET status = 'open', outcome = NULL WHERE id = $1 AND kind <> 'report' AND outcome = $2",
			it.ID, hidden); err != nil {
			return err
		}
		return queueProject(ctx, tx, it.ProjectID)
	}
	if it.Kind == "report" {
		// The files are known from the review of the version.
		versions, err := loadItems(ctx, tx, "kind = 'version' AND version_id = $1", it.VersionID)
		if err != nil {
			return err
		}
		if len(versions) == 1 {
			it = versions[0]
		}
	}
	// The first review of its project is still to come, so the version waits for that.
	if known, err := passed(ctx, tx, it); err != nil {
		return err
	} else if !known && it.Kind == "version" {
		found, err := publishable(ctx, tx, it)
		if err != nil {
			return err
		}
		if err := review(ctx, tx, it, "waiting", found); err != nil {
			return err
		}
		return queueProject(ctx, tx, it.ProjectID)
	}
	return decide(ctx, tx, it, &me, approved, why)
}
