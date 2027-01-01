package svctest

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"google.golang.org/grpc"

	identityv1 "github.com/UnknowUser0/modkitsu/api/proto/identity/v1"
	"github.com/UnknowUser0/modkitsu/platform/auth"
)

// Caller is a signed-in user as the fake identity service reports it.
type Caller struct {
	ID     uuid.UUID
	Role   auth.Role // effective role
	Token  bool      // authenticate with an API token instead of a session
	Scopes []string  // of the token
	MFA    bool      // the session passed two-factor authentication
}

// NewCaller returns a session caller with a fresh user id.
func NewCaller(role auth.Role) Caller {
	c := Caller{ID: uuid.New(), Role: role}
	roles.Store(c.ID.String(), string(role))
	return c
}

// roles is what the fake identity has stored about every caller.
var roles sync.Map

const csrf = "test-csrf"

type fakeIdentity struct{}

// Introspect reads the principal out of the credential: "role.uuid[.scopes]", or "role.uuid[.mfa]" for a session.
func (fakeIdentity) Introspect(_ context.Context, c auth.Credential) (auth.Principal, error) {
	parts := strings.Split(c.Session+c.Token, ".")
	if len(parts) < 2 {
		return auth.Principal{}, auth.ErrUnauthenticated
	}
	id, err := uuid.Parse(parts[1])
	if err != nil {
		return auth.Principal{}, auth.ErrUnauthenticated
	}
	p := auth.Principal{UserID: id, Role: auth.Role(parts[0]), CSRF: csrf}
	if c.Session != "" {
		p.MFA = len(parts) > 2
	} else if len(parts) > 2 {
		p.Scopes = strings.Split(parts[2], ",")
	}
	return p, nil
}

// Identity serves a fake identity gRPC service and returns its address.
func Identity(t *testing.T) string {
	t.Helper()
	return GRPC(t, func(s *grpc.Server) {
		identityv1.RegisterIdentityServiceServer(s, addresses{auth.NewServer(fakeIdentity{})})
	})
}

// NoEmail is a person without an address; everybody else has <id>@example.test.
var NoEmail = uuid.MustParse("00000000-0000-4000-8000-000000000001")

type addresses struct {
	identityv1.IdentityServiceServer
}

func (addresses) GetEmail(_ context.Context, r *identityv1.GetEmailRequest) (*identityv1.GetEmailResponse, error) {
	if r.UserId == NoEmail.String() {
		return &identityv1.GetEmailResponse{}, nil
	}
	return &identityv1.GetEmailResponse{Email: r.UserId + "@example.test"}, nil
}

// GetRole answers with the role a caller was made with.
func (addresses) GetRole(_ context.Context, r *identityv1.GetRoleRequest) (*identityv1.GetRoleResponse, error) {
	role, _ := roles.Load(r.UserId)
	s, _ := role.(string)
	return &identityv1.GetRoleResponse{Role: s}, nil
}

// GetModrinthID links everybody but NoEmail, whose only account is elsewhere.
func (addresses) GetModrinthID(_ context.Context, r *identityv1.GetModrinthIDRequest) (*identityv1.GetModrinthIDResponse, error) {
	if r.UserId == NoEmail.String() {
		return &identityv1.GetModrinthIDResponse{}, nil
	}
	return &identityv1.GetModrinthIDResponse{ModrinthId: r.UserId}, nil
}

// GRPC serves the registered services on a local port and returns its address.
func GRPC(t *testing.T, register func(*grpc.Server)) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := grpc.NewServer()
	register(s)
	go func() { _ = s.Serve(ln) }()
	t.Cleanup(s.Stop)
	return ln.Addr().String()
}

// Response is an HTTP response with its JSON body decoded if it is an object.
type Response struct {
	Status int
	Header http.Header
	Raw    string
	Body   map[string]any
}

// S returns a string field of the body.
func (r Response) S(k string) string { v, _ := r.Body[k].(string); return v }

var noRedirect = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

// Do calls a service as c, or anonymously for nil. header is name, value pairs.
// Redirects are not followed.
func Do(t *testing.T, c *Caller, method, url, body string, header ...string) Response {
	t.Helper()
	req, err := http.NewRequest(method, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if c != nil {
		credential := string(c.Role) + "." + c.ID.String()
		if c.Token {
			req.Header.Set("Authorization", "Bearer "+credential+"."+strings.Join(c.Scopes, ","))
		} else {
			if c.MFA {
				credential += ".mfa"
			}
			req.AddCookie(&http.Cookie{Name: auth.SessionCookie, Value: credential})
			req.Header.Set(auth.CSRFHeader, csrf)
		}
	}
	for h := range slices.Chunk(header, 2) {
		req.Header.Set(h[0], h[1])
	}
	res, err := noRedirect.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	b, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	r := Response{Status: res.StatusCode, Header: res.Header, Raw: string(b)}
	_ = json.Unmarshal(b, &r.Body)
	return r
}

// Want is Do that fails the test unless the status and problem code match.
func Want(t *testing.T, c *Caller, method, url, body string, status int, code string, header ...string) Response {
	t.Helper()
	r := Do(t, c, method, url, body, header...)
	if r.Status != status || (code != "" && r.S("code") != code) {
		t.Fatalf("%s %s = %d %s, want %d %s", method, url, r.Status, r.Raw, status, code)
	}
	return r
}
