// Command realtime keeps a WebSocket to every open page and launcher and tells them at once what
// changed. It has no database: other services say what changed over NATS, and to whom.
package main

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strconv"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats.go/jetstream"

	"github.com/UnknowUser0/modkitsu/platform/auth"
	"github.com/UnknowUser0/modkitsu/platform/service"
)

type settings struct {
	auth.Env
	WebURL string // whose pages may connect
	// Feed says what the newest launcher is; empty: launchers are told of none.
	Feed string
	// MaxConnections is per replica; 0 for the default.
	MaxConnections int
}

func main() {
	s, err := loadSettings()
	if err != nil {
		slog.Error("exit", "error", err)
		os.Exit(1)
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
	s := settings{Env: env, WebURL: os.Getenv("WEB_URL"), Feed: os.Getenv("LAUNCHER_FEED")}
	errs := []error{err}
	if u, err := url.Parse(s.WebURL); err != nil || u.Host == "" {
		errs = append(errs, errors.New("WEB_URL must be an http(s) URL"))
	}
	if v := os.Getenv("MAX_CONNECTIONS"); v != "" {
		if s.MaxConnections, err = strconv.Atoi(v); err != nil || s.MaxConnections < 1 {
			errs = append(errs, errors.New("MAX_CONNECTIONS must be a number above 0"))
		}
	}
	return s, errors.Join(errs...)
}

func newService(s settings) (service.Service, error) {
	m, err := s.Middleware("realtime")
	if err != nil {
		return service.Service{}, err
	}
	web, err := url.Parse(s.WebURL)
	if err != nil {
		return service.Service{}, err
	}
	h := newHub(cmp.Or(s.MaxConnections, 20_000), web.Host, m.ClientIP)
	return service.Service{
		Name: "realtime",
		Routes: func(mux *http.ServeMux, _ *pgxpool.Pool) {
			mux.Handle("GET /v1/live", m.Optional("", h.connect)) // no token has the empty scope
		},
		Background: func(ctx context.Context, _ *pgxpool.Pool, js jetstream.JetStream) {
			if s.Feed != "" {
				go h.watchFeed(ctx, s.Feed)
			}
			h.run(ctx, js.Conn())
		},
	}, nil
}
