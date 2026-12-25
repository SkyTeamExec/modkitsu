// Command scan is the worker that judges uploaded files. It reads the
// quarantine, talks to clamd, runs yara and reports a verdict.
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
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"

	"github.com/UnknowUser0/modkitsu/platform/event"
	"github.com/UnknowUser0/modkitsu/platform/service"
)

//go:embed migrations/*.sql
var migrations embed.FS

// Events. file publishes the first, scan the others.
const (
	fileUploaded    = "file.upload.completed.v1"
	rescanRequested = "scan.rescan.requested.v1"
	scanCompleted   = "scan.completed.v1"
	hashUnblocked   = "scan.hash.unblocked.v1"
)

const (
	defaultMaxBytes = 250 << 20 // the upload limit of file
	defaultTimeout  = 5 * time.Minute
)

type settings struct {
	S3Endpoint, S3Region, S3AccessKey, S3SecretKey, Quarantine string
	ClamdAddr, YaraRules                                       string
	MaxBytes                                                   int64
	Timeout                                                    time.Duration // for one file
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
		S3Endpoint: os.Getenv("S3_ENDPOINT"), S3Region: os.Getenv("S3_REGION"),
		S3AccessKey: os.Getenv("S3_ACCESS_KEY"), S3SecretKey: os.Getenv("S3_SECRET_KEY"),
		Quarantine: os.Getenv("S3_QUARANTINE_BUCKET"),
		ClamdAddr:  os.Getenv("CLAMD_ADDR"), YaraRules: os.Getenv("YARA_RULES"),
		MaxBytes: defaultMaxBytes, Timeout: defaultTimeout,
	}
	var errs []error
	for name, v := range map[string]string{"S3_ENDPOINT": s.S3Endpoint, "S3_ACCESS_KEY": s.S3AccessKey,
		"S3_SECRET_KEY": s.S3SecretKey, "S3_QUARANTINE_BUCKET": s.Quarantine, "CLAMD_ADDR": s.ClamdAddr, "YARA_RULES": s.YaraRules} {
		if v == "" {
			errs = append(errs, fmt.Errorf("%s is required", name))
		}
	}
	var err error
	if v := os.Getenv("SCAN_MAX_BYTES"); v != "" {
		// Must be at least file's MAX_UPLOAD_BYTES, and clamd's limits at least this.
		if s.MaxBytes, err = strconv.ParseInt(v, 10, 64); err != nil || s.MaxBytes <= 0 {
			errs = append(errs, errors.New("SCAN_MAX_BYTES must be a positive number"))
		}
	}
	if v := os.Getenv("SCAN_TIMEOUT"); v != "" {
		if s.Timeout, err = time.ParseDuration(v); err != nil || s.Timeout <= 0 {
			errs = append(errs, errors.New("SCAN_TIMEOUT must be a duration like 5m"))
		}
	}
	return s, errors.Join(errs...)
}

func newService(s settings) (service.Service, error) {
	w := &worker{bucket: s.Quarantine, scanner: scanner{clamd: s.ClamdAddr, yara: "yara", rules: s.YaraRules,
		maxBytes: s.MaxBytes, limits: defaultLimits}}
	if s.S3Endpoint != "" {
		u, err := url.Parse(s.S3Endpoint)
		if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || strings.Trim(u.Path, "/") != "" {
			return service.Service{}, fmt.Errorf("%q is not an S3 endpoint URL", s.S3Endpoint)
		}
		region := s.S3Region
		if region == "" {
			region = "us-east-1"
		}
		if w.s3, err = minio.New(u.Host, &minio.Options{Creds: credentials.NewStaticV4(s.S3AccessKey, s.S3SecretKey, ""),
			Secure: u.Scheme == "https", Region: region, BucketLookup: minio.BucketLookupPath}); err != nil {
			return service.Service{}, err
		}
	}
	return service.Service{
		Name:           "scan",
		Migrations:     migrations,
		Publishes:      []string{scanCompleted, rescanRequested, hashUnblocked},
		Consumes:       map[string]event.Handler{fileUploaded: w.handle, rescanRequested: w.handle},
		HandlerTimeout: s.Timeout,
		// Only the health endpoints; Routes is where the pool arrives.
		Routes:   func(_ *http.ServeMux, pool *pgxpool.Pool) { w.pool = pool },
		Commands: map[string]func(context.Context, *pgxpool.Pool, []string) error{"rescan": rescan, "unblock": unblock},
	}, nil
}
