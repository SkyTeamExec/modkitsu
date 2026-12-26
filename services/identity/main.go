// Command identity owns accounts, sessions, two-factor, API tokens and global roles.
package main

import (
	"embed"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc"

	"github.com/UnknowUser0/modkitsu/platform/auth"
	"github.com/UnknowUser0/modkitsu/platform/event"
	"github.com/UnknowUser0/modkitsu/platform/ratelimit"
	"github.com/UnknowUser0/modkitsu/platform/service"
)

//go:embed migrations/*.sql
var migrations embed.FS

const userDeleted = event.UserDeleted

// settings is what identity needs beyond the shared configuration.
type settings struct {
	Key                  []byte // 32 bytes, encrypts TOTP secrets and the OAuth flow cookie
	PublicURL            string // where the browser reaches this service
	WebURL               string // where the browser is sent after signing in
	RedisURL             string
	Providers            map[string]providerConfig
	PerIP, PerCaller     int // per minute, 0 for the default
	AuthPerIP            int
	TrustedProxyHopCount int
}

func main() {
	var s settings
	// The other commands need only the database.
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
	s := settings{
		PublicURL: strings.TrimSuffix(os.Getenv("PUBLIC_URL"), "/"),
		WebURL:    strings.TrimSuffix(os.Getenv("WEB_URL"), "/"),
		RedisURL:  os.Getenv("REDIS_URL"),
		Providers: map[string]providerConfig{},
		AuthPerIP: 30,
	}
	if s.WebURL == "" {
		s.WebURL = s.PublicURL
	}
	for name, p := range providerDefaults {
		env := strings.ToUpper(name) + "_"
		p.ClientID, p.ClientSecret = os.Getenv(env+"CLIENT_ID"), os.Getenv(env+"CLIENT_SECRET")
		if name == steam {
			// OpenID has no client; the key is for the names and pictures.
			p.ClientSecret = os.Getenv("STEAM_API_KEY")
			p.ClientID = p.ClientSecret
		}
		if p.ClientID == "" {
			continue // the provider stays disabled
		}
		for key, dst := range map[string]*string{"AUTH_URL": &p.AuthURL, "TOKEN_URL": &p.TokenURL, "USER_URL": &p.UserURL} {
			if v := os.Getenv(env + key); v != "" {
				*dst = v
			}
		}
		s.Providers[name] = p
	}
	var errs []error
	key, err := base64.StdEncoding.DecodeString(os.Getenv("IDENTITY_KEY"))
	if err != nil || len(key) != 32 {
		errs = append(errs, errors.New("IDENTITY_KEY must be 32 bytes in base64 (openssl rand -base64 32)"))
	}
	s.Key = key
	for name, v := range map[string]string{"PUBLIC_URL": s.PublicURL, "WEB_URL": s.WebURL} {
		if u, err := url.Parse(v); err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
			errs = append(errs, fmt.Errorf("%s must be an http(s) URL", name))
		}
	}
	if s.RedisURL == "" {
		errs = append(errs, errors.New("REDIS_URL is required"))
	}
	if v := os.Getenv("TRUSTED_PROXY_HOPS"); v != "" {
		if s.TrustedProxyHopCount, err = strconv.Atoi(v); err != nil || s.TrustedProxyHopCount < 0 {
			errs = append(errs, errors.New("TRUSTED_PROXY_HOPS must be a number"))
		}
	}
	return s, errors.Join(errs...)
}

func newService(s settings) (service.Service, error) {
	var limiter *ratelimit.Limiter
	if s.RedisURL != "" {
		var err error
		if limiter, err = ratelimit.New(s.RedisURL); err != nil {
			return service.Service{}, err
		}
	}
	return service.Service{
		Name:       "identity",
		Migrations: migrations,
		Publishes:  []string{userDeleted},
		Consumes:   map[string]event.Handler{},
		Routes: func(mux *http.ServeMux, pool *pgxpool.Pool) {
			a := &api{pool: pool, settings: s}
			a.register(mux, &auth.Middleware{
				Introspector: store{pool}, Limiter: limiter, Name: "identity",
				PerIP: s.PerIP, PerCaller: s.PerCaller, TrustedHops: s.TrustedProxyHopCount,
			})
		},
		GRPCCallers: []string{"analytics", "catalog", "community", "file", "moderation", "notification", "revenue"},
		GRPC:        func(g *grpc.Server, pool *pgxpool.Pool) { auth.RegisterServer(g, store{pool}) },
		Commands:    map[string]command{"grant-admin": grantAdmin, "reset-mfa": resetMFA},
	}, nil
}
