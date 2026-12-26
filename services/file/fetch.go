package main

import (
	"bytes"
	"context"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/minio/minio-go/v7"

	"github.com/UnknowUser0/modkitsu/platform/event"
)

// fetchTimeout lets the largest file arrive over a slow line. It holds for every event
// of this service, so a crash delays the event it was handling by as much.
const fetchTimeout = 3 * time.Minute

type fetchData struct {
	ProjectID uuid.UUID  `json:"project_id"`
	VersionID *uuid.UUID `json:"version_id"`
	UserID    uuid.UUID  `json:"user_id"`
	Purpose   string     `json:"purpose"`
	URL       string     `json:"url"`
	Filename  string     `json:"filename"`
	SHA512    string     `json:"sha512"`
	Size      int64      `json:"size_bytes"`
	Primary   bool       `json:"primary"`
}

// fetcher takes files over from Modrinth. They pass the same quarantine, scan and review
// as an upload.
type fetcher struct {
	store     *store
	origin    string // the only place anything is fetched from
	maxUpload int64
	http      *http.Client
}

func newFetcher(s *store, origin string, maxUpload int64) fetcher {
	return fetcher{s, origin, maxUpload, &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error {
		return errors.New("redirected") // could lead to a server of ours
	}}}
}

func (f fetcher) fetch(ctx context.Context, tx pgx.Tx, e event.Envelope) error {
	var d fetchData
	if err := json.Unmarshal(e.Data, &d); err != nil {
		return fmt.Errorf("decode %s: %w", e.Type, err)
	}
	// What can never work is left out: the version stays a draft and takes an upload.
	skip := func(why string) error {
		slog.WarnContext(ctx, "not fetched", "url", d.URL, "project", d.ProjectID, "why", why)
		return nil
	}
	from, err := url.Parse(d.URL)
	if err != nil || !strings.HasPrefix(d.URL, f.origin+"/") {
		return skip("not a file of Modrinth")
	}
	types, limit := fileTypes, f.maxUpload
	if d.Purpose != "file" {
		types, limit, d.Filename = imageTypes, min(maxImage, f.maxUpload), path.Base(from.Path)
	}
	if err := filename(d.Filename, types); err != nil {
		return skip(err.Error())
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, d.URL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "ModKitsu")
	res, err := f.http.Do(req)
	if err != nil {
		return fmt.Errorf("fetch: %w", err)
	}
	defer func() { _ = res.Body.Close() }()
	switch {
	case res.StatusCode == http.StatusNotFound:
		return skip("gone")
	case res.StatusCode != http.StatusOK:
		return fmt.Errorf("fetch %s: status %d", d.URL, res.StatusCode)
	case res.ContentLength < 1 || res.ContentLength > limit:
		return skip("empty or too large")
	}
	u := upload{ID: e.ID, UserID: d.UserID, VersionID: d.VersionID, ProjectID: d.ProjectID,
		Purpose: d.Purpose, Filename: d.Filename, Size: res.ContentLength, Primary: d.Primary}
	body, contentType := io.Reader(res.Body), ""
	if d.Purpose != "file" {
		data, err := io.ReadAll(res.Body) // at most maxImage, see above
		if err != nil {
			return fmt.Errorf("fetch: %w", err)
		}
		var ok bool
		if contentType, ok = checkImage(d.Filename, data); !ok {
			return skip("not a plain image")
		}
		body = bytes.NewReader(data)
	}
	h := sha512.New()
	staging := "staging/" + e.ID.String()
	defer func() { _ = f.store.remove(context.WithoutCancel(ctx), f.store.quarantine, staging) }()
	if _, err := f.store.client.PutObject(ctx, f.store.quarantine, staging, io.TeeReader(body, h), u.Size, minio.PutObjectOptions{}); err != nil {
		return fmt.Errorf("store %s: %w", staging, err)
	}
	sum := hex.EncodeToString(h.Sum(nil))
	if d.Purpose == "file" && sum != d.SHA512 {
		return fmt.Errorf("fetch %s: not the file Modrinth described", d.URL)
	}
	// Asked for before the account was deleted: the file stays, under nobody's id.
	if gone, err := event.Erased(ctx, tx, u.UserID); err != nil {
		return err
	} else if gone {
		u.UserID = uuid.New()
	}
	if _, err := tx.Exec(ctx, `INSERT INTO uploads (id, user_id, version_id, project_id, purpose, filename, size_bytes, is_primary)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`, u.ID, u.UserID, u.VersionID, u.ProjectID, u.Purpose, u.Filename, u.Size, u.Primary); err != nil {
		return err
	}
	if err := f.store.copy(ctx, staging, f.store.quarantine, "blobs/"+sum, nil); err != nil {
		return err
	}
	_, err = f.store.keep(ctx, tx, u, staging, sum, contentType)
	return err
}
