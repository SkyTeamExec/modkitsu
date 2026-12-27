package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"

	identityv1 "github.com/UnknowUser0/modkitsu/api/proto/identity/v1"
)

func TestGetUserByDiscordID(t *testing.T) {
	a := start(t)
	id := a.login(t, "discord", "carol").s(t, "id")
	var discordID string
	if err := a.pool.QueryRow(t.Context(), "SELECT provider_user_id FROM oauth_accounts WHERE user_id = $1", id).Scan(&discordID); err != nil {
		t.Fatal(err)
	}
	// The fake provider's ids are not numbers; Discord's are.
	if _, err := a.pool.Exec(t.Context(), "UPDATE oauth_accounts SET provider_user_id = '4242' WHERE provider_user_id = $1", discordID); err != nil {
		t.Fatal(err)
	}
	as := func(name string) context.Context {
		cert := &x509.Certificate{DNSNames: []string{name}}
		return peer.NewContext(t.Context(), &peer.Peer{AuthInfo: credentials.TLSInfo{State: tls.ConnectionState{PeerCertificates: []*x509.Certificate{cert}}}})
	}
	s := grpcServer{pool: a.pool}
	ask := func(ctx context.Context, discord string) (*identityv1.GetUserByDiscordIDResponse, error) {
		return s.GetUserByDiscordID(ctx, &identityv1.GetUserByDiscordIDRequest{DiscordId: discord})
	}

	got, err := ask(as("botkitsu"), "4242")
	if err != nil || got.UserId != id || got.Username == "" {
		t.Fatal("linked:", got, err)
	}
	if got, err := ask(as("botkitsu"), "1"); err != nil || got.UserId != "" || got.Username != "" {
		t.Error("not linked:", got, err)
	}
	for _, bad := range []string{"", "x", "1 OR 1=1", "123456789012345678901"} {
		if _, err := ask(as("botkitsu"), bad); status.Code(err) != codes.InvalidArgument {
			t.Errorf("%q: %v", bad, err)
		}
	}
	for _, other := range []context.Context{as("notification"), t.Context()} {
		if _, err := ask(other, "4242"); status.Code(err) != codes.PermissionDenied {
			t.Error("another caller:", err)
		}
	}
	if _, err := a.pool.Exec(t.Context(), "UPDATE users SET deleted_at = now() WHERE id = $1", id); err != nil {
		t.Fatal(err)
	}
	if got, err := ask(as("botkitsu"), "4242"); err != nil || got.UserId != "" {
		t.Error("deleted:", got, err)
	}
}
