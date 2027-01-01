package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/mail"
	"regexp"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"

	identityv1 "github.com/UnknowUser0/modkitsu/api/proto/identity/v1"
	"github.com/UnknowUser0/modkitsu/platform/auth"
)

// contactSQL picks one address of the user $1: of the provider that comes first in $2.
const contactSQL = `SELECT email FROM oauth_accounts WHERE user_id = $1 AND email <> ''
	ORDER BY array_position($2::text[], provider) LIMIT 1`

// cleanEmail returns a plain address, or nothing.
func cleanEmail(s string) string {
	a, err := mail.ParseAddress(s)
	if err != nil || a.Address != s || len(s) > 254 {
		return ""
	}
	return s
}

// githubEmail asks for the primary address: the profile has only a public one, if any.
func githubEmail(ctx context.Context, userURL, token string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, userURL+"/emails", nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := providerClient.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("status %d", res.StatusCode)
	}
	var list []struct {
		Email             string
		Primary, Verified bool
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&list); err != nil {
		return "", err
	}
	for _, e := range list {
		if e.Primary && e.Verified {
			return e.Email, nil
		}
	}
	return "", nil
}

// consumers is the tenant of personal Microsoft accounts.
const consumers = "9188040d-6c67-4c5b-b112-36a304b66dad"

// microsoftEmail trusts personal accounts only: the administrator of any other tenant
// can write whatever address they like into an account. The token came straight from
// Microsoft over TLS, so its signature need not be checked.
func microsoftEmail(idToken any) string {
	raw, _ := idToken.(string)
	parts := strings.Split(raw, ".")
	if len(parts) != 3 {
		return ""
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	var claims struct{ Tid, Email string }
	if err != nil || json.Unmarshal(payload, &claims) != nil || claims.Tid != consumers {
		return ""
	}
	return claims.Email
}

type grpcServer struct {
	identityv1.IdentityServiceServer
	pool *pgxpool.Pool
}

func registerGRPC(s *grpc.Server, pool *pgxpool.Pool) {
	identityv1.RegisterIdentityServiceServer(s, grpcServer{auth.NewServer(store{pool}), pool})
}

// calledBy narrows down GRPCCallers: the others only introspect.
func calledBy(ctx context.Context, name string) bool {
	p, ok := peer.FromContext(ctx)
	if !ok {
		return false
	}
	info, ok := p.AuthInfo.(credentials.TLSInfo)
	if !ok {
		return true // plaintext, which mtls allows on loopback alone
	}
	return len(info.State.PeerCertificates) > 0 && info.State.PeerCertificates[0].VerifyHostname(name) == nil
}

func (s grpcServer) GetEmail(ctx context.Context, r *identityv1.GetEmailRequest) (*identityv1.GetEmailResponse, error) {
	if !calledBy(ctx, "notification") {
		return nil, status.Error(codes.PermissionDenied, "only for notification")
	}
	id, err := uuid.Parse(r.UserId)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "bad user id")
	}
	email, err := contact(ctx, s.pool, id)
	if err != nil {
		return nil, status.Error(codes.Internal, "lookup failed")
	}
	return &identityv1.GetEmailResponse{Email: email}, nil
}

var discordSnowflake = regexp.MustCompile(`^[0-9]{1,20}$`)

// GetUserByDiscordID tells the Discord bot whose Discord account this is. It asks
// about Discord alone, so the bot learns nothing of other providers.
func (s grpcServer) GetUserByDiscordID(ctx context.Context, r *identityv1.GetUserByDiscordIDRequest) (*identityv1.GetUserByDiscordIDResponse, error) {
	if !calledBy(ctx, "botkitsu") {
		return nil, status.Error(codes.PermissionDenied, "only for the Discord bot")
	}
	if !discordSnowflake.MatchString(r.DiscordId) {
		return nil, status.Error(codes.InvalidArgument, "bad Discord id")
	}
	out := &identityv1.GetUserByDiscordIDResponse{}
	err := s.pool.QueryRow(ctx, `SELECT u.id::text, u.username FROM oauth_accounts o JOIN users u ON u.id = o.user_id
		WHERE o.provider = 'discord' AND o.provider_user_id = $1 AND u.deleted_at IS NULL`, r.DiscordId).Scan(&out.UserId, &out.Username)
	if err != nil && !isNoRows(err) {
		return nil, status.Error(codes.Internal, "lookup failed")
	}
	return out, nil
}

// GetRole tells fleet who is an administrator.
func (s grpcServer) GetRole(ctx context.Context, r *identityv1.GetRoleRequest) (*identityv1.GetRoleResponse, error) {
	if !calledBy(ctx, "fleet") {
		return nil, status.Error(codes.PermissionDenied, "only for fleet")
	}
	id, err := uuid.Parse(r.UserId)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "bad user id")
	}
	out := &identityv1.GetRoleResponse{}
	err = s.pool.QueryRow(ctx, "SELECT role FROM users WHERE id = $1 AND deleted_at IS NULL", id).Scan(&out.Role)
	if err != nil && !isNoRows(err) {
		return nil, status.Error(codes.Internal, "lookup failed")
	}
	return out, nil
}

// GetModrinthID tells who somebody is at Modrinth, as Modrinth confirmed when they linked it.
func (s grpcServer) GetModrinthID(ctx context.Context, r *identityv1.GetModrinthIDRequest) (*identityv1.GetModrinthIDResponse, error) {
	if !calledBy(ctx, "catalog") {
		return nil, status.Error(codes.PermissionDenied, "only for catalog")
	}
	user, err := uuid.Parse(r.UserId)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "bad user id")
	}
	var id string
	err = s.pool.QueryRow(ctx, "SELECT provider_user_id FROM oauth_accounts WHERE user_id = $1 AND provider = $2", user, modrinth).Scan(&id)
	if err != nil && !isNoRows(err) {
		return nil, status.Error(codes.Internal, "lookup failed")
	}
	return &identityv1.GetModrinthIDResponse{ModrinthId: id}, nil
}

func contact(ctx context.Context, pool *pgxpool.Pool, user uuid.UUID) (string, error) {
	var email string
	err := pool.QueryRow(ctx, contactSQL, user, providerOrder).Scan(&email)
	if isNoRows(err) {
		err = nil
	}
	return email, err
}
