package main

import (
	"context"
	"errors"
	"log/slog"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	catalogv1 "github.com/UnknowUser0/modkitsu/api/proto/catalog/v1"
	"github.com/UnknowUser0/modkitsu/platform/httpx"
)

type grpcServer struct {
	catalogv1.UnimplementedCatalogServiceServer
	pool *pgxpool.Pool
}

// AuthorizeUpload implements catalog.proto.
func (s grpcServer) AuthorizeUpload(ctx context.Context, req *catalogv1.AuthorizeUploadRequest) (*catalogv1.AuthorizeUploadResponse, error) {
	user, userErr := uuid.Parse(req.GetUserId())
	if raw := req.GetOrganizationId(); raw != "" {
		id, err := uuid.Parse(raw)
		if userErr != nil || err != nil {
			return nil, status.Error(codes.InvalidArgument, "bad id")
		}
		switch _, role, err := loadOrganization(ctx, s.pool, "id = $1", id, user); {
		case errors.Is(err, httpx.ErrNotFound):
			return nil, status.Error(codes.NotFound, "no such target")
		case err != nil:
			slog.ErrorContext(ctx, "authorize upload", "error", err)
			return nil, status.Error(codes.Internal, "authorization failed")
		case role < maintainer:
			return nil, status.Error(codes.PermissionDenied, "role too low")
		}
		return &catalogv1.AuthorizeUploadResponse{ProjectId: id.String()}, nil
	}
	need, query, raw := maintainer, "SELECT id, visibility <> 'hidden' FROM projects WHERE id = $1", req.GetProjectId()
	if v := req.GetVersionId(); v != "" {
		need, raw = uploader, v
		query = `SELECT p.id, p.visibility <> 'hidden' AND v.status = 'draft'
			FROM versions v JOIN projects p ON p.id = v.project_id WHERE v.id = $1`
	}
	target, err := uuid.Parse(raw)
	if userErr != nil || err != nil {
		return nil, status.Error(codes.InvalidArgument, "bad id")
	}
	var projectID uuid.UUID
	var open bool
	switch err := s.pool.QueryRow(ctx, query, target).Scan(&projectID, &open); {
	case isNoRows(err):
		return nil, status.Error(codes.NotFound, "no such target")
	case err != nil:
		slog.ErrorContext(ctx, "authorize upload", "error", err)
		return nil, status.Error(codes.Internal, "authorization failed")
	}
	role, err := memberRole(ctx, s.pool, projectID, user)
	switch {
	case err != nil:
		slog.ErrorContext(ctx, "authorize upload", "error", err)
		return nil, status.Error(codes.Internal, "authorization failed")
	case role == 0:
		return nil, status.Error(codes.NotFound, "no such target")
	case role < need:
		return nil, status.Error(codes.PermissionDenied, "role too low")
	case !open:
		return nil, status.Error(codes.FailedPrecondition, "target does not accept uploads")
	}
	return &catalogv1.AuthorizeUploadResponse{ProjectId: projectID.String()}, nil
}

// CheckReportTarget implements catalog.proto.
func (s grpcServer) CheckReportTarget(ctx context.Context, req *catalogv1.CheckReportTargetRequest) (*catalogv1.CheckReportTargetResponse, error) {
	project, err := uuid.Parse(req.GetProjectId())
	var version *uuid.UUID
	if err == nil && req.GetVersionId() != "" {
		var v uuid.UUID
		v, err = uuid.Parse(req.GetVersionId())
		version = &v
	}
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "bad id")
	}
	var found bool
	if err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM projects p WHERE p.id = $1 AND p.visibility IN ('public', 'unlisted')
		AND ($2::uuid IS NULL OR EXISTS (SELECT 1 FROM versions v WHERE v.id = $2 AND v.project_id = p.id AND v.status = 'published')))`,
		project, version).Scan(&found); err != nil {
		slog.ErrorContext(ctx, "check report target", "error", err)
		return nil, status.Error(codes.Internal, "check failed")
	}
	if !found {
		return nil, status.Error(codes.NotFound, "no such target")
	}
	return &catalogv1.CheckReportTargetResponse{}, nil
}

// searchDocument reads a public project and what its published versions support.
// compat keeps game version and loader of one version together, so a filter on
// both cannot be satisfied by two different versions.
const searchDocument = `
WITH v AS (SELECT id, side FROM versions WHERE project_id = $1 AND status = 'published')
SELECT slug, type, title, summary, body_md, coalesce(icon_blob, ''), downloads, extract(epoch FROM updated_at)::bigint,
	ARRAY(SELECT DISTINCT game_version FROM version_game_versions JOIN v ON v.id = version_id ORDER BY 1),
	ARRAY(SELECT DISTINCT loader FROM version_loaders JOIN v ON v.id = version_id ORDER BY 1),
	ARRAY(SELECT DISTINCT s FROM v, unnest(CASE v.side WHEN 'both' THEN ARRAY['both','client','server'] ELSE ARRAY[v.side] END) s ORDER BY 1),
	ARRAY(SELECT DISTINCT g.game_version || '|' || l.loader FROM v
		JOIN version_game_versions g ON g.version_id = v.id JOIN version_loaders l ON l.version_id = v.id ORDER BY 1),
	ARRAY(SELECT tag_id FROM project_tags t WHERE t.project_id = $1 AND kind = 'category' ORDER BY NOT featured, tag_id),
	ARRAY(SELECT DISTINCT d.target_project_id::text FROM version_dependencies d JOIN v ON v.id = d.version_id
		WHERE d.kind <> 'incompatible' ORDER BY 1)
FROM projects WHERE id = $1 AND ` + listed

// GetSearchDocument implements catalog.proto.
func (s grpcServer) GetSearchDocument(ctx context.Context, req *catalogv1.GetSearchDocumentRequest) (*catalogv1.SearchDocument, error) {
	id, err := uuid.Parse(req.GetProjectId())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "bad id")
	}
	d := &catalogv1.SearchDocument{Id: id.String()}
	switch err := s.pool.QueryRow(ctx, searchDocument, id).Scan(&d.Slug, &d.Type, &d.Title, &d.Summary, &d.BodyMd, &d.Icon,
		&d.Downloads, &d.UpdatedAtUnix, &d.GameVersions, &d.Loaders, &d.Sides, &d.Compat, &d.Categories, &d.DependsOn); {
	case isNoRows(err):
		return nil, status.Error(codes.NotFound, "no such public project")
	case err != nil:
		slog.ErrorContext(ctx, "search document", "error", err)
		return nil, status.Error(codes.Internal, "read failed")
	}
	return d, nil
}

// ListPublicProjects implements catalog.proto.
func (s grpcServer) ListPublicProjects(ctx context.Context, req *catalogv1.ListPublicProjectsRequest) (*catalogv1.ListPublicProjectsResponse, error) {
	after := uuid.Nil
	if a := req.GetAfter(); a != "" {
		var err error
		if after, err = uuid.Parse(a); err != nil {
			return nil, status.Error(codes.InvalidArgument, "bad id")
		}
	}
	limit := min(max(req.GetLimit(), 1), 500)
	rows, _ := s.pool.Query(ctx, "SELECT id::text FROM projects WHERE "+listed+" AND id > $1 ORDER BY id LIMIT $2", after, limit)
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		slog.ErrorContext(ctx, "list public projects", "error", err)
		return nil, status.Error(codes.Internal, "read failed")
	}
	return &catalogv1.ListPublicProjectsResponse{Ids: ids}, nil
}

// GetProjectAccess implements catalog.proto.
func (s grpcServer) GetProjectAccess(ctx context.Context, req *catalogv1.GetProjectAccessRequest) (*catalogv1.ProjectAccess, error) {
	// An id left empty asks nothing about a user or version.
	optional := func(v string) (uuid.UUID, error) {
		if v == "" {
			return uuid.Nil, nil
		}
		return uuid.Parse(v)
	}
	project, err := uuid.Parse(req.GetProjectId())
	user, userErr := optional(req.GetUserId())
	version, versionErr := optional(req.GetVersionId())
	if errors.Join(err, userErr, versionErr) != nil {
		return nil, status.Error(codes.InvalidArgument, "bad id")
	}
	out := &catalogv1.ProjectAccess{}
	err = s.pool.QueryRow(ctx, `SELECT slug, title, visibility,
			coalesce((SELECT role FROM project_team WHERE project_id = p.id AND user_id = $2), ''),
			coalesce((SELECT version_number FROM versions WHERE id = $3 AND project_id = p.id), ''),
			ARRAY(SELECT user_id::text FROM project_team WHERE project_id = p.id ORDER BY user_id)
		FROM projects p WHERE id = $1`, project, user, version).
		Scan(&out.Slug, &out.Title, &out.Visibility, &out.Role, &out.VersionNumber, &out.MemberIds)
	switch {
	case isNoRows(err) || (err == nil && version != uuid.Nil && out.VersionNumber == ""):
		return nil, status.Error(codes.NotFound, "no such project or version")
	case err != nil:
		slog.ErrorContext(ctx, "project access", "error", err)
		return nil, status.Error(codes.Internal, "read failed")
	}
	return out, nil
}

// ListDownloaders implements catalog.proto.
func (s grpcServer) ListDownloaders(ctx context.Context, req *catalogv1.ListDownloadersRequest) (*catalogv1.ListDownloadersResponse, error) {
	version, err := uuid.Parse(req.GetVersionId())
	after := uuid.Nil
	if a := req.GetAfter(); err == nil && a != "" {
		after, err = uuid.Parse(a)
	}
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "bad id")
	}
	rows, _ := s.pool.Query(ctx, "SELECT user_id::text FROM version_downloads WHERE version_id = $1 AND user_id > $2 ORDER BY user_id LIMIT $3",
		version, after, min(max(req.GetLimit(), 1), 500))
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		slog.ErrorContext(ctx, "list downloaders", "error", err)
		return nil, status.Error(codes.Internal, "read failed")
	}
	return &catalogv1.ListDownloadersResponse{UserIds: ids}, nil
}

// ListShares implements catalog.proto.
func (s grpcServer) ListShares(ctx context.Context, req *catalogv1.ListSharesRequest) (*catalogv1.ListSharesResponse, error) {
	if len(req.GetProjectIds()) > 1000 {
		return nil, status.Error(codes.InvalidArgument, "too many projects")
	}
	ids := make([]uuid.UUID, len(req.GetProjectIds()))
	for i, raw := range req.GetProjectIds() {
		var err error
		if ids[i], err = uuid.Parse(raw); err != nil {
			return nil, status.Error(codes.InvalidArgument, "bad id")
		}
	}
	rows, _ := s.pool.Query(ctx, `SELECT project_id::text, user_id::text, share_bps FROM project_members
		WHERE project_id = ANY($1) AND accepted AND share_bps > 0
		AND NOT EXISTS (SELECT 1 FROM projects WHERE id = project_id AND visibility = 'hidden' AND deleted_at IS NULL) ORDER BY project_id, user_id`, ids)
	out := &catalogv1.ListSharesResponse{}
	var project, user string
	var bps int32
	_, err := pgx.ForEachRow(rows, []any{&project, &user, &bps}, func() error {
		if n := len(out.Projects); n == 0 || out.Projects[n-1].ProjectId != project {
			out.Projects = append(out.Projects, &catalogv1.ProjectShares{ProjectId: project})
		}
		last := out.Projects[len(out.Projects)-1]
		last.Shares = append(last.Shares, &catalogv1.Share{UserId: user, ShareBps: bps})
		return nil
	})
	if err != nil {
		slog.ErrorContext(ctx, "list shares", "error", err)
		return nil, status.Error(codes.Internal, "read failed")
	}
	return out, nil
}
