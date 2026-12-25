// Command notification owns preferences and deliveries: the inbox of the site,
// and the hand-over to Novu for email.
package main

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats.go/jetstream"
	"google.golang.org/grpc"

	catalogv1 "github.com/UnknowUser0/modkitsu/api/proto/catalog/v1"
	communityv1 "github.com/UnknowUser0/modkitsu/api/proto/community/v1"
	"github.com/UnknowUser0/modkitsu/platform/auth"
	"github.com/UnknowUser0/modkitsu/platform/event"
	"github.com/UnknowUser0/modkitsu/platform/mtls"
	"github.com/UnknowUser0/modkitsu/platform/service"
)

//go:embed migrations/*.sql
var migrations embed.FS

// Events. catalog publishes the first two, moderation the third, community the
// fourth; revenue will publish the last.
const (
	versionPublished = "catalog.version.published.v1"
	versionBlocked   = "catalog.version.blocked.v1"
	decisionMade     = "moderation.decision.made.v1"
	commentCreated   = "community.comment.created.v1"
	periodSettled    = "revenue.period.settled.v1"
)

type settings struct {
	auth.Env
	CatalogAddr, CommunityAddr string
	WebURL                     string // base of the links in messages
	// Novu is optional: without it there is the inbox and no email.
	NovuURL, NovuKey string
	RetryDelay       time.Duration // before the second attempt; 0 for the default
}

func main() {
	var s settings
	// The migrate command needs only the database.
	if len(os.Args) > 1 && (os.Args[1] == "serve" || os.Args[1] == "setup-novu") {
		var err error
		if s, err = loadSettings(); err != nil {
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

func loadSettings() (settings, error) {
	env, err := auth.LoadEnv()
	s := settings{Env: env,
		CatalogAddr: os.Getenv("CATALOG_ADDR"), CommunityAddr: os.Getenv("COMMUNITY_ADDR"),
		WebURL:  strings.TrimSuffix(os.Getenv("WEB_URL"), "/"),
		NovuURL: strings.TrimSuffix(os.Getenv("NOVU_URL"), "/"), NovuKey: os.Getenv("NOVU_API_KEY"),
	}
	errs := []error{err}
	for name, v := range map[string]string{"CATALOG_ADDR": s.CatalogAddr, "COMMUNITY_ADDR": s.CommunityAddr} {
		if v == "" {
			errs = append(errs, fmt.Errorf("%s is required", name))
		}
	}
	for name, v := range map[string]string{"WEB_URL": s.WebURL, "NOVU_URL": s.NovuURL} {
		if u, err := url.Parse(v); (v != "" || name == "WEB_URL") && (err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https")) {
			errs = append(errs, fmt.Errorf("%s must be an http(s) URL", name))
		}
	}
	return s, errors.Join(errs...)
}

// dial does not wait for the service to be reachable.
func dial(addr string) (grpc.ClientConnInterface, error) {
	creds, err := mtls.Client(addr)
	if err != nil {
		return nil, fmt.Errorf("client of %s: %w", addr, err)
	}
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(creds))
	if err != nil {
		return nil, fmt.Errorf("client of %s: %w", addr, err)
	}
	return conn, nil
}

func newService(s settings) (service.Service, error) {
	m, err := s.Middleware("notification")
	if err != nil {
		return service.Service{}, err
	}
	var novu *novuClient
	// Both or neither: a key is useless without an address, and the reverse.
	if s.NovuURL != "" && s.NovuKey != "" {
		novu = &novuClient{url: s.NovuURL, key: s.NovuKey}
	}
	n := &notifier{webURL: s.WebURL, novu: novu, retryDelay: s.RetryDelay}
	if s.CatalogAddr != "" {
		catalog, err := dial(s.CatalogAddr)
		if err != nil {
			return service.Service{}, err
		}
		community, err := dial(s.CommunityAddr)
		if err != nil {
			return service.Service{}, err
		}
		n.catalog, n.community = catalogv1.NewCatalogServiceClient(catalog), communityv1.NewCommunityServiceClient(community)
	}
	return service.Service{
		Name:       "notification",
		Migrations: migrations,
		Consumes: map[string]event.Handler{
			versionPublished: n.onPublished, versionBlocked: n.onBlocked, decisionMade: n.onDecision,
			commentCreated: n.onComment, periodSettled: n.onSettled, event.UserDeleted: event.Erase(n.eraseUser),
		},
		// A popular project has many followers to page through.
		HandlerTimeout: 2 * time.Minute,
		Routes: func(mux *http.ServeMux, pool *pgxpool.Pool) {
			n.pool = pool // Routes runs before any event is consumed.
			(&api{pool: pool}).register(mux, m)
		},
		Background: func(ctx context.Context, pool *pgxpool.Pool, _ jetstream.JetStream) { n.send(ctx, pool) },
		Commands: map[string]func(context.Context, *pgxpool.Pool, []string) error{
			// "notification setup-novu email [in_app]" creates the workflows in Novu.
			"setup-novu": func(ctx context.Context, _ *pgxpool.Pool, args []string) error {
				if novu == nil {
					return errors.New("NOVU_URL and NOVU_API_KEY are required")
				}
				return novu.setup(ctx, args)
			},
		},
	}, nil
}
