// Command search indexes public projects for keyword search (Meilisearch) and
// meaning search (Qdrant). It has no source data: "search reindex" rebuilds both
// indexes from catalog.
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
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats.go/jetstream"
	"google.golang.org/grpc"

	catalogv1 "github.com/UnknowUser0/modkitsu/api/proto/catalog/v1"
	"github.com/UnknowUser0/modkitsu/platform/auth"
	"github.com/UnknowUser0/modkitsu/platform/event"
	"github.com/UnknowUser0/modkitsu/platform/mtls"
	"github.com/UnknowUser0/modkitsu/platform/ratelimit"
	"github.com/UnknowUser0/modkitsu/platform/service"
)

//go:embed migrations/*.sql
var migrations embed.FS

// Events, all from catalog.
const (
	projectChanged   = "catalog.project.changed.v1"
	projectHidden    = "catalog.project.hidden.v1"
	versionPublished = "catalog.version.published.v1"
)

type settings struct {
	RedisURL, CatalogAddr                    string
	MeiliURL, MeiliKey                       string
	QdrantURL, QdrantKey, EmbedURL, EmbedKey string
	ModrinthURL, CurseforgeURL               string // base URLs of their APIs
	CurseforgeKey                            string // without it, CurseForge is left out
	MineskinURL, TexturesURL, MineskinKey    string // public skins; the key is not needed to read
	TrustedHops, PerIP                       int
}

func main() {
	var s settings
	// The migrate command needs only the database.
	if len(os.Args) > 1 && os.Args[1] != "migrate" {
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
		RedisURL: os.Getenv("REDIS_URL"), CatalogAddr: os.Getenv("CATALOG_ADDR"),
		MeiliURL: os.Getenv("MEILI_URL"), MeiliKey: os.Getenv("MEILI_KEY"),
		QdrantURL: os.Getenv("QDRANT_URL"), QdrantKey: os.Getenv("QDRANT_KEY"), EmbedURL: os.Getenv("EMBED_URL"), EmbedKey: os.Getenv("EMBED_KEY"),
		ModrinthURL:   strings.TrimSuffix(cmp.Or(os.Getenv("MODRINTH_API_URL"), "https://api.modrinth.com"), "/"),
		CurseforgeURL: strings.TrimSuffix(cmp.Or(os.Getenv("CURSEFORGE_API_URL"), "https://api.curseforge.com"), "/"), CurseforgeKey: os.Getenv("CURSEFORGE_API_KEY"),
		MineskinURL: strings.TrimSuffix(cmp.Or(os.Getenv("MINESKIN_API_URL"), "https://api.mineskin.org"), "/"),
		TexturesURL: "https://textures.minecraft.net", MineskinKey: os.Getenv("MINESKIN_API_KEY"),
	}
	var errs []error
	for name, v := range map[string]string{"REDIS_URL": s.RedisURL, "CATALOG_ADDR": s.CatalogAddr} {
		if v == "" {
			errs = append(errs, fmt.Errorf("%s is required", name))
		}
	}
	for name, v := range map[string]*string{"MEILI_URL": &s.MeiliURL, "QDRANT_URL": &s.QdrantURL, "EMBED_URL": &s.EmbedURL} {
		*v = strings.TrimSuffix(*v, "/")
		if u, err := url.Parse(*v); err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
			errs = append(errs, fmt.Errorf("%s must be an http(s) URL", name))
		}
	}
	if v := os.Getenv("TRUSTED_PROXY_HOPS"); v != "" {
		var err error
		if s.TrustedHops, err = strconv.Atoi(v); err != nil || s.TrustedHops < 0 {
			errs = append(errs, errors.New("TRUSTED_PROXY_HOPS must be a number"))
		}
	}
	return s, errors.Join(errs...)
}

func newService(s settings) (service.Service, error) {
	// Every route is public, so there is no identity client.
	m := &auth.Middleware{Name: "search", TrustedHops: s.TrustedHops, PerIP: s.PerIP}
	if s.RedisURL != "" {
		limiter, err := ratelimit.New(s.RedisURL)
		if err != nil {
			return service.Service{}, fmt.Errorf("rate limiter: %w", err)
		}
		m.Limiter = limiter
	}
	ix := &indexer{
		meili:    meili{client{base: s.MeiliURL, key: s.MeiliKey}},
		qdrant:   qdrant{client{base: s.QdrantURL, key: s.QdrantKey}},
		embedder: embedder{client{base: s.EmbedURL, key: s.EmbedKey}},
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
		ix.catalog = catalogv1.NewCatalogServiceClient(conn)
	}
	outside := modrinth{client{base: s.ModrinthURL}}
	sites := map[string]site{"modrinth": outside}
	if s.CurseforgeKey != "" {
		sites["curseforge"] = curseforge{client{base: s.CurseforgeURL, key: s.CurseforgeKey, keyHeader: "x-api-key"}}
	}
	return service.Service{
		Name:       "search",
		Migrations: migrations,
		Consumes:   map[string]event.Handler{projectChanged: markStale, projectHidden: markStale, versionPublished: markStale},
		Routes: func(mux *http.ServeMux, _ *pgxpool.Pool) {
			(&api{ix, outside, sites, newGallery(s.MineskinURL, s.TexturesURL, s.MineskinKey)}).register(mux, m)
		},
		Background: func(ctx context.Context, pool *pgxpool.Pool, _ jetstream.JetStream) { ix.run(ctx, pool) },
		Commands:   map[string]func(context.Context, *pgxpool.Pool, []string) error{"reindex": ix.reindex},
	}, nil
}
