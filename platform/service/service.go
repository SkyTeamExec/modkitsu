// Package service is the process lifecycle shared by all services: the "serve",
// "migrate" and service specific commands, startup order and graceful shutdown.
package service

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"os"
	"os/signal"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats.go/jetstream"
	"google.golang.org/grpc"

	"github.com/UnknowUser0/modkitsu/platform/config"
	"github.com/UnknowUser0/modkitsu/platform/db"
	"github.com/UnknowUser0/modkitsu/platform/event"
	"github.com/UnknowUser0/modkitsu/platform/httpx"
	"github.com/UnknowUser0/modkitsu/platform/mtls"
	"github.com/UnknowUser0/modkitsu/platform/telemetry"
)

// Version of this service, from versions.json; set when built.
var Version = "dev"

// Service is what differs between services.
type Service struct {
	Name       string
	Migrations fs.FS                    // *.sql files under "migrations/"; nil: a service without a database
	Publishes  []string                 // subjects this service enqueues
	Consumes   map[string]event.Handler // by subject
	// HandlerTimeout, if set, lets one event take longer than the default.
	HandlerTimeout time.Duration
	Routes         func(mux *http.ServeMux, pool *pgxpool.Pool)
	// Background, if set, runs beside the server until its context ends.
	Background func(ctx context.Context, pool *pgxpool.Pool, js jetstream.JetStream)
	// GRPC, if set, registers in-cluster services served on Config.GRPCAddr.
	GRPC func(s *grpc.Server, pool *pgxpool.Pool)
	// GRPCListener, if set, is used in place of listening on Config.GRPCAddr: a test
	// that gave its port back first could lose it to something else.
	GRPCListener net.Listener
	// GRPCCallers are the services that may call GRPC, by certificate name.
	GRPCCallers []string
	// Commands are one-off admin tasks, run as "<binary> <name> [args]".
	Commands map[string]func(ctx context.Context, pool *pgxpool.Pool, args []string) error
}

// Main runs "serve", "migrate" or one of the Commands and exits non-zero on failure.
func Main(s Service) {
	if err := run(s, os.Args[1:]); err != nil {
		slog.Error("exit", "error", err)
		os.Exit(1)
	}
}

func run(s Service, args []string) error {
	var command func(context.Context, *pgxpool.Pool, []string) error
	if len(args) > 0 {
		command = s.Commands[args[0]]
	}
	if command == nil && (len(args) != 1 || (args[0] != "serve" && args[0] != "migrate")) {
		usage := []string{"serve", "migrate"}
		usage = append(usage, slices.Sorted(maps.Keys(s.Commands))...)
		return fmt.Errorf("usage: %s %s", s.Name, strings.Join(usage, "|"))
	}
	cfg, err := config.Load(s.Name, s.Migrations != nil)
	if err != nil {
		return err
	}
	if s.Migrations == nil && args[0] != "serve" {
		return fmt.Errorf("%s has no database", s.Name)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if command != nil {
		pool, err := db.Open(ctx, cfg.DatabaseURL)
		if err != nil {
			return err
		}
		defer pool.Close()
		return command(ctx, pool, args[1:])
	}
	if args[0] == "migrate" {
		return Migrate(ctx, cfg, s)
	}
	ln, err := net.Listen("tcp", cfg.HTTPAddr)
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	slog.Info("listening", "addr", ln.Addr().String(), "version", Version)
	return Serve(ctx, cfg, ln, s)
}

// Migrate applies the migrations of s.
func Migrate(ctx context.Context, cfg config.Config, s Service) error {
	files, err := fs.Sub(s.Migrations, "migrations")
	if err != nil {
		return fmt.Errorf("open migrations: %w", err)
	}
	if err := db.Migrate(ctx, cfg.DatabaseURL, files); err != nil {
		return err
	}
	if cfg.DatabaseRole == "" {
		return nil
	}
	return db.Grant(ctx, cfg.DatabaseURL, cfg.DatabaseRole)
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
	nc, js, err := event.Connect(cfg.NATSURL)
	if err != nil {
		return err
	}
	defer nc.Close()
	if s.Migrations == nil {
		return serveAlone(ctx, cfg, ln, s, js)
	}
	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := db.CheckRuntime(ctx, pool); err != nil {
		return err
	}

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
	stopGRPC := func() error { return nil }
	if s.GRPC != nil {
		creds, err := mtls.Server(cfg.GRPCAddr, s.GRPCCallers)
		if err != nil {
			stopLoops()
			return err
		}
		gln := s.GRPCListener
		if gln == nil {
			if gln, err = net.Listen("tcp", cfg.GRPCAddr); err != nil {
				stopLoops()
				return fmt.Errorf("listen grpc: %w", err)
			}
		}
		srv := grpc.NewServer(grpc.Creds(creds))
		s.GRPC(srv, pool)
		served := make(chan error, 1)
		go func() {
			err := srv.Serve(gln)
			if err != nil {
				slog.Error("grpc server stopped", "error", err)
				fail()
			}
			served <- err
		}()
		stopGRPC = func() error {
			force := time.AfterFunc(cfg.ShutdownTimeout, srv.Stop)
			defer force.Stop()
			srv.GracefulStop()
			return <-served
		}
	}
	if s.Background != nil {
		wg.Go(func() { s.Background(loops, pool, js) })
	}
	wg.Go(func() {
		// Publishing before the stream exists would postpone the event.
		if !ensureStreams(loops, js, s) {
			return
		}
		for subject, h := range s.Consumes {
			wg.Go(func() { report(event.Consume(loops, pool, js, s.Name, subject, h, s.HandlerTimeout)) })
		}
		report(event.RunRelay(loops, pool, js))
	})

	err = httpx.Run(ctx, ln, event.Live(nc, httpx.Problems(mux)), cfg.ShutdownTimeout)
	err = errors.Join(err, stopGRPC())
	stopLoops()
	wg.Wait()
	close(errs)
	for e := range errs {
		err = errors.Join(err, e)
	}
	return err
}

// serveAlone is Serve for a service without a database, and so without events of its own.
func serveAlone(ctx context.Context, cfg config.Config, ln net.Listener, s Service, js jetstream.JetStream) error {
	mux := http.NewServeMux()
	httpx.RegisterHealth(mux, func(context.Context) error {
		if !js.Conn().IsConnected() {
			return errors.New("not connected to NATS")
		}
		return nil
	})
	s.Routes(mux, nil)
	loops, stop := context.WithCancel(context.WithoutCancel(ctx))
	var wg sync.WaitGroup
	if s.Background != nil {
		wg.Go(func() { s.Background(loops, nil, js) })
	}
	err := httpx.Run(ctx, ln, event.Live(js.Conn(), httpx.Problems(mux)), cfg.ShutdownTimeout)
	stop()
	wg.Wait()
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
