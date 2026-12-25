package main

import (
	"context"
	"log/slog"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	communityv1 "github.com/UnknowUser0/modkitsu/api/proto/community/v1"
)

type grpcServer struct {
	communityv1.UnimplementedCommunityServiceServer
	pool *pgxpool.Pool
}

// ListFollowers implements community.proto.
func (s grpcServer) ListFollowers(ctx context.Context, req *communityv1.ListFollowersRequest) (*communityv1.ListFollowersResponse, error) {
	project, err := uuid.Parse(req.GetProjectId())
	after := uuid.Nil
	if a := req.GetAfter(); err == nil && a != "" {
		after, err = uuid.Parse(a)
	}
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "bad id")
	}
	rows, _ := s.pool.Query(ctx, "SELECT user_id::text FROM follows WHERE project_id = $1 AND user_id > $2 ORDER BY user_id LIMIT $3",
		project, after, min(max(req.GetLimit(), 1), 500))
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		slog.ErrorContext(ctx, "list followers", "error", err)
		return nil, status.Error(codes.Internal, "read failed")
	}
	return &communityv1.ListFollowersResponse{UserIds: ids}, nil
}
