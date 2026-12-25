package main

import (
	"context"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/minio/minio-go/v7"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	catalogv1 "github.com/UnknowUser0/modkitsu/api/proto/catalog/v1"
	"github.com/UnknowUser0/modkitsu/platform/auth"
	"github.com/UnknowUser0/modkitsu/platform/event"
	"github.com/UnknowUser0/modkitsu/platform/testkit"
	"github.com/UnknowUser0/modkitsu/platform/testkit/svctest"
)

const limit = 1 << 10

// fakeCatalog answers for one version and one project.
type fakeCatalog struct {
	catalogv1.UnimplementedCatalogServiceServer
	project, version uuid.UUID

	mu    sync.Mutex
	roles map[string]string // by user id
	open  bool
}

func (f *fakeCatalog) AuthorizeUpload(_ context.Context, r *catalogv1.AuthorizeUploadRequest) (*catalogv1.AuthorizeUploadResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	version := r.GetVersionId() != ""
	if (version && r.GetVersionId() != f.version.String()) || (!version && r.GetProjectId() != f.project.String()) || f.roles[r.UserId] == "" {
		return nil, status.Error(codes.NotFound, "no")
	}
	if role := f.roles[r.UserId]; role == "viewer" || (!version && role == "uploader") {
		return nil, status.Error(codes.PermissionDenied, "no")
	}
	if !f.open {
		return nil, status.Error(codes.FailedPrecondition, "no")
	}
	return &catalogv1.AuthorizeUploadResponse{ProjectId: f.project.String()}, nil
}

func (f *fakeCatalog) setOpen(open bool) { f.mu.Lock(); f.open = open; f.mu.Unlock() }

type app struct {
	svctest.Running
	catalog *fakeCatalog
	store   *store

	viewer, uploader, maintainer *svctest.Caller
}

func start(t *testing.T) app {
	t.Helper()
	redisURL, _ := testkit.Redis(t)
	cat := &fakeCatalog{project: uuid.New(), version: uuid.New(), roles: map[string]string{}, open: true}
	a := app{catalog: cat}
	for role, dst := range map[string]**svctest.Caller{"viewer": &a.viewer, "uploader": &a.uploader, "maintainer": &a.maintainer} {
		c := svctest.NewCaller(auth.RoleUser)
		*dst, cat.roles[c.ID.String()] = &c, role
	}
	s := settings{
		Env:         auth.Env{IdentityAddr: svctest.Identity(t), RedisURL: redisURL, PerIP: 100000, PerCaller: 100000},
		CatalogAddr: svctest.GRPC(t, func(g *grpc.Server) { catalogv1.RegisterCatalogServiceServer(g, cat) }),
		MaxUpload:   limit,
		S3: s3Settings{Endpoint: testkit.S3(t), AccessKey: testkit.S3AccessKey, SecretKey: testkit.S3SecretKey,
			Quarantine: "quarantine", Public: "public"},
	}
	var err error
	if a.store, err = newStore(s.S3); err != nil {
		t.Fatal(err)
	}
	if err := a.store.setup(context.Background()); err != nil {
		t.Fatal(err)
	}
	// Setting up twice must work: compose runs it on every start.
	if err := a.store.setup(context.Background()); err != nil {
		t.Fatal(err)
	}
	def, err := newService(s)
	if err != nil {
		t.Fatal(err)
	}
	a.Running = svctest.Service(t, def)
	return a
}

func (a app) want(t *testing.T, c *svctest.Caller, method, path, body string, status int, code string, header ...string) svctest.Response {
	t.Helper()
	return svctest.Want(t, c, method, a.URL+path, body, status, code, header...)
}

func (a app) uploads() string { return "/v1/versions/" + a.catalog.version.String() + "/uploads" }

func sum(s string) string {
	h := sha512.Sum512([]byte(s))
	return hex.EncodeToString(h[:])
}

func sizeBody(name string, size int) string {
	b, _ := json.Marshal(map[string]any{"filename": name, "size_bytes": size})
	return string(b)
}

// put sends data to a presigned URL as a browser would.
func put(t *testing.T, r svctest.Response, data string) int {
	t.Helper()
	req, err := http.NewRequest("PUT", r.S("url"), strings.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range r.Body["headers"].(map[string]any) {
		if k != "Content-Length" {
			req.Header.Set(k, v.(string))
		}
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	return res.StatusCode
}

// begin requests an upload of data and performs it.
func (a app) begin(t *testing.T, c *svctest.Caller, name, data string) svctest.Response {
	t.Helper()
	r := a.want(t, c, "POST", a.uploads(), sizeBody(name, len(data)), 201, "")
	if code := put(t, r, data); code != 200 {
		t.Fatalf("PUT = %d", code)
	}
	return r
}

func get(t *testing.T, url string) (int, string, http.Header) {
	t.Helper()
	res, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b), res.Header
}

func (a app) public(key string) string  { return a.store.endpoint + "/public/" + key }
func (a app) private(key string) string { return a.store.endpoint + "/quarantine/" + key }

func (a app) events(t *testing.T, subject string) string {
	t.Helper()
	return a.Str(t, "SELECT coalesce(string_agg(payload->>'data', ' '), '') FROM outbox WHERE subject = $1", subject)
}

func read(s *store, key string) (string, error) {
	obj, err := s.client.GetObject(context.Background(), s.quarantine, key, minio.GetObjectOptions{})
	if err != nil {
		return "", err
	}
	defer func() { _ = obj.Close() }()
	b, err := io.ReadAll(obj)
	return string(b), err
}

func TestUploadRulesAndRoles(t *testing.T) {
	a := start(t)
	stranger := svctest.NewCaller(auth.RoleAdmin)
	for _, c := range []struct {
		who    *svctest.Caller
		status int
	}{{nil, 401}, {&stranger, 404}, {a.viewer, 403}, {a.uploader, 201}, {a.maintainer, 201}} {
		a.want(t, c.who, "POST", a.uploads(), sizeBody("a.jar", 1), c.status, "")
	}
	images := "/v1/projects/" + a.catalog.project.String() + "/uploads"
	image := `{"filename":"i.png","size_bytes":10,"purpose":"icon"}`
	for _, c := range []struct {
		who    *svctest.Caller
		status int
	}{{nil, 401}, {&stranger, 404}, {a.viewer, 403}, {a.uploader, 403}, {a.maintainer, 201}} {
		a.want(t, c.who, "POST", images, image, c.status, "")
	}
	a.want(t, a.uploader, "POST", "/v1/versions/"+uuid.NewString()+"/uploads", sizeBody("a.jar", 1), 404, "")

	token := *a.uploader
	token.Token, token.Scopes = true, []string{auth.ScopeProjectWrite}
	a.want(t, &token, "POST", a.uploads(), sizeBody("a.jar", 1), 403, "insufficient_scope")

	for _, name := range []string{"", ".jar", "..", "a.exe", "a.jar.sh", "../a.jar", "x/a.jar", `x\a.jar`, "a\u0000.jar", "a\n.jar",
		"a\u202e.jar", strings.Repeat("a", 252) + ".jar"} {
		if r := svctest.Do(t, a.uploader, "POST", a.URL+a.uploads(), sizeBody(name, 1)); r.Status != 422 {
			t.Errorf("filename %q = %d %s", name, r.Status, r.Raw)
		}
	}
	a.want(t, a.uploader, "POST", a.uploads(), sizeBody("big.jar", limit+1), 422, "invalid_size")
	a.want(t, a.uploader, "POST", a.uploads(), sizeBody("none.jar", 0), 422, "invalid_size")
	a.want(t, a.maintainer, "POST", images, `{"filename":"i.svg","size_bytes":10,"purpose":"icon"}`, 422, "invalid_filename")
	a.want(t, a.maintainer, "POST", images, `{"filename":"i.png","size_bytes":10,"purpose":"banner"}`, 422, "invalid_purpose")

	r := a.want(t, a.uploader, "POST", a.uploads(), sizeBody("k.jar", 5), 201, "", "Idempotency-Key", "k")
	if again := a.want(t, a.uploader, "POST", a.uploads(), sizeBody("k.jar", 5), 200, "", "Idempotency-Key", "k"); again.S("id") != r.S("id") {
		t.Error("replay made another upload")
	}
	a.want(t, a.uploader, "POST", a.uploads(), sizeBody("other.jar", 5), 409, "idempotency_conflict", "Idempotency-Key", "k")

	a.catalog.setOpen(false)
	a.want(t, a.uploader, "POST", a.uploads(), sizeBody("a.jar", 1), 409, "uploads_closed")
	a.catalog.setOpen(true)

	a.Exec(t, `INSERT INTO uploads (id, user_id, version_id, project_id, purpose, filename, size_bytes)
		SELECT uuidv7(), $1, $2, $3, 'file', 'x.jar', 1 FROM generate_series(1, 20)`,
		a.maintainer.ID, a.catalog.version, a.catalog.project)
	a.want(t, a.maintainer, "POST", a.uploads(), sizeBody("a.jar", 1), 409, "too_many_uploads")
}

func TestUploadStaysInQuarantine(t *testing.T) {
	a := start(t)
	data := "PK\x03\x04 pretend jar"
	r := a.want(t, a.uploader, "POST", a.uploads(), sizeBody("mod.jar", len(data)), 201, "")
	complete := "/v1/uploads/" + r.S("id") + "/complete"
	a.want(t, a.uploader, "POST", complete, "", 409, "not_uploaded")
	// The signature binds the declared size.
	if code := put(t, r, data+"more"); code < 400 {
		t.Errorf("larger PUT = %d", code)
	}
	if code := put(t, r, data); code != 200 {
		t.Fatalf("PUT = %d", code)
	}
	// Someone else's upload does not exist.
	a.want(t, a.maintainer, "POST", complete, "", 404, "")
	done := a.want(t, a.uploader, "POST", complete, "", 200, "")
	if done.S("sha512") != sum(data) || done.S("status") != "completed" {
		t.Fatalf("complete = %s", done.Raw)
	}
	a.want(t, a.uploader, "POST", complete, "", 200, "")
	events := a.events(t, fileUploaded)
	if strings.Count(events, sum(data)) != 1 || !strings.Contains(events, a.catalog.version.String()) {
		t.Errorf("events = %q", events)
	}
	// Nothing is reachable without credentials, in either bucket.
	for _, url := range []string{a.private("blobs/" + sum(data)), a.private("uploads/" + r.S("id")), a.public(sum(data))} {
		if code, _, _ := get(t, url); code == 200 {
			t.Errorf("%s is public", url)
		}
	}
	// The upload URL still works, but cannot change what was hashed.
	if code := put(t, r, strings.ToUpper(data)); code != 200 {
		t.Fatalf("PUT = %d", code)
	}
	if got, err := read(a.store, "blobs/"+sum(data)); err != nil || got != data {
		t.Errorf("blob = %q %v", got, err)
	}

	// Losing the role or a submitted version stops completion.
	r = a.begin(t, a.uploader, "two.jar", "two")
	a.catalog.setOpen(false)
	a.want(t, a.uploader, "POST", "/v1/uploads/"+r.S("id")+"/complete", "", 409, "uploads_closed")
	a.catalog.setOpen(true)

	// An object of another size than declared is refused.
	r = a.begin(t, a.uploader, "three.jar", "three")
	a.Exec(t, "UPDATE uploads SET size_bytes = 4 WHERE id = $1", r.S("id"))
	a.want(t, a.uploader, "POST", "/v1/uploads/"+r.S("id")+"/complete", "", 422, "wrong_size")
	a.want(t, a.uploader, "POST", "/v1/uploads/"+r.S("id")+"/complete", "", 409, "upload_rejected")

	a.Exec(t, "INSERT INTO blobs (sha512, size_bytes, blocked) VALUES ($1, 3, true)", sum("bad"))
	r = a.begin(t, a.uploader, "bad.jar", "bad")
	a.want(t, a.uploader, "POST", "/v1/uploads/"+r.S("id")+"/complete", "", 422, "blocked_file")
	if strings.Contains(a.events(t, fileUploaded), sum("bad")) {
		t.Error("blocked file was announced")
	}

	r = a.begin(t, a.uploader, "late.jar", "late")
	a.Exec(t, "UPDATE uploads SET created_at = now() - interval '25 hours' WHERE id = $1", r.S("id"))
	a.want(t, a.uploader, "POST", "/v1/uploads/"+r.S("id")+"/complete", "", 409, "upload_expired")
}

func TestImages(t *testing.T) {
	a := start(t)
	images := "/v1/projects/" + a.catalog.project.String() + "/uploads"
	up := func(data, purpose string) string {
		b, _ := json.Marshal(map[string]any{"filename": "i.png", "size_bytes": len(data), "purpose": purpose})
		r := a.want(t, a.maintainer, "POST", images, string(b), 201, "")
		put(t, r, data)
		return "/v1/uploads/" + r.S("id") + "/complete"
	}
	// The content decides, not the name.
	a.want(t, a.maintainer, "POST", up(`<svg xmlns="http://www.w3.org/2000/svg"/>`, "icon"), "", 422, "invalid_image")
	png := "\x89PNG\r\n\x1a\n0000"
	a.want(t, a.maintainer, "POST", up(png, "gallery"), "", 200, "")
	code, body, header := get(t, a.public("img/"+sum(png)))
	if code != 200 || body != png || header.Get("Content-Type") != "image/png" {
		t.Errorf("image = %d %q %s", code, body, header.Get("Content-Type"))
	}
	if !strings.Contains(a.events(t, imageUploaded), `"purpose": "gallery"`) || a.events(t, fileUploaded) != "" {
		t.Errorf("events = %q", a.events(t, imageUploaded))
	}
}

// send delivers an event as catalog would.
func (a app) send(t *testing.T, subject string, at time.Time, data any) {
	t.Helper()
	nc, js, err := event.Connect(a.NATSURL)
	if err != nil {
		t.Fatal(err)
	}
	defer nc.Close()
	raw, _ := json.Marshal(data)
	id := uuid.New()
	msg, _ := json.Marshal(event.Envelope{ID: id, Type: subject, OccurredAt: at, Data: raw})
	svctest.Eventually(t, "publish "+subject, func() bool {
		_, err := js.Publish(context.Background(), subject, msg)
		return err == nil
	})
	svctest.Eventually(t, "consume "+subject, func() bool {
		return a.Str(t, "SELECT count(*)::text FROM processed_events WHERE event_id = $1", id) == "1"
	})
}

func TestPublishAndHide(t *testing.T) {
	a := start(t)
	upload := func(data string) string {
		r := a.begin(t, a.uploader, "mod.jar", data)
		a.want(t, a.uploader, "POST", "/v1/uploads/"+r.S("id")+"/complete", "", 200, "")
		return sum(data)
	}
	shared, own, never := upload("shared"), upload("own"), upload("never published")
	p1, p2, v1, v2 := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	published := func(at time.Time, project, version uuid.UUID, hashes ...string) {
		d := publishedData{ProjectID: project, VersionID: version}
		for _, h := range hashes {
			d.Files = append(d.Files, publishedFile{SHA512: h, Filename: "Mod ü.jar"})
		}
		a.send(t, versionPublished, at, d)
	}
	now := time.Now()
	published(now, p1, v1, shared, own)
	published(now, p2, v2, shared)
	code, body, header := get(t, a.public(own))
	if code != 200 || body != "own" || !strings.HasPrefix(header.Get("Content-Disposition"), "attachment") ||
		header.Get("Content-Type") != "application/octet-stream" {
		t.Fatalf("published = %d %q %v", code, body, header)
	}
	if code, _, _ := get(t, a.public(never)); code == 200 {
		t.Error("unpublished file is public")
	}

	a.send(t, projectHidden, now.Add(time.Second), map[string]any{"project_id": p1})
	if code, _, _ := get(t, a.public(own)); code == 200 {
		t.Error("hidden project's file is still public")
	}
	if code, _, _ := get(t, a.public(shared)); code != 200 {
		t.Error("file of a visible project was removed")
	}
	// A late redelivery of the old publication changes nothing.
	published(now, p1, v1, shared, own)
	if code, _, _ := get(t, a.public(own)); code == 200 {
		t.Error("old event brought a hidden file back")
	}
	a.send(t, projectHidden, now.Add(time.Second), map[string]any{"project_id": p2})
	if code, _, _ := get(t, a.public(shared)); code == 200 {
		t.Error("shared file survived hiding both projects")
	}
	published(now.Add(2*time.Second), p1, v1, shared, own)
	if code, _, _ := get(t, a.public(own)); code != 200 {
		t.Error("restored project's file is missing")
	}
	// A blocked hash is never published.
	a.Exec(t, "UPDATE blobs SET blocked = true WHERE sha512 = $1", never)
	published(now.Add(3*time.Second), p1, uuid.New(), never)
	if code, _, _ := get(t, a.public(never)); code == 200 {
		t.Error("blocked file is public")
	}
}

func TestOpenAPIDocumentsEveryRoute(t *testing.T) {
	var patterns []string
	for _, r := range (&api{}).routes() {
		patterns = append(patterns, r.pattern)
	}
	svctest.Documented(t, patterns...)
}
