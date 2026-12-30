// Command fleet is the control plane of the server platform: listings, plans and,
// later, nodes and their Minecraft servers. The machines stay their owners'.
package main

import (
	"cmp"
	"context"
	"embed"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/UnknowUser0/modkitsu/platform/auth"
	"github.com/UnknowUser0/modkitsu/platform/event"
	"github.com/UnknowUser0/modkitsu/platform/service"
)

//go:embed migrations/*.sql
var migrations embed.FS

type settings struct {
	auth.Env
	LookupTXT  func(ctx context.Context, name string) ([]string, error) // nil: DNS
	Dialable   func(netip.Addr) bool                                    // nil: public addresses only
	VerifyRate int                                                      // per address and minute, 0 for the default
	PublicURL  string                                                   // of the site, as agents reach it
	Sources    Sources                                                  // zero: the real ones
	AgentDir   string                                                   // the agent builds that are handed out
}

func main() {
	var s settings
	// The migrate command needs only the database.
	if len(os.Args) > 1 && os.Args[1] == "serve" {
		var err error
		s.PublicURL = os.Getenv("PUBLIC_URL")
		if s.Env, err = auth.LoadEnv(); err != nil {
			slog.Error("exit", "error", err)
			os.Exit(1)
		}
	}
	def, err := newService(s)
	if err != nil {
		slog.Error("exit", "error", err)
		os.Exit(1)
	}
	service.Main(def)
}

func newService(s settings) (service.Service, error) {
	m, err := s.Middleware("fleet")
	if err != nil {
		return service.Service{}, err
	}
	if s.LookupTXT == nil {
		s.LookupTXT = net.DefaultResolver.LookupTXT
	}
	if s.Dialable == nil {
		s.Dialable = public
	}
	if s.VerifyRate == 0 {
		s.VerifyRate = 10
	}
	if s.PublicURL == "" {
		s.PublicURL = "https://modkitsu.com"
	}
	if s.Sources == (Sources{}) {
		s.Sources = upstream
	}
	return service.Service{
		Name:       "fleet",
		Migrations: migrations,
		Consumes:   map[string]event.Handler{event.UserDeleted: event.Erase(eraseUser)},
		Routes: func(mux *http.ServeMux, pool *pgxpool.Pool) {
			(&api{pool: pool, lookupTXT: s.LookupTXT, dialable: s.Dialable, verifyRate: s.VerifyRate,
				publicURL: strings.TrimSuffix(s.PublicURL, "/"), hub: newHub(), catalogue: newCatalogue(s.Sources), agentDir: cmp.Or(s.AgentDir, "/agent")}).register(mux, m)
		},
	}, nil
}

// eraseUser removes what a deleted account listed and was given.
func eraseUser(ctx context.Context, tx pgx.Tx, user uuid.UUID) error {
	for _, query := range []string{
		"DELETE FROM listings WHERE owner_id = $1",
		"DELETE FROM members WHERE user_id = $1",
		"UPDATE members SET invited_by = NULL WHERE invited_by = $1",
		"DELETE FROM servers WHERE owner_id = $1",
		// A connected node is told at its next heartbeat.
		"DELETE FROM nodes WHERE owner_id = $1",
		"DELETE FROM enrollments WHERE owner_id = $1",
		"UPDATE commands SET actor_id = NULL WHERE actor_id = $1",
		"DELETE FROM user_plans WHERE user_id = $1",
		"UPDATE user_plans SET given_by = NULL WHERE given_by = $1",
	} {
		if _, err := tx.Exec(ctx, query, user); err != nil {
			return err
		}
	}
	return nil
}
