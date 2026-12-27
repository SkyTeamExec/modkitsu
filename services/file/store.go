package main

import (
	"context"
	"crypto/sha512"
	"encoding/hex"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/cors"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

const uploadURLLife = 15 * time.Minute

type s3Settings struct {
	Endpoint, PublicEndpoint     string // the latter is what browsers reach, if different
	Region, AccessKey, SecretKey string
	Quarantine, Public           string // bucket names
	WebOrigin                    string // the site, which uploads from the browser
}

// store is the two buckets. Keys in quarantine: "uploads/<id>" is written by
// browsers, "staging/<id>" and "blobs/<sha512>" only by this service.
type store struct {
	endpoint           string
	client, presigner  *minio.Client
	quarantine, bucket string
	webOrigin          string
}

func newStore(s s3Settings) (*store, error) {
	connect := func(endpoint string) (*minio.Client, error) {
		u, err := url.Parse(endpoint)
		if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || strings.Trim(u.Path, "/") != "" {
			return nil, fmt.Errorf("%q is not an S3 endpoint URL", endpoint)
		}
		region := s.Region
		if region == "" {
			region = "us-east-1" // set, so presigning never asks the server
		}
		return minio.New(u.Host, &minio.Options{Creds: credentials.NewStaticV4(s.AccessKey, s.SecretKey, ""),
			Secure: u.Scheme == "https", Region: region, BucketLookup: minio.BucketLookupPath})
	}
	st := &store{endpoint: strings.TrimSuffix(s.Endpoint, "/"), quarantine: s.Quarantine, bucket: s.Public, webOrigin: s.WebOrigin}
	var err error
	if st.client, err = connect(s.Endpoint); err != nil {
		return nil, err
	}
	st.presigner = st.client
	if s.PublicEndpoint != "" {
		if st.presigner, err = connect(s.PublicEndpoint); err != nil {
			return nil, err
		}
	}
	return st, nil
}

// setup creates the buckets, lets the site upload to quarantine and makes only the
// public one readable by anyone.
func (s *store) setup(ctx context.Context) error {
	for _, b := range []string{s.quarantine, s.bucket} {
		ok, err := s.client.BucketExists(ctx, b)
		if err != nil {
			return fmt.Errorf("check bucket %s: %w", b, err)
		}
		if !ok {
			if err := s.client.MakeBucket(ctx, b, minio.MakeBucketOptions{}); err != nil {
				return fmt.Errorf("make bucket %s: %w", b, err)
			}
		}
	}
	if s.webOrigin != "" {
		// Without this the browser may not PUT to a presigned URL.
		if err := s.client.SetBucketCors(ctx, s.quarantine, cors.NewConfig([]cors.Rule{{AllowedOrigin: []string{s.webOrigin},
			AllowedMethod: []string{http.MethodPut}, AllowedHeader: []string{"content-type"}, MaxAgeSeconds: 3600}})); err != nil {
			return fmt.Errorf("allow uploads from %s: %w", s.webOrigin, err)
		}
	}
	return s.client.SetBucketPolicy(ctx, s.bucket, `{"Version":"2012-10-17","Statement":[{"Effect":"Allow",
		"Principal":{"AWS":["*"]},"Action":["s3:GetObject"],"Resource":["arn:aws:s3:::`+s.bucket+`/*"]}]}`)
}

// presign returns a URL for one PUT of exactly size bytes.
func (s *store) presign(ctx context.Context, id uuid.UUID, size int64) (string, http.Header, error) {
	h := http.Header{"Content-Length": {strconv.FormatInt(size, 10)}}
	u, err := s.presigner.PresignHeader(ctx, http.MethodPut, s.quarantine, "uploads/"+id.String(), uploadURLLife, nil, h)
	if err != nil {
		return "", nil, fmt.Errorf("presign upload: %w", err)
	}
	return u.String(), h, nil
}

// presignRead returns a URL that downloads a quarantine object for a minute.
func (s *store) presignRead(ctx context.Context, key, filename string) (string, error) {
	q := url.Values{}
	for name, value := range download(filename) {
		q.Set("response-"+strings.ToLower(name), value)
	}
	u, err := s.presigner.PresignedGetObject(ctx, s.quarantine, key, time.Minute, q)
	if err != nil {
		return "", fmt.Errorf("presign download: %w", err)
	}
	return u.String(), nil
}

func (s *store) size(ctx context.Context, key string) (int64, bool, error) {
	info, err := s.client.StatObject(ctx, s.quarantine, key, minio.StatObjectOptions{})
	if minio.ToErrorResponse(err).StatusCode == http.StatusNotFound {
		return 0, false, nil
	}
	return info.Size, err == nil, err
}

// stage stores a quarantine object and returns its SHA-512.
func (s *store) stage(ctx context.Context, key string, body io.Reader, size int64) (string, error) {
	h := sha512.New()
	if _, err := s.client.PutObject(ctx, s.quarantine, key, io.TeeReader(body, h), size, minio.PutObjectOptions{}); err != nil {
		return "", fmt.Errorf("store %s: %w", key, err)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func (s *store) copy(ctx context.Context, fromKey, toBucket, toKey string, headers map[string]string) error {
	_, err := s.client.CopyObject(ctx,
		minio.CopyDestOptions{Bucket: toBucket, Object: toKey, ReplaceMetadata: headers != nil, UserMetadata: headers},
		minio.CopySrcOptions{Bucket: s.quarantine, Object: fromKey})
	if err != nil {
		return fmt.Errorf("copy %s to %s/%s: %w", fromKey, toBucket, toKey, err)
	}
	return nil
}

func (s *store) remove(ctx context.Context, bucket, key string) error {
	if err := s.client.RemoveObject(ctx, bucket, key, minio.RemoveObjectOptions{}); err != nil {
		return fmt.Errorf("remove %s/%s: %w", bucket, key, err)
	}
	return nil
}

// published reports whether the public bucket has the object.
func (s *store) published(ctx context.Context, key string) (bool, error) {
	_, err := s.client.StatObject(ctx, s.bucket, key, minio.StatObjectOptions{})
	if minio.ToErrorResponse(err).StatusCode == http.StatusNotFound {
		return false, nil
	}
	return err == nil, err
}

// hash reads a quarantine object and returns its SHA-512 and size.
func (s *store) hash(ctx context.Context, key string) (string, int64, error) {
	obj, err := s.client.GetObject(ctx, s.quarantine, key, minio.GetObjectOptions{})
	if err != nil {
		return "", 0, fmt.Errorf("open %s: %w", key, err)
	}
	defer func() { _ = obj.Close() }()
	h := sha512.New()
	size, err := io.Copy(h, obj)
	if err != nil {
		return "", 0, fmt.Errorf("read %s: %w", key, err)
	}
	return hex.EncodeToString(h.Sum(nil)), size, nil
}

// read returns a whole quarantine object; only for ones known to be small.
func (s *store) read(ctx context.Context, key string) ([]byte, error) {
	obj, err := s.client.GetObject(ctx, s.quarantine, key, minio.GetObjectOptions{})
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", key, err)
	}
	defer func() { _ = obj.Close() }()
	b, err := io.ReadAll(obj)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", key, err)
	}
	return b, nil
}

// download makes browsers save a file instead of rendering it.
func download(filename string) map[string]string {
	return map[string]string{
		"Content-Type":        "application/octet-stream",
		"Content-Disposition": mime.FormatMediaType("attachment", map[string]string{"filename": filename}),
	}
}
