// Command catalog owns projects, teams, versions and the publishing rules.
package main

import (
	"cmp"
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
	"google.golang.org/grpc"

	catalogv1 "github.com/UnknowUser0/modkitsu/api/proto/catalog/v1"
	identityv1 "github.com/UnknowUser0/modkitsu/api/proto/identity/v1"
	"github.com/UnknowUser0/modkitsu/platform/auth"
	"github.com/UnknowUser0/modkitsu/platform/event"
	"github.com/UnknowUser0/modkitsu/platform/mtls"
	"github.com/UnknowUser0/modkitsu/platform/service"
	"github.com/UnknowUser0/modkitsu/platform/visitor"
)

//go:embed migrations/*.sql
var migrations embed.FS

// Events. file publishes the first two, scan the third, moderation the fourth,
// catalog the rest.
const (
	fileUploaded     = "file.upload.completed.v1"
	imageUploaded    = "file.image.uploaded.v1"
	scanCompleted    = "scan.completed.v1"
	hashUnblocked    = "scan.hash.unblocked.v1"
	decisionMade     = "moderation.decision.made.v1"
	projectChanged   = "catalog.project.changed.v1"
	projectHidden    = "catalog.project.hidden.v1"
	projectDeleted   = "catalog.project.deleted.v1"
	versionPublished = "catalog.version.published.v1"
	reviewRequested  = "catalog.review.requested.v1"
	// A version people may have downloaded has a malicious file.
	versionBlocked = "catalog.version.blocked.v1"
	// Said to analytics for every download, and heard from it for every day.
	downloadRecorded = "analytics.download.recorded.v1"
	dayClosed        = "analytics.daily.closed.v1"
	// Asks file to fetch something from Modrinth.
	fetchRequested = "catalog.fetch.requested.v1"
)

type settings struct {
	auth.Env
	PublicFilesURL string // base URL of the public bucket
	ModrinthURL    string // base URL of its API
}

func main() {
	var s settings
	// The migrate command needs only the database.
	if len(os.Args) > 1 && os.Args[1] == "serve" {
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
	s := settings{Env: env, PublicFilesURL: strings.TrimSuffix(os.Getenv("PUBLIC_FILES_URL"), "/"),
		ModrinthURL: strings.TrimSuffix(cmp.Or(os.Getenv("MODRINTH_API_URL"), "https://api.modrinth.com"), "/")}
	if u, uerr := url.Parse(s.PublicFilesURL); uerr != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		err = errors.Join(err, fmt.Errorf("PUBLIC_FILES_URL must be an http(s) URL"))
	}
	return s, err
}

func newService(s settings) (service.Service, error) {
	m, err := s.Middleware("catalog")
	if err != nil {
		return service.Service{}, err
	}
	var visitors *visitor.Hasher // nil only for migrate, which serves nothing
	if s.RedisURL != "" {
		if visitors, err = visitor.New(s.RedisURL); err != nil {
			return service.Service{}, err
		}
	}
	var identity identityv1.IdentityServiceClient
	if s.IdentityAddr != "" {
		creds, err := mtls.Client(s.IdentityAddr)
		if err != nil {
			return service.Service{}, fmt.Errorf("identity client: %w", err)
		}
		conn, err := grpc.NewClient(s.IdentityAddr, grpc.WithTransportCredentials(creds))
		if err != nil {
			return service.Service{}, fmt.Errorf("identity client: %w", err)
		}
		identity = identityv1.NewIdentityServiceClient(conn)
	}
	return service.Service{
		Name:       "catalog",
		Migrations: migrations,
		Publishes:  []string{projectChanged, projectHidden, projectDeleted, versionPublished, reviewRequested, versionBlocked, downloadRecorded, fetchRequested},
		Consumes: map[string]event.Handler{fileUploaded: attachFile, imageUploaded: attachImage,
			scanCompleted: recordScan, decisionMade: applyDecision, hashUnblocked: forgetVerdict,
			dayClosed: addDownloads, event.UserDeleted: event.Erase(eraseUser)},
		Routes: func(mux *http.ServeMux, pool *pgxpool.Pool) {
			(&api{pool: pool, filesURL: s.PublicFilesURL, visitors: visitors, clientIP: m.ClientIP,
				identity: identity, modrinth: modrinthClient{s.ModrinthURL, &http.Client{Timeout: 15 * time.Second}}}).register(mux, m)
		},
		GRPCCallers: []string{"analytics", "community", "file", "moderation", "notification", "revenue", "search"},
		GRPC: func(g *grpc.Server, pool *pgxpool.Pool) {
			catalogv1.RegisterCatalogServiceServer(g, grpcServer{pool: pool})
		},
	}, nil
}
