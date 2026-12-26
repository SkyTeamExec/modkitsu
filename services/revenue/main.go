// Command revenue owns the share rates and the ledger: it divides the net
// revenue of a month among creators, and takes their requests to be paid. No ad
// network and no payment provider is connected: an administrator sends the money
// and records it here.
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
	"github.com/UnknowUser0/modkitsu/platform/auth"
	"github.com/UnknowUser0/modkitsu/platform/event"
	"github.com/UnknowUser0/modkitsu/platform/mtls"
	"github.com/UnknowUser0/modkitsu/platform/service"
)

//go:embed migrations/*.sql
var migrations embed.FS

// Events. analytics publishes the first, revenue the others.
const (
	dayClosed     = "analytics.daily.closed.v1"
	periodSettled = "revenue.period.settled.v1"
	payoutDecided = "revenue.payout.decided.v1"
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
	m, err := s.Middleware("revenue")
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
		Name:       "revenue",
		Migrations: migrations,
		Publishes:  []string{periodSettled, payoutDecided},
		// Ledger rows stay when an account is deleted: identity no longer
		// connects the id in them to anybody. It is only never paid again.
		Consumes: map[string]event.Handler{dayClosed: recordDay, event.UserDeleted: event.Erase(forgetUser)},
		Routes: func(mux *http.ServeMux, pool *pgxpool.Pool) {
			(&api{pool: pool, catalog: catalog}).register(mux, m)
		},
	}, nil
}
