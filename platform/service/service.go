// Package service is the process lifecycle shared by all services: the "serve"
// and "migrate" commands, startup order and graceful shutdown.
package service

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"slices"
	"sync"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats.go/jetstream"

	"github.com/UnknowUser0/modkitsu/platform/config"
	"github.com/UnknowUser0/modkitsu/platform/db"
	"github.com/UnknowUser0/modkitsu/platform/event"
	"github.com/UnknowUser0/modkitsu/platform/httpx"
	"github.com/UnknowUser0/modkitsu/platform/telemetry"
)

// Service is what differs between services.
type Service struct {
	Name       string
	Migrations fs.FS                    // *.sql files under "migrations/"
	Publishes  []string                 // subjects this service enqueues
	Consumes   map[string]event.Handler // by subject
	Routes     func(mux *http.ServeMux, pool *pgxpool.Pool)
}

// Main runs "<binary> serve" or "<binary> migrate" and exits non-zero on failure.
func Main(s Service) {
	if err := run(s, os.Args[1:]); err != nil {
		slog.Error("exit", "error", err)
		os.Exit(1)
	}
}

func run(s Service, args []string) error {
	if len(args) != 1 || (args[0] != "serve" && args[0] != "migrate") {
		return fmt.Errorf("usage: %s serve|migrate", s.Name)
	}
	cfg, err := config.Load(s.Name)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if args[0] == "migrate" {
		return Migrate(ctx, cfg, s)
	}
	ln, err := net.Listen("tcp", cfg.HTTPAddr)
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	slog.Info("listening", "addr", ln.Addr().String())
	return Serve(ctx, cfg, ln, s)
}

// Migrate applies the migrations of s.
func Migrate(ctx context.Context, cfg config.Config, s Service) error {
	files, err := fs.Sub(s.Migrations, "migrations")
	if err != nil {
		return fmt.Errorf("open migrations: %w", err)
	}
	return db.Migrate(ctx, cfg.DatabaseURL, files)
}

// Serve runs s on ln until ctx is cancelled. It needs the database at startup but
// not NATS. On shutdown HTTP drains first, then the event loops stop.
func Serve(ctx context.Context, cfg config.Config, ln net.Listener, s Service) error {
	defer func() { _ = ln.Close() }()
	shutdown, err := telemetry.Setup(ctx, cfg.ServiceName, cfg.OTLPEndpoint)
	if err != nil {
		return err
	}
	defer func() {
		sctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if err := shutdown(sctx); err != nil {
			slog.Warn("telemetry shutdown", "error", err)
		}
	}()
	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	nc, js, err := event.Connect(cfg.NATSURL)
	if err != nil {
		return err
	}
	defer nc.Close()

	mux := http.NewServeMux()
	httpx.RegisterHealth(mux, func(ctx context.Context) error {
		ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		return pool.Ping(ctx) // not NATS: requests succeed without it
	})
	s.Routes(mux, pool)

	loops, stopLoops := context.WithCancel(context.WithoutCancel(ctx))
	var wg sync.WaitGroup
	errs := make(chan error, len(s.Consumes)+1)
	// A dead event loop must not leave a healthy-looking pod behind.
	ctx, fail := context.WithCancel(ctx)
	defer fail()
	report := func(err error) {
		if err != nil {
			slog.Error("event loop stopped", "error", err)
			fail()
		}
		errs <- err
	}
	wg.Go(func() {
		// Publishing before the stream exists would postpone the event.
		if !ensureStreams(loops, js, s) {
			return
		}
		for subject, h := range s.Consumes {
			wg.Go(func() { report(event.Consume(loops, pool, js, s.Name, subject, h)) })
		}
		report(event.RunRelay(loops, pool, js))
	})

	err = httpx.Run(ctx, ln, httpx.Problems(mux), cfg.ShutdownTimeout)
	stopLoops()
	wg.Wait()
	close(errs)
	for e := range errs {
		err = errors.Join(err, e)
	}
	return err
}

// ensureStreams retries until the streams exist; false means ctx ended first.
func ensureStreams(ctx context.Context, js jetstream.JetStream, s Service) bool {
	subjects := slices.Clone(s.Publishes)
	for subject := range s.Consumes {
		if !slices.Contains(subjects, subject) {
			subjects = append(subjects, subject)
		}
	}
	for {
		actx, cancel := context.WithTimeout(ctx, 5*time.Second)
		err := event.EnsureStreams(actx, js, subjects)
		cancel()
		if ctx.Err() != nil {
			return false
		}
		if err == nil {
			return true
		}
		slog.WarnContext(ctx, "create streams", "error", err)
		select {
		case <-ctx.Done():
			return false
		case <-time.After(2 * time.Second):
		}
	}
}
