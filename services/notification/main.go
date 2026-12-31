// Command notification owns preferences and deliveries: the inbox of the site,
// and the hand-over to Novu for email.
package main

import (
	"cmp"
	"context"
	"embed"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats.go/jetstream"
	"google.golang.org/grpc"

	catalogv1 "github.com/UnknowUser0/modkitsu/api/proto/catalog/v1"
	communityv1 "github.com/UnknowUser0/modkitsu/api/proto/community/v1"
	identityv1 "github.com/UnknowUser0/modkitsu/api/proto/identity/v1"
	"github.com/UnknowUser0/modkitsu/platform/auth"
	"github.com/UnknowUser0/modkitsu/platform/event"
	"github.com/UnknowUser0/modkitsu/platform/mtls"
	"github.com/UnknowUser0/modkitsu/platform/service"
)

//go:embed migrations/*.sql
var migrations embed.FS

// Events. catalog publishes the first three, moderation the next two, community the
// sixth, revenue the next two, fleet the last.
const (
	versionPublished = "catalog.version.published.v1"
	versionBlocked   = "catalog.version.blocked.v1"
	projectChanged   = "catalog.project.changed.v1"
	decisionMade     = "moderation.decision.made.v1"
	queueChanged     = "moderation.queue.changed.v1"
	commentCreated   = "community.comment.created.v1"
	periodSettled    = "revenue.period.settled.v1"
	payoutDecided    = "revenue.payout.decided.v1"
	alertRaised      = "fleet.alert.raised.v1"
)

type settings struct {
	auth.Env
	CatalogAddr, CommunityAddr string
	WebURL                     string // base of the links in messages
	// Novu is optional: without it there is the inbox and no email.
	NovuURL, NovuKey string
	// Without a key: the account to get it with, and Novu is then set up from here.
	NovuAccount, NovuPassword string
	Mail                      mailServer
	RetryDelay                time.Duration // before the second attempt; 0 for the default
	// WebTransport is optional: the UDP address to listen on, and the https origin that reaches it.
	LiveAddr, LiveURL string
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
		LiveAddr: os.Getenv("LIVE_ADDR"), LiveURL: strings.TrimSuffix(os.Getenv("LIVE_URL"), "/"),
		NovuAccount: os.Getenv("NOVU_ACCOUNT"), NovuPassword: os.Getenv("NOVU_PASSWORD"),
		Mail: mailServer{Host: os.Getenv("SMTP_HOST"), Port: cmp.Or(os.Getenv("SMTP_PORT"), "587"),
			User: os.Getenv("SMTP_USER"), Password: os.Getenv("SMTP_PASSWORD"), From: os.Getenv("SMTP_FROM")},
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
	if u, err := url.Parse(s.LiveURL); (s.LiveURL == "") != (s.LiveAddr == "") || (s.LiveURL != "" && (err != nil || u.Scheme != "https" || u.Host == "" || u.Path != "")) {
		errs = append(errs, errors.New("LIVE_ADDR and LIVE_URL go together, and LIVE_URL is https://host:port"))
	}
	if s.Mail.Host != "" && !strings.Contains(s.Mail.From, "@") {
		errs = append(errs, errors.New("SMTP_FROM must be an email address when SMTP_HOST is set"))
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
	switch {
	case s.NovuURL == "":
	case s.NovuKey != "", s.NovuPassword != "" && s.Mail.Host != "":
		novu = &novuClient{url: s.NovuURL, key: s.NovuKey}
	default:
		slog.Warn("no email is sent: NOVU_URL needs NOVU_API_KEY, or NOVU_PASSWORD and SMTP_HOST")
	}
	news := newLive(s, m.ClientIP)
	n := &notifier{webURL: s.WebURL, novu: novu, retryDelay: s.RetryDelay}
	if novu != nil && s.Mail.Host != "" {
		n.prepare = func(ctx context.Context) error {
			if s.NovuKey == "" {
				if err := novu.signIn(ctx, s.NovuAccount, s.NovuPassword); err != nil {
					return err
				}
			}
			if err := novu.useMailServer(ctx, s.Mail); err != nil {
				return err
			}
			return novu.setup(ctx, []string{"email"})
		}
	}
	if s.CatalogAddr != "" {
		catalog, err := dial(s.CatalogAddr)
		if err != nil {
			return service.Service{}, err
		}
		community, err := dial(s.CommunityAddr)
		if err != nil {
			return service.Service{}, err
		}
		identity, err := dial(s.IdentityAddr)
		if err != nil {
			return service.Service{}, err
		}
		n.identity = identityv1.NewIdentityServiceClient(identity)
		n.catalog, n.community = catalogv1.NewCatalogServiceClient(catalog), communityv1.NewCommunityServiceClient(community)
	}
	return service.Service{
		Name:       "notification",
		Migrations: migrations,
		Consumes: map[string]event.Handler{
			versionPublished: n.onPublished, versionBlocked: n.onBlocked, decisionMade: n.onDecision,
			projectChanged: onProjectChanged, queueChanged: onQueueChanged,
			commentCreated: n.onComment, periodSettled: n.onSettled, payoutDecided: n.onPayout, alertRaised: n.onAlert, event.UserDeleted: event.Erase(n.eraseUser),
		},
		// A popular project has many followers to page through.
		HandlerTimeout: 2 * time.Minute,
		Routes: func(mux *http.ServeMux, pool *pgxpool.Pool) {
			n.pool = pool // Routes runs before any event is consumed.
			(&api{pool: pool, live: news}).register(mux, m)
		},
		Background: func(ctx context.Context, pool *pgxpool.Pool, js jetstream.JetStream) {
			var wg sync.WaitGroup
			wg.Go(func() { news.run(ctx, pool, js.Conn()) })
			n.send(ctx, pool)
			wg.Wait()
		},
		Commands: map[string]func(context.Context, *pgxpool.Pool, []string) error{
			// "notification setup-novu email [in_app]" creates the workflows in Novu.
			"setup-novu": func(ctx context.Context, _ *pgxpool.Pool, args []string) error {
				if novu == nil || s.NovuKey == "" {
					return errors.New("NOVU_URL and NOVU_API_KEY are required; with NOVU_PASSWORD it happens by itself")
				}
				return novu.setup(ctx, args)
			},
		},
	}, nil
}
