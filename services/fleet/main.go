// Command fleet is the control plane of the server platform: listings, plans and,
// later, nodes and their Minecraft servers. The machines stay their owners'.
package main

import (
	"cmp"
	"context"
	"crypto/x509"
	"embed"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats.go/jetstream"
	"google.golang.org/grpc"

	"github.com/UnknowUser0/modkitsu/agent/update"
	identityv1 "github.com/UnknowUser0/modkitsu/api/proto/identity/v1"
	"github.com/UnknowUser0/modkitsu/platform/auth"
	"github.com/UnknowUser0/modkitsu/platform/event"
	"github.com/UnknowUser0/modkitsu/platform/mtls"
	"github.com/UnknowUser0/modkitsu/platform/service"
)

//go:embed migrations/*.sql
var migrations embed.FS

type settings struct {
	auth.Env
	LookupTXT  func(ctx context.Context, name string) ([]string, error) // nil: DNS
	Dialable   func(netip.Addr) bool                                    // nil: public addresses only
	HookRoots  *x509.CertPool                                           // for webhooks; nil: the system's
	HookHosts  []string                                                 // that webhooks may go to; nil: Discord and Slack
	VerifyRate int                                                      // per address and minute, 0 for the default
	PublicURL  string                                                   // of the site, as agents reach it
	Sources    Sources                                                  // zero: the real ones
	CatalogURL string                                                   // of the service; empty: through PublicURL
	SearchURL  string                                                   // likewise
	AgentDir   string                                                   // the agent builds that are handed out
	PayPal     *paypal                                                  // nil: plans cannot be paid for here
	// OfflineAfter is how long a node is silent before its owner is told; 0 for five minutes.
	OfflineAfter time.Duration
	// StatusParts are the other parts of the site, name to address, for the uptime on the status page.
	StatusParts map[string]string
	StatusEvery time.Duration // between two checks; 0 for a minute
}

// statusParts reads STATUS_PARTS: "catalog=http://catalog:8080,search=...".
func statusParts(list string) map[string]string {
	parts := map[string]string{}
	for entry := range strings.SplitSeq(list, ",") {
		if name, url, ok := strings.Cut(strings.TrimSpace(entry), "="); ok {
			parts[name] = url
		}
	}
	return parts
}

func main() {
	var s settings
	// The migrate command needs only the database.
	if len(os.Args) > 1 && os.Args[1] == "serve" {
		var err error
		s.PublicURL, s.CatalogURL, s.SearchURL = os.Getenv("PUBLIC_URL"), os.Getenv("CATALOG_URL"), os.Getenv("SEARCH_URL")
		s.StatusParts = statusParts(os.Getenv("STATUS_PARTS"))
		if s.PayPal, err = paypalFromEnv(); err != nil {
			slog.Error("exit", "error", err)
			os.Exit(1)
		}
		if s.PayPal == nil {
			slog.Warn("plans cannot be paid for: PAYPAL_CLIENT_ID, PAYPAL_CLIENT_SECRET and PAYPAL_WEBHOOK_ID are not set")
		}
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
	if s.HookHosts == nil {
		s.HookHosts = []string{"discord.com", "discordapp.com", "hooks.slack.com"}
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
	site := strings.TrimSuffix(s.PublicURL, "/")
	a := &api{content: contentAPI{catalog: cmp.Or(s.CatalogURL, site), search: cmp.Or(s.SearchURL, site), site: site, http: &http.Client{Timeout: 20 * time.Second}},
		lookupTXT: s.LookupTXT, dialable: s.Dialable, hooks: hookClient(s.Dialable, s.HookRoots), hookHosts: s.HookHosts, verifyRate: s.VerifyRate,
		publicURL: site, hub: newHub(), metrics: newMetrics(), catalogue: newCatalogue(s.Sources),
		agentDir: cmp.Or(s.AgentDir, "/agent"), offlineAfter: cmp.Or(s.OfflineAfter, 5*time.Minute), paypal: s.PayPal,
		statusParts: s.StatusParts, statusEvery: cmp.Or(s.StatusEvery, time.Minute)}
	a.offered = sync.OnceValue(func() bool { // the files are those of the image
		release, err := update.Available(a.agentDir)
		return err == nil && release != nil
	})
	// Dialling does not wait for identity to be reachable. The migrate command has no address to dial.
	if s.IdentityAddr != "" {
		creds, err := mtls.Client(s.IdentityAddr)
		if err != nil {
			return service.Service{}, fmt.Errorf("client of identity: %w", err)
		}
		conn, err := grpc.NewClient(s.IdentityAddr, grpc.WithTransportCredentials(creds))
		if err != nil {
			return service.Service{}, fmt.Errorf("client of identity: %w", err)
		}
		a.identity = identityv1.NewIdentityServiceClient(conn)
	}
	if a.paypal != nil {
		a.paypal.http = &http.Client{Timeout: 20 * time.Second}
	}
	return service.Service{
		Name:       "fleet",
		Migrations: migrations,
		Publishes:  []string{alertRaised},
		Consumes:   map[string]event.Handler{event.UserDeleted: event.Erase(eraseUser)},
		Routes: func(mux *http.ServeMux, pool *pgxpool.Pool) {
			a.pool = pool // Routes runs before Background and before any event.
			a.register(mux, m)
		},
		Background: func(ctx context.Context, _ *pgxpool.Pool, _ jetstream.JetStream) {
			go a.measure(ctx)
			a.watch(ctx)
		},
	}, nil
}

// eraseUser removes what a deleted account listed and was given.
func eraseUser(ctx context.Context, tx pgx.Tx, user uuid.UUID) error {
	for _, query := range []string{
		"DELETE FROM listings WHERE owner_id = $1",
		"DELETE FROM members WHERE user_id = $1",
		"DELETE FROM join_requests WHERE user_id = $1",
		"DELETE FROM webhooks WHERE user_id = $1",
		"UPDATE members SET invited_by = NULL WHERE invited_by = $1",
		"DELETE FROM servers WHERE owner_id = $1",
		// A connected node is told at its next heartbeat.
		"DELETE FROM nodes WHERE owner_id = $1",
		"DELETE FROM enrollments WHERE owner_id = $1",
		"UPDATE commands SET actor_id = NULL WHERE actor_id = $1",
		"DELETE FROM user_plans WHERE user_id = $1",
		"UPDATE user_plans SET given_by = NULL WHERE given_by = $1",
		// Open invoices go; paid ones stay in the books without the name.
		"UPDATE invoices SET user_id = NULL, status = CASE status WHEN 'open' THEN 'void' ELSE status END WHERE user_id = $1",
		"UPDATE plan_payments SET user_id = NULL WHERE user_id = $1",
	} {
		if _, err := tx.Exec(ctx, query, user); err != nil {
			return err
		}
	}
	return nil
}
