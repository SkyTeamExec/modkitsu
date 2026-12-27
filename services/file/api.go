package main

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"path"
	"slices"
	"strings"
	"time"
	"unicode"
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
)

const (
	maxImage        = 5 << 20
	maxPending      = 20             // uploads a user may have open
	uploadLife      = 24 * time.Hour // the quarantine lifecycle rule removes leftovers after this
	completeTimeout = 5 * time.Minute
)

var (
	fileTypes  = []string{".jar", ".zip", ".mrpack"}
	imageTypes = []string{".png", ".jpg", ".jpeg", ".webp"}
)

type api struct {
	pool      *pgxpool.Pool
	store     *store
	catalog   catalogv1.CatalogServiceClient
	maxUpload int64
}

type route struct {
	pattern string
	rule    auth.Rule
	handle  func(http.ResponseWriter, *http.Request) error
}

// routes is the single list of endpoints; the OpenAPI test walks it.
func (a *api) routes() []route {
	version := auth.Rule{Role: auth.RoleUser, Scope: auth.ScopeVersionWrite}
	return []route{
		{"POST /v1/versions/{id}/uploads", version, a.uploadFile},
		{"GET /v1/versions/{id}/test-download", auth.Rule{Role: auth.RoleModerator}, a.testDownload},
		{"POST /v1/projects/{id}/uploads", auth.Rule{Role: auth.RoleUser, Scope: auth.ScopeProjectWrite}, a.uploadImage},
		{"POST /v1/organizations/{id}/uploads", auth.Rule{Role: auth.RoleUser, Scope: auth.ScopeProjectWrite}, a.uploadOrganizationIcon},
		// Only the user who began an upload can complete it.
		{"POST /v1/uploads/{id}/complete", version, a.complete},
	}
}

func (a *api) register(mux *http.ServeMux, m *auth.Middleware) {
	for _, r := range a.routes() {
		h := httpx.Handle(r.handle)
		mux.Handle(r.pattern, m.Protect(r.rule, func(w http.ResponseWriter, req *http.Request) {
			w.Header().Set("Cache-Control", "no-store") // responses carry upload URLs
			h(w, req)
		}))
	}
}

func userID(r *http.Request) uuid.UUID {
	p, _ := auth.From(r.Context())
	return p.UserID
}

// authorize asks catalog, which owns projects, organizations and roles, and
// returns the project or organization.
func (a *api) authorize(ctx context.Context, u upload) (uuid.UUID, error) {
	req := &catalogv1.AuthorizeUploadRequest{UserId: u.UserID.String()}
	switch {
	case u.VersionID != nil:
		req.Target = &catalogv1.AuthorizeUploadRequest_VersionId{VersionId: u.VersionID.String()}
	case u.Purpose == organizationIcon:
		req.Target = &catalogv1.AuthorizeUploadRequest_OrganizationId{OrganizationId: u.ProjectID.String()}
	default:
		req.Target = &catalogv1.AuthorizeUploadRequest_ProjectId{ProjectId: u.ProjectID.String()}
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	res, err := a.catalog.AuthorizeUpload(ctx, req)
	switch status.Code(err) {
	case codes.OK:
		return uuid.Parse(res.ProjectId)
	case codes.NotFound:
		return uuid.Nil, httpx.ErrNotFound
	case codes.PermissionDenied:
		return uuid.Nil, httpx.ErrForbidden
	case codes.FailedPrecondition:
		return uuid.Nil, httpx.Conflict("uploads_closed", "only drafts of visible projects accept uploads")
	}
	return uuid.Nil, err
}

// filename rejects anything that is not one plain name of an allowed type.
func filename(name string, types []string) error {
	ext := strings.ToLower(path.Ext(name))
	if !utf8.ValidString(name) || len(name) > 255 || len(name) == len(ext) || !slices.Contains(types, ext) ||
		strings.ContainsFunc(name, func(r rune) bool { return r == '/' || r == '\\' || !unicode.IsPrint(r) }) {
		return httpx.Invalid("invalid_filename", "filename must be a plain name ending in "+strings.Join(types, ", "))
	}
	return nil
}

type upload struct {
	ID        uuid.UUID
	UserID    uuid.UUID
	VersionID *uuid.UUID
	ProjectID uuid.UUID // the organization for its icon
	Purpose   string
	Filename  string
	Size      int64
	Primary   bool
	SHA512    *string
	Status    string
	CreatedAt time.Time
}

const uploadColumns = "id, user_id, version_id, project_id, purpose, filename, size_bytes, is_primary, sha512, status, created_at"

func (a *api) uploadFile(w http.ResponseWriter, r *http.Request) error {
	version, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		return httpx.ErrNotFound
	}
	in, ok := httpx.DecodeJSON[struct {
		Filename string `json:"filename"`
		Size     int64  `json:"size_bytes"`
		Primary  bool   `json:"primary"`
	}](w, r)
	if !ok {
		return nil
	}
	if err := filename(in.Filename, fileTypes); err != nil {
		return err
	}
	return a.create(w, r, upload{VersionID: &version, Purpose: "file", Filename: in.Filename, Size: in.Size, Primary: in.Primary}, a.maxUpload)
}

func (a *api) uploadImage(w http.ResponseWriter, r *http.Request) error {
	project, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		return httpx.ErrNotFound
	}
	in, ok := httpx.DecodeJSON[struct {
		Filename string `json:"filename"`
		Size     int64  `json:"size_bytes"`
		Purpose  string `json:"purpose"`
	}](w, r)
	if !ok {
		return nil
	}
	if err := filename(in.Filename, imageTypes); err != nil {
		return err
	}
	if in.Purpose != "icon" && in.Purpose != "gallery" {
		return httpx.Invalid("invalid_purpose", "purpose must be icon or gallery")
	}
	return a.create(w, r, upload{ProjectID: project, Purpose: in.Purpose, Filename: in.Filename, Size: in.Size}, min(maxImage, a.maxUpload))
}

// organizationIcon is the purpose of an upload that belongs to no project.
const organizationIcon = "organization_icon"

func (a *api) uploadOrganizationIcon(w http.ResponseWriter, r *http.Request) error {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		return httpx.ErrNotFound
	}
	in, ok := httpx.DecodeJSON[struct {
		Filename string `json:"filename"`
		Size     int64  `json:"size_bytes"`
	}](w, r)
	if !ok {
		return nil
	}
	if err := filename(in.Filename, imageTypes); err != nil {
		return err
	}
	return a.create(w, r, upload{ProjectID: id, Purpose: organizationIcon, Filename: in.Filename, Size: in.Size}, min(maxImage, a.maxUpload))
}

func (a *api) create(w http.ResponseWriter, r *http.Request, u upload, limit int64) error {
	key, err := httpx.IdempotencyKey(r)
	if err != nil {
		return err
	}
	if u.Size < 1 || u.Size > limit {
		return httpx.Invalid("invalid_size", "size_bytes is out of range")
	}
	ctx := r.Context()
	u.UserID = userID(r)
	if u.ProjectID, err = a.authorize(ctx, u); err != nil {
		return err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	var replay bool
	err = pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		// Serializes this user's requests, so the limit holds.
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1, 0))", u.UserID.String()); err != nil {
			return err
		}
		if id, replay, err = db.Idempotent(ctx, tx, u.UserID, r.URL.Path, key, u, id); errors.Is(err, db.ErrKeyReused) {
			return httpx.Conflict("idempotency_conflict", err.Error())
		} else if err != nil || replay {
			return err
		}
		tag, err := tx.Exec(ctx, `INSERT INTO uploads (id, user_id, version_id, project_id, purpose, filename, size_bytes, is_primary)
			SELECT $1, $2, $3, $4, $5, $6, $7, $8 WHERE (SELECT count(*) FROM uploads
				WHERE user_id = $2 AND status = 'pending' AND created_at > $9) < $10`,
			id, u.UserID, u.VersionID, u.ProjectID, u.Purpose, u.Filename, u.Size, u.Primary, time.Now().Add(-uploadLife), maxPending)
		if err == nil && tag.RowsAffected() == 0 {
			return httpx.Conflict("too_many_uploads", "complete or wait out your open uploads")
		}
		return err
	})
	if err != nil {
		return err
	}
	url, header, err := a.store.presign(ctx, id, u.Size)
	if err != nil {
		return err
	}
	code := http.StatusCreated
	if replay {
		code = http.StatusOK
	}
	headers := map[string]string{}
	for k := range header {
		headers[k] = header.Get(k)
	}
	httpx.WriteJSON(w, code, map[string]any{"id": id, "url": url, "headers": headers,
		"expires_at": time.Now().Add(uploadURLLife).UTC()})
	return nil
}

func writeUpload(w http.ResponseWriter, u upload) {
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"id": u.ID, "status": u.Status, "sha512": u.SHA512, "size_bytes": u.Size})
}

var errRejected = httpx.Conflict("upload_rejected", "this upload was rejected; start a new one")

// complete verifies what was uploaded and keeps a copy the uploader cannot change.
func (a *api) complete(w http.ResponseWriter, r *http.Request) error {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		return httpx.ErrNotFound
	}
	// Hashing a large file outlasts the usual write deadline.
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(completeTimeout))
	ctx, cancel := context.WithTimeout(r.Context(), completeTimeout)
	defer cancel()
	// user_id in the condition: another user's upload looks like a missing one.
	rows, _ := a.pool.Query(ctx, "SELECT "+uploadColumns+" FROM uploads WHERE id = $1 AND user_id = $2", id, userID(r))
	u, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[upload])
	if errors.Is(err, pgx.ErrNoRows) {
		return httpx.ErrNotFound
	} else if err != nil {
		return err
	}
	// The role or the version may have changed since the upload began.
	if _, err := a.authorize(ctx, u); err != nil {
		return err
	}
	switch {
	case u.Status == "completed":
		writeUpload(w, u)
		return nil
	case u.Status == "rejected":
		return errRejected
	case time.Since(u.CreatedAt) > uploadLife:
		return httpx.Conflict("upload_expired", "start a new upload")
	}
	source := "uploads/" + id.String()
	size, found, err := a.store.size(ctx, source)
	if err != nil {
		return err
	}
	if !found {
		return httpx.Conflict("not_uploaded", "PUT the file to the upload URL first")
	}
	wrongSize := httpx.Invalid("wrong_size", "the file does not have the declared size")
	if size != u.Size {
		return a.reject(ctx, id, wrongSize)
	}
	// The browser can still PUT to its URL, so hash and keep a copy it cannot reach.
	staging := "staging/" + uuid.NewString()
	if err := a.store.copy(ctx, source, a.store.quarantine, staging, nil); err != nil {
		return err
	}
	defer func() { _ = a.store.remove(context.WithoutCancel(ctx), a.store.quarantine, staging) }()
	sum, size, err := a.store.hash(ctx, staging)
	if err != nil {
		return err
	}
	if size != u.Size {
		return a.reject(ctx, id, wrongSize)
	}
	var contentType string
	if u.Purpose != "file" {
		data, err := a.store.read(ctx, staging) // at most maxImage, see the size check
		if err != nil {
			return err
		}
		var clean []byte
		var ok bool
		if contentType, clean, ok = checkImage(u.Filename, data); !ok {
			return a.reject(ctx, id, httpx.Invalid("invalid_image", "images must be a plain PNG, JPEG or WebP matching the file name"))
		}
		if !bytes.Equal(clean, data) {
			if sum, err = a.store.stage(ctx, staging, bytes.NewReader(clean), int64(len(clean))); err != nil {
				return err
			}
			u.Size = int64(len(clean))
		}
	}
	if err := a.store.copy(ctx, staging, a.store.quarantine, "blobs/"+sum, nil); err != nil {
		return err
	}
	blocked := false
	err = pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, "SELECT status, sha512 FROM uploads WHERE id = $1 FOR UPDATE", id).Scan(&u.Status, &u.SHA512); err != nil {
			return err
		}
		if u.Status != "pending" {
			return nil // a concurrent call finished first
		}
		u.SHA512 = &sum
		blocked, err = a.store.keep(ctx, tx, u, staging, sum, contentType)
		u.Status = "completed"
		if blocked {
			u.Status = "rejected"
		}
		return err
	})
	if err != nil {
		return err
	}
	// The upload object is only a leftover now; the lifecycle rule would take it too.
	_ = a.store.remove(context.WithoutCancel(ctx), a.store.quarantine, source)
	if blocked {
		// The quarantined blob stays: a rescan after a false positive reads it.
		return httpx.Invalid("blocked_file", "this file is blocked")
	}
	if u.Status != "completed" {
		return errRejected
	}
	writeUpload(w, u)
	return nil
}

// testDownload lets a moderator try a file that is not published. It comes from
// quarantine and never reaches the download counter, which catalog keeps.
func (a *api) testDownload(w http.ResponseWriter, r *http.Request) error {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		return httpx.ErrNotFound
	}
	sha := r.URL.Query().Get("sha512")
	var name string
	var blocked bool
	err = a.pool.QueryRow(r.Context(), `SELECT u.filename, b.blocked FROM uploads u JOIN blobs b ON b.sha512 = u.sha512
		WHERE u.version_id = $1 AND u.sha512 = $2 AND u.purpose = 'file' AND u.status = 'completed' LIMIT 1`, id, sha).Scan(&name, &blocked)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return httpx.ErrNotFound
	case err != nil:
		return err
	case blocked:
		return httpx.Conflict("malicious_file", "this file is malicious; nobody can download it here")
	}
	u, err := a.store.presignRead(r.Context(), "blobs/"+sha, name)
	if err != nil {
		return err
	}
	http.Redirect(w, r, u, http.StatusFound)
	return nil
}

// keep records the staged file of a pending upload, which is among the blobs already, and
// tells the others about it. It reports whether the file is blocked.
func (s *store) keep(ctx context.Context, tx pgx.Tx, u upload, staging, sum, contentType string) (blocked bool, err error) {
	if err := tx.QueryRow(ctx, `INSERT INTO blobs (sha512, size_bytes) VALUES ($1, $2)
		ON CONFLICT (sha512) DO UPDATE SET sha512 = EXCLUDED.sha512 RETURNING blocked`, sum, u.Size).Scan(&blocked); err != nil {
		return false, err
	}
	if _, err := tx.Exec(ctx, "UPDATE uploads SET status = CASE WHEN $2 THEN 'rejected' ELSE 'completed' END, sha512 = $3 WHERE id = $1", u.ID, blocked, sum); err != nil {
		return false, err
	}
	switch {
	case blocked:
	case u.Purpose == "file":
		_, err = event.Enqueue(ctx, tx, fileUploaded, uploadedData{u.ID, u.VersionID, u.ProjectID, u.UserID, sum, u.Filename, u.Size, u.Primary})
	default:
		// Images are not executable content, so they skip the scanner. "img/" keeps
		// them apart from version files, whose removal would otherwise take them.
		// ponytail: never removed, also not when the project is hidden.
		if err := s.copy(ctx, staging, s.bucket, "img/"+sum, map[string]string{"Content-Type": contentType}); err != nil {
			return false, err
		}
		_, err = event.Enqueue(ctx, tx, imageUploaded, imageData{u.ID, u.ProjectID, u.UserID, sum, u.Purpose})
	}
	return blocked, err
}

// reject closes an upload for good and returns why.
func (a *api) reject(ctx context.Context, id uuid.UUID, why *httpx.Error) error {
	if _, err := a.pool.Exec(ctx, "UPDATE uploads SET status = 'rejected' WHERE id = $1 AND status = 'pending'", id); err != nil {
		return err
	}
	if err := a.store.remove(ctx, a.store.quarantine, "uploads/"+id.String()); err != nil {
		return err
	}
	return why
}
