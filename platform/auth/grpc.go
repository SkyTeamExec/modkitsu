package auth

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	identityv1 "github.com/UnknowUser0/modkitsu/api/proto/identity/v1"
	"github.com/UnknowUser0/modkitsu/platform/mtls"
)

const introspectTimeout = 2 * time.Second

// Client introspects through identity over gRPC.
type Client struct {
	conn *grpc.ClientConn
	rpc  identityv1.IdentityServiceClient
}

// Dial does not wait for identity to be reachable.
func Dial(addr string) (*Client, error) {
	creds, err := mtls.Client(addr)
	if err != nil {
		return nil, fmt.Errorf("identity client: %w", err)
	}
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(creds))
	if err != nil {
		return nil, fmt.Errorf("identity client: %w", err)
	}
	return &Client{conn, identityv1.NewIdentityServiceClient(conn)}, nil
}

// Close releases the connection.
func (c *Client) Close() error { return c.conn.Close() }

// Introspect implements Introspector. It fails closed.
func (c *Client) Introspect(ctx context.Context, cred Credential) (Principal, error) {
	ctx, cancel := context.WithTimeout(ctx, introspectTimeout)
	defer cancel()
	req := &identityv1.IntrospectRequest{Credential: &identityv1.IntrospectRequest_Session{Session: cred.Session}}
	if cred.Token != "" {
		req.Credential = &identityv1.IntrospectRequest_Token{Token: cred.Token}
	}
	res, err := c.rpc.Introspect(ctx, req)
	switch status.Code(err) {
	case codes.OK:
	case codes.Unauthenticated:
		return Principal{}, ErrUnauthenticated
	case codes.FailedPrecondition:
		return Principal{MFAPending: true}, nil
	default:
		return Principal{}, fmt.Errorf("introspect: %w", err)
	}
	id, err := uuid.Parse(res.UserId)
	if err != nil {
		return Principal{}, fmt.Errorf("introspect: bad user id: %w", err)
	}
	return Principal{UserID: id, Username: res.Username, Role: Role(res.Role), Scopes: res.Scopes,
		MFA: res.Mfa, Token: cred.Token != "", CSRF: res.CsrfToken}, nil
}

// RegisterServer serves in over gRPC.
func RegisterServer(s *grpc.Server, in Introspector) {
	identityv1.RegisterIdentityServiceServer(s, NewServer(in))
}

// NewServer answers Introspect alone; identity adds the rest.
func NewServer(in Introspector) identityv1.IdentityServiceServer { return server{in: in} }

type server struct {
	identityv1.UnimplementedIdentityServiceServer
	in Introspector
}

func (s server) Introspect(ctx context.Context, req *identityv1.IntrospectRequest) (*identityv1.IntrospectResponse, error) {
	cred := Credential{Session: req.GetSession(), Token: req.GetToken()}
	if cred == (Credential{}) {
		return nil, status.Error(codes.Unauthenticated, "no credential")
	}
	p, err := s.in.Introspect(ctx, cred)
	switch {
	case errors.Is(err, ErrUnauthenticated):
		return nil, status.Error(codes.Unauthenticated, "unauthenticated")
	case err != nil:
		slog.ErrorContext(ctx, "introspect", "error", err)
		return nil, status.Error(codes.Internal, "introspection failed")
	case p.MFAPending:
		return nil, status.Error(codes.FailedPrecondition, "two-factor authentication required")
	}
	return &identityv1.IntrospectResponse{UserId: p.UserID.String(), Username: p.Username, Role: string(p.Role),
		Scopes: p.Scopes, Mfa: p.MFA, CsrfToken: p.CSRF}, nil
}

// hash keeps tokens out of Redis keys.
func hash(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:16])
}
