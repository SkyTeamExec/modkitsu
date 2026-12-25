package main

import (
	"context"
	"log/slog"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	catalogv1 "github.com/UnknowUser0/modkitsu/api/proto/catalog/v1"
)

type grpcServer struct {
	catalogv1.UnimplementedCatalogServiceServer
	pool *pgxpool.Pool
}

// AuthorizeUpload implements catalog.proto.
func (s grpcServer) AuthorizeUpload(ctx context.Context, req *catalogv1.AuthorizeUploadRequest) (*catalogv1.AuthorizeUploadResponse, error) {
	user, userErr := uuid.Parse(req.GetUserId())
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
