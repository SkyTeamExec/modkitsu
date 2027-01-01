// Command community owns follows, collections, comments and shared logs.
package main

import (
	"embed"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"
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

const (
	commentCreated = "community.comment.created.v1"
	friendAsked    = "community.friend.asked.v1"
	friendAnswered = "community.friend.answered.v1"
	friendInvited  = "community.friend.invited.v1"
	projectDeleted = "catalog.project.deleted.v1"
)

type settings struct {
	auth.Env
	CatalogAddr string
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
	s := settings{Env: env, CatalogAddr: os.Getenv("CATALOG_ADDR")}
	if s.CatalogAddr == "" {
		err = errors.Join(err, errors.New("CATALOG_ADDR is required"))
	}
	return s, err
}

func newService(s settings) (service.Service, error) {
	m, err := s.Middleware("community")
	if err != nil {
		return service.Service{}, err
	}
	var catalog catalogv1.CatalogServiceClient
	if s.CatalogAddr != "" {
		creds, err := mtls.Client(s.CatalogAddr)
		if err != nil {
			return service.Service{}, fmt.Errorf("catalog client: %w", err)
		}
		conn, err := grpc.NewClient(s.CatalogAddr, grpc.WithTransportCredentials(creds))
		if err != nil {
			return service.Service{}, fmt.Errorf("catalog client: %w", err)
		}
		catalog = catalogv1.NewCatalogServiceClient(conn)
	}
	return service.Service{
		Name:       "community",
		Migrations: migrations,
		Publishes:  []string{commentCreated, friendAsked, friendAnswered, friendInvited},
		Consumes:   map[string]event.Handler{event.UserDeleted: event.Erase(eraseUser), projectDeleted: onProjectDeleted},
		Routes: func(mux *http.ServeMux, pool *pgxpool.Pool) {
			(&api{pool: pool, catalog: catalog, limiter: m.Limiter}).register(mux, m)
		},
		Background:  sweepLogs,
		GRPCCallers: []string{"notification"},
		GRPC: func(g *grpc.Server, pool *pgxpool.Pool) {
			communityv1.RegisterCommunityServiceServer(g, grpcServer{pool: pool})
		},
	}, nil
}
