// Command file owns uploads and blobs: presigned uploads into quarantine,
// hashing, and the contents of the public bucket.
package main

import (
	"cmp"
	"context"
	"embed"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"strings"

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

// Events. catalog publishes the first three and the last, scan and moderation the next
// three, file the rest.
const (
	versionPublished = "catalog.version.published.v1"
	projectHidden    = "catalog.project.hidden.v1"
	projectDeleted   = "catalog.project.deleted.v1"
	scanCompleted    = "scan.completed.v1"
	hashUnblocked    = "scan.hash.unblocked.v1"
	decisionMade     = "moderation.decision.made.v1"
	fileUploaded     = "file.upload.completed.v1"
	imageUploaded    = "file.image.uploaded.v1"
	fetchRequested   = "catalog.fetch.requested.v1"
)

const defaultMaxUpload = 250 << 20

type settings struct {
	auth.Env
	CatalogAddr string
	ModrinthURL string // where its files are
	MaxUpload   int64
	S3          s3Settings
}

type command = func(context.Context, *pgxpool.Pool, []string) error

func main() {
	var s settings
	// The migrate command needs only the database.
	if len(os.Args) > 1 && os.Args[1] != "migrate" {
		var err error
		if s, err = loadSettings(os.Args[1]); err != nil {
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

func loadSettings(cmd string) (settings, error) {
	s := settings{CatalogAddr: os.Getenv("CATALOG_ADDR"),
		ModrinthURL: strings.TrimSuffix(cmp.Or(os.Getenv("MODRINTH_FILES_URL"), "https://cdn.modrinth.com"), "/"), MaxUpload: defaultMaxUpload, S3: s3Settings{
			Endpoint:       os.Getenv("S3_ENDPOINT"),
			PublicEndpoint: os.Getenv("S3_PUBLIC_ENDPOINT"),
			Region:         os.Getenv("S3_REGION"),
			AccessKey:      os.Getenv("S3_ACCESS_KEY"),
			SecretKey:      os.Getenv("S3_SECRET_KEY"),
			Quarantine:     os.Getenv("S3_QUARANTINE_BUCKET"),
			Public:         os.Getenv("S3_PUBLIC_BUCKET"),
			WebOrigin:      os.Getenv("S3_CORS_ORIGIN"),
		}}
	var errs []error
	for name, v := range map[string]string{"S3_ENDPOINT": s.S3.Endpoint, "S3_ACCESS_KEY": s.S3.AccessKey,
		"S3_SECRET_KEY": s.S3.SecretKey, "S3_QUARANTINE_BUCKET": s.S3.Quarantine, "S3_PUBLIC_BUCKET": s.S3.Public} {
		if v == "" {
			errs = append(errs, fmt.Errorf("%s is required", name))
		}
	}
	if s.S3.Quarantine == s.S3.Public && s.S3.Public != "" {
		errs = append(errs, errors.New("S3_QUARANTINE_BUCKET and S3_PUBLIC_BUCKET must differ"))
	}
	if cmd != "serve" {
		return s, errors.Join(errs...)
	}
	env, err := auth.LoadEnv()
	s.Env = env
	errs = append(errs, err)
	if s.CatalogAddr == "" {
		errs = append(errs, errors.New("CATALOG_ADDR is required"))
	}
	if v := os.Getenv("MAX_UPLOAD_BYTES"); v != "" {
		// The scanner's limit must be at least this.
		if s.MaxUpload, err = strconv.ParseInt(v, 10, 64); err != nil || s.MaxUpload <= 0 {
			errs = append(errs, errors.New("MAX_UPLOAD_BYTES must be a positive number"))
		}
	}
	return s, errors.Join(errs...)
}

func newService(s settings) (service.Service, error) {
	m, err := s.Middleware("file")
	if err != nil {
		return service.Service{}, err
	}
	var st *store
	if s.S3.Endpoint != "" {
		if st, err = newStore(s.S3); err != nil {
			return service.Service{}, err
		}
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
		Name:       "file",
		Migrations: migrations,
		Publishes:  []string{fileUploaded, imageUploaded},
		Consumes: map[string]event.Handler{versionPublished: st.publish, projectHidden: st.hide, projectDeleted: st.forget,
			scanCompleted: st.block, decisionMade: st.withdraw, hashUnblocked: st.unblock,
			fetchRequested:    newFetcher(st, s.ModrinthURL, s.MaxUpload).fetch,
			event.UserDeleted: event.Erase(eraseUser)},
		HandlerTimeout: fetchTimeout,
		Routes: func(mux *http.ServeMux, pool *pgxpool.Pool) {
			(&api{pool: pool, store: st, catalog: catalog, maxUpload: s.MaxUpload}).register(mux, m)
		},
		Commands: map[string]command{
			// Development only: with R2 the buckets are made in the dashboard.
			"setup-storage": func(ctx context.Context, _ *pgxpool.Pool, _ []string) error { return st.setup(ctx) },
		},
	}, nil
}
