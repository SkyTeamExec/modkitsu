// Command analytics counts downloads and page views and closes each day once.
// It keeps no addresses: visitors are told apart by a hash that changes daily.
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
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc"

	catalogv1 "github.com/UnknowUser0/modkitsu/api/proto/catalog/v1"
	"github.com/UnknowUser0/modkitsu/platform/auth"
	"github.com/UnknowUser0/modkitsu/platform/event"
	"github.com/UnknowUser0/modkitsu/platform/mtls"
	"github.com/UnknowUser0/modkitsu/platform/service"
	"github.com/UnknowUser0/modkitsu/platform/visitor"
)

//go:embed migrations/*.sql
var migrations embed.FS

// Events. catalog publishes the first, analytics the second.
const (
	downloadRecorded = "analytics.download.recorded.v1"
	dayClosed        = "analytics.daily.closed.v1"
)

type settings struct {
	auth.Env
	CatalogAddr                                                     string
	ClickHouseURL, ClickHouseUser, ClickHousePassword, ClickHouseDB string
	IngestToken                                                     string // what the web server shows to record a view
	CloseAfter                                                      time.Duration
	Tick                                                            time.Duration // how often the buffer is written; 0 for the default
}

func main() {
	var s settings
	// The migrate command needs only the database.
	if len(os.Args) > 1 && (os.Args[1] == "serve" || os.Args[1] == "close") {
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
	s := settings{Env: env, CatalogAddr: os.Getenv("CATALOG_ADDR"),
		ClickHouseURL: os.Getenv("CLICKHOUSE_URL"), ClickHouseUser: os.Getenv("CLICKHOUSE_USER"),
		ClickHousePassword: os.Getenv("CLICKHOUSE_PASSWORD"), ClickHouseDB: os.Getenv("CLICKHOUSE_DB"),
		IngestToken: os.Getenv("INGEST_TOKEN"),
		// Late events of a day have this long to arrive.
		CloseAfter: 6 * time.Hour,
	}
	errs := []error{err}
	for name, v := range map[string]string{"CATALOG_ADDR": s.CatalogAddr, "CLICKHOUSE_USER": s.ClickHouseUser,
		"CLICKHOUSE_PASSWORD": s.ClickHousePassword, "CLICKHOUSE_DB": s.ClickHouseDB} {
		if v == "" {
			errs = append(errs, fmt.Errorf("%s is required", name))
		}
	}
	if u, err := url.Parse(s.ClickHouseURL); err != nil || u.Host == "" {
		errs = append(errs, errors.New("CLICKHOUSE_URL must be an http(s) URL"))
	}
	if len(s.IngestToken) < 24 {
		errs = append(errs, errors.New("INGEST_TOKEN must be at least 24 characters"))
	}
	if v := os.Getenv("CLOSE_AFTER"); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil || d < 0 {
			errs = append(errs, errors.New("CLOSE_AFTER must be a duration"))
		}
		s.CloseAfter = d
	}
	return s, errors.Join(errs...)
}

func newService(s settings) (service.Service, error) {
	m, err := s.Middleware("analytics")
	if err != nil {
		return service.Service{}, err
	}
	a := &api{token: s.IngestToken, clientIP: m.ClientIP}
	c := &counter{closeAfter: s.CloseAfter, tick: s.Tick,
		ch: clickhouse{url: s.ClickHouseURL, user: s.ClickHouseUser, password: s.ClickHousePassword, database: s.ClickHouseDB}}
	if c.tick <= 0 {
		c.tick = time.Second
	}
	if s.RedisURL != "" {
		if a.visitors, err = visitor.New(s.RedisURL); err != nil {
			return service.Service{}, err
		}
	}
	if s.CatalogAddr != "" {
		creds, err := mtls.Client(s.CatalogAddr)
		if err != nil {
			return service.Service{}, fmt.Errorf("catalog client: %w", err)
		}
		conn, err := grpc.NewClient(s.CatalogAddr, grpc.WithTransportCredentials(creds))
		if err != nil {
			return service.Service{}, fmt.Errorf("catalog client: %w", err)
		}
		a.catalog = catalogv1.NewCatalogServiceClient(conn)
	}
	return service.Service{
		Name:       "analytics",
		Migrations: migrations,
		Publishes:  []string{dayClosed},
		Consumes:   map[string]event.Handler{downloadRecorded: onDownload},
		Routes: func(mux *http.ServeMux, pool *pgxpool.Pool) {
			a.pool = pool
			a.register(mux, m)
		},
		Background: c.run,
		Commands: map[string]func(context.Context, *pgxpool.Pool, []string) error{
			// "analytics close 2027-07-01 [2027-07-31]" closes days now, for good.
			"close": c.closeCommand,
		},
	}, nil
}
