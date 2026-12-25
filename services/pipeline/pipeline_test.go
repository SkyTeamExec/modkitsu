// Package pipeline_test runs catalog, file and moderation together and plays
// the message broker between them, so that it decides the order of delivery.
package pipeline_test

import (
	"context"
	"crypto/rand"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"fmt"
	mrand "math/rand/v2"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
	"github.com/nats-io/nats.go/jetstream"

	"github.com/UnknowUser0/modkitsu/platform/auth"
	"github.com/UnknowUser0/modkitsu/platform/event"
	"github.com/UnknowUser0/modkitsu/platform/testkit"
	"github.com/UnknowUser0/modkitsu/platform/testkit/svctest"
)

const (
	rounds = 30
	steps  = 60

	reviewRequested  = "catalog.review.requested.v1"
	versionPublished = "catalog.version.published.v1"
	projectHidden    = "catalog.project.hidden.v1"
	decisionMade     = "moderation.decision.made.v1"
	scanCompleted    = "scan.completed.v1"
	hashUnblocked    = "scan.hash.unblocked.v1"
)

var consumers = map[string][]string{
	reviewRequested:  {"moderation"},
	versionPublished: {"file"},
	projectHidden:    {"file"},
	decisionMade:     {"catalog", "file"},
	scanCompleted:    {"moderation", "catalog", "file"},
	hashUnblocked:    {"moderation", "catalog", "file"},
}

type svc struct {
	url  string
	pool *pgxpool.Pool
	js   jetstream.JetStream
	seen []uuid.UUID // outbox rows already taken
}

type message struct {
	to      string
	id      uuid.UUID
	subject string
	payload []byte
}

type world struct {
	t       *testing.T
	rng     *mrand.Rand
	svc     map[string]*svc
	s3      *minio.Client
	pending []message
}

func freeAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	return ln.Addr().String()
}

// start builds the three services and runs each with its own database and NATS.
func start(t *testing.T, seed uint64) *world {
	t.Helper()
	ctx := context.Background()
	bin := t.TempDir()
	build := exec.Command("go", "build", "-o", bin+string(filepath.Separator), "../catalog", "../file", "../moderation")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	redisURL, _ := testkit.Redis(t)
	identity := svctest.Identity(t)
	s3 := testkit.S3(t)
	client, err := minio.New(strings.TrimPrefix(s3, "http://"),
		&minio.Options{Creds: credentials.NewStaticV4(testkit.S3AccessKey, testkit.S3SecretKey, "")})
	if err != nil {
		t.Fatal(err)
	}
	w := &world{t: t, rng: mrand.New(mrand.NewPCG(seed, seed)), svc: map[string]*svc{}, s3: client}
	catalogGRPC := freeAddr(t)
	for _, name := range []string{"catalog", "file", "moderation"} {
		natsURL, _, _ := testkit.NATS(t)
		database := testkit.Postgres(t)
		runtime := testkit.AsRole(t, database)
		addr, grpcAddr := freeAddr(t), freeAddr(t)
		if name == "catalog" {
			grpcAddr = catalogGRPC
		}
		env := append(os.Environ(), "DATABASE_URL="+database, "DATABASE_RUNTIME_ROLE="+testkit.Role, "NATS_URL="+natsURL, "HTTP_ADDR="+addr, "GRPC_ADDR="+grpcAddr,
			"REDIS_URL="+redisURL, "IDENTITY_ADDR="+identity, "CATALOG_ADDR="+catalogGRPC, "TRUSTED_PROXY_HOPS=1",
			"PUBLIC_FILES_URL=https://files.example.test", "S3_ENDPOINT="+s3, "S3_ACCESS_KEY="+testkit.S3AccessKey,
			"S3_SECRET_KEY="+testkit.S3SecretKey, "S3_QUARANTINE_BUCKET=quarantine", "S3_PUBLIC_BUCKET=public")
		command := func(arg string) *exec.Cmd {
			c := exec.Command(filepath.Join(bin, name), arg)
			c.Env = env
			if arg != "migrate" {
				c.Env = append(env, "DATABASE_URL="+runtime) // the last one wins
			}
			return c
		}
		setup := []string{"migrate"}
		if name == "file" {
			setup = append(setup, "setup-storage")
		}
		for _, arg := range setup {
			if out, err := command(arg).CombinedOutput(); err != nil {
				t.Fatalf("%s %s: %v\n%s", name, arg, err, out)
			}
		}
		log, err := os.Create(filepath.Join(bin, name+".log"))
		if err != nil {
			t.Fatal(err)
		}
		serve := command("serve")
		serve.Stdout, serve.Stderr = log, log
		if err := serve.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			_ = serve.Process.Kill()
			_ = serve.Wait()
			if t.Failed() {
				out, _ := os.ReadFile(log.Name())
				var errs []string
				for _, l := range strings.Split(string(out), "\n") {
					if strings.Contains(l, `"ERROR"`) {
						errs = append(errs, l)
					}
				}
				t.Logf("%s errors:\n%s", name, strings.Join(errs[max(0, len(errs)-10):], "\n"))
			}
			_ = log.Close()
		})
		pool, err := pgxpool.New(ctx, database)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(pool.Close)
		nc, js, err := event.Connect(natsURL)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(nc.Close)
		var subjects []string
		for subject, to := range consumers {
			if slices.Contains(to, name) {
				subjects = append(subjects, subject)
			}
		}
		s := &svc{url: "http://" + addr, pool: pool, js: js}
		w.svc[name] = s
		svctest.Eventually(t, name+" to serve", func() bool {
			res, err := http.Get(s.url + "/readyz")
			if err != nil {
				return false
			}
			_ = res.Body.Close()
			return res.StatusCode == 200 && event.EnsureStreams(ctx, js, subjects) == nil
		})
	}
	return w
}

func (w *world) exec(service, sql string, args ...any) {
	w.t.Helper()
	if _, err := w.svc[service].pool.Exec(context.Background(), sql, args...); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) strings(service, sql string, args ...any) []string {
	w.t.Helper()
	rows, _ := w.svc[service].pool.Query(context.Background(), sql, args...)
	out, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		w.t.Fatal(err)
	}
	return out
}

func (w *world) send(subject string, id uuid.UUID, payload []byte) {
	for _, to := range consumers[subject] {
		w.pending = append(w.pending, message{to, id, subject, payload})
	}
}

// emit is an event of the scanner, which the test stands in for.
func (w *world) emit(subject string, data any) {
	raw, _ := json.Marshal(data)
	id := uuid.New()
	payload, _ := json.Marshal(event.Envelope{ID: id, Type: subject, OccurredAt: time.Now().UTC(), Data: raw})
	w.send(subject, id, payload)
}

// collect takes what the services put in their outboxes.
func (w *world) collect() {
	w.t.Helper()
	for _, s := range w.svc {
		rows, _ := s.pool.Query(context.Background(),
			"SELECT id, subject, payload FROM outbox WHERE NOT id = ANY($1) ORDER BY id", append([]uuid.UUID{}, s.seen...))
		var id uuid.UUID
		var subject string
		var payload []byte
		if _, err := pgx.ForEachRow(rows, []any{&id, &subject, &payload}, func() error {
			s.seen = append(s.seen, id)
			w.send(subject, id, slices.Clone(payload))
			return nil
		}); err != nil {
			w.t.Fatal(err)
		}
	}
}

// deliver hands one pending message, any of them, to its consumer and waits
// until it is handled. Sometimes the message stays and comes again later.
func (w *world) deliver() {
	w.t.Helper()
	if len(w.pending) == 0 {
		return
	}
	i := w.rng.IntN(len(w.pending))
	m := w.pending[i]
	if w.rng.IntN(5) > 0 {
		w.pending = slices.Delete(w.pending, i, i+1)
	}
	s := w.svc[m.to]
	if _, err := s.js.Publish(context.Background(), m.subject, m.payload); err != nil {
		w.t.Fatal(err)
	}
	for end := time.Now().Add(30 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		var done bool
		if err := s.pool.QueryRow(context.Background(),
			"SELECT EXISTS (SELECT 1 FROM processed_events WHERE consumer = $1 AND event_id = $2)", m.to, m.id).Scan(&done); err != nil {
			w.t.Fatal(err)
		}
		if done {
			break
		}
		if time.Now().After(end) {
			w.t.Fatalf("%s never handled %s %s", m.to, m.subject, m.payload)
		}
	}
	w.collect()
}

// call makes an API request; refusals are part of the game, failures are not.
func (w *world) call(c svctest.Caller, service, path, body string) svctest.Response {
	w.t.Helper()
	ip := fmt.Sprintf("10.%d.%d.%d", w.rng.IntN(250), w.rng.IntN(250), w.rng.IntN(250))
	r := svctest.Do(w.t, &c, "POST", w.svc[service].url+path, body, "X-Forwarded-For", ip)
	if r.Status >= 500 {
		w.t.Fatalf("%s = %d %s", path, r.Status, r.Raw)
	}
	w.collect()
	return r
}

func pick[T any](w *world, v []T) (T, bool) {
	var zero T
	if len(v) == 0 {
		return zero, false
	}
	return v[w.rng.IntN(len(v))], true
}

type scenario struct {
	project  uuid.UUID
	versions []uuid.UUID
	hashes   []string
	blocked  map[string]bool // what the scanner's block list holds
	owner    svctest.Caller
}

// setup makes a public project with two versions that share a file, submitted.
func (w *world) setup(round int) scenario {
	w.t.Helper()
	sc := scenario{project: uuid.New(), owner: svctest.NewCaller(auth.RoleUser), blocked: map[string]bool{}}
	w.exec("catalog", `INSERT INTO projects (id, slug, type, title, summary, license, visibility)
		VALUES ($1, $2, 'mod', 'T', 'S', 'MIT', 'public')`, sc.project, "p-"+strconv.Itoa(round))
	w.exec("catalog", "INSERT INTO project_members (project_id, user_id, role, share_bps, accepted) VALUES ($1, $2, 'owner', 10000, true)",
		sc.project, sc.owner.ID)
	if round%3 > 0 { // an established creator, whose clean files publish unaided
		for i := range 10 {
			w.exec("catalog", `INSERT INTO versions (id, project_id, author_id, version_number, channel, side, status)
				VALUES ($1, $2, $3, $4, 'release', 'both', 'withdrawn')`, uuid.New(), sc.project, sc.owner.ID, "0.0."+strconv.Itoa(i))
			w.exec("catalog", "UPDATE versions SET status = 'published' WHERE project_id = $1", sc.project)
		}
	}
	old := w.strings("catalog", "SELECT id::text FROM versions WHERE project_id = $1", sc.project)
	for range 3 {
		b := make([]byte, 16)
		_, _ = rand.Read(b)
		sum := sha512.Sum512(b)
		sha := hex.EncodeToString(sum[:])
		sc.hashes = append(sc.hashes, sha)
		w.exec("file", "INSERT INTO blobs (sha512, size_bytes) VALUES ($1, 16)", sha)
		if _, err := w.s3.PutObject(context.Background(), "quarantine", "blobs/"+sha, strings.NewReader(string(b)), 16,
			minio.PutObjectOptions{}); err != nil {
			w.t.Fatal(err)
		}
	}
	for n, files := range [][]string{sc.hashes[:2], sc.hashes[1:]} {
		v := uuid.New()
		sc.versions = append(sc.versions, v)
		w.exec("catalog", `INSERT INTO versions (id, project_id, author_id, version_number, channel, side, status)
			VALUES ($1, $2, $3, $4, 'release', 'both', 'draft')`, v, sc.project, sc.owner.ID, "1.0."+strconv.Itoa(n))
		for i, sha := range files {
			w.exec("catalog", `INSERT INTO version_files (version_id, sha512, filename, size_bytes, uploader_id, is_primary)
				VALUES ($1, $2, 'a.jar', 16, $3, $4)`, v, sha, sc.owner.ID, i == 0)
			w.exec("file", `INSERT INTO uploads (id, user_id, version_id, project_id, purpose, filename, size_bytes, sha512, status)
				VALUES ($1, $2, $3, $4, 'file', 'a.jar', 16, $5, 'completed')`, uuid.New(), sc.owner.ID, v, sc.project, sha)
		}
		if r := w.call(sc.owner, "catalog", "/v1/versions/"+v.String()+"/submit", ""); r.Status != 200 {
			w.t.Fatalf("submit = %d %s (old versions %d)", r.Status, r.Raw, len(old))
		}
	}
	return sc
}

func (w *world) scan(sc scenario, sha string) {
	verdict := "clean"
	switch n := w.rng.IntN(10); {
	case sc.blocked[sha] || n == 0:
		verdict, sc.blocked[sha] = "malicious", true
	case n < 3:
		verdict = "suspicious"
	}
	w.emit(scanCompleted, map[string]any{"sha512": sha, "verdict": verdict, "findings": []any{}})
}

// act does one thing a scanner, user or moderator might do.
func (w *world) act(sc scenario, mod, second svctest.Caller) {
	w.t.Helper()
	body := func(decision string) string { return `{"decision":"` + decision + `","reason":"because"}` }
	switch w.rng.IntN(7) {
	case 0, 1:
		sha, _ := pick(w, sc.hashes)
		w.scan(sc, sha)
	case 2: // an operator lifts a false positive
		sha, _ := pick(w, sc.hashes)
		if sc.blocked[sha] {
			sc.blocked[sha] = false
			w.emit(hashUnblocked, map[string]string{"sha512": sha})
		}
	case 3:
		items := w.strings("moderation", "SELECT id::text FROM review_items WHERE project_id = $1 AND status = 'open' ORDER BY id", sc.project)
		if id, ok := pick(w, items); ok {
			d, _ := pick(w, []string{"approve", "approve", "approve", "reject", "hide"})
			w.call(mod, "moderation", "/v1/moderation/items/"+id+"/decision", body(d))
		}
	case 4:
		v, _ := pick(w, sc.versions)
		w.call(svctest.NewCaller(auth.RoleUser), "moderation", "/v1/reports",
			`{"project_id":"`+sc.project.String()+`","version_id":"`+v.String()+`","reason":"bad"}`)
	case 5, 6:
		open := w.strings("moderation", `SELECT id::text FROM decisions d WHERE project_id = $1 AND decision IN ('rejected','hidden')
			AND NOT EXISTS (SELECT 1 FROM appeals a WHERE a.decision_id = d.id) ORDER BY id`, sc.project)
		if id, ok := pick(w, open); ok {
			if r := w.call(sc.owner, "moderation", "/v1/moderation/decisions/"+id+"/appeal", `{"reason":"please"}`); r.Status == 201 {
				w.call(second, "moderation", "/v1/moderation/appeals/"+r.S("id")+"/decision", body("accept"))
			}
		}
	}
}

// check asserts that a file is public if and only if catalog has it in a
// published version, every verdict of that version is known and not malicious,
// and the project is not hidden.
func (w *world) check(sc scenario, round int) (public int) {
	w.t.Helper()
	for i, sha := range sc.hashes {
		want := w.strings("catalog", `SELECT EXISTS (SELECT 1 FROM versions v JOIN projects p ON p.id = v.project_id
			JOIN version_files f ON f.version_id = v.id
			WHERE f.sha512 = $1 AND v.status = 'published' AND p.visibility <> 'hidden' AND NOT EXISTS
				(SELECT 1 FROM version_files b WHERE b.version_id = v.id AND b.verdict NOT IN ('clean','suspicious')))::text`, sha)[0] == "true"
		_, err := w.s3.StatObject(context.Background(), "public", sha, minio.StatObjectOptions{})
		if err != nil && minio.ToErrorResponse(err).StatusCode != http.StatusNotFound {
			w.t.Fatal(err)
		}
		if got := err == nil; got != want {
			w.t.Errorf("round %d file %d: public = %v, want %v\ncatalog: %v\nmoderation: %v", round, i, got, want,
				w.strings("catalog", `SELECT v.version_number || ' ' || v.status || ' ' || p.visibility || ' ' || string_agg(left(f.sha512, 6) || ':' || f.verdict, ',' ORDER BY f.sha512)
					FROM versions v JOIN projects p ON p.id = v.project_id JOIN version_files f ON f.version_id = v.id WHERE p.id = $1 GROUP BY v.id, p.id`, sc.project),
				w.strings("moderation", "SELECT decision || ' ' || coalesce(version_id::text, '') FROM decisions WHERE project_id = $1 ORDER BY id", sc.project))
		}
		if want {
			public++
		}
	}
	return public
}

// Whatever the order, lateness and repetition of events, only what is published,
// judged harmless and not hidden is public once all of them have arrived.
func TestPublicFilesMatchPublishedVersions(t *testing.T) {
	seed := uint64(time.Now().UnixNano())
	if s := os.Getenv("PIPELINE_SEED"); s != "" {
		seed, _ = strconv.ParseUint(s, 10, 64)
	}
	t.Logf("PIPELINE_SEED=%d", seed)
	w := start(t, seed)
	mod, second := svctest.NewCaller(auth.RoleModerator), svctest.NewCaller(auth.RoleModerator)
	public := 0
	for round := range rounds {
		sc := w.setup(round)
		for range steps {
			if w.rng.IntN(5) < 3 {
				w.deliver()
			} else {
				w.act(sc, mod, second)
			}
		}
		for len(w.pending) > 0 {
			w.deliver()
		}
		public += w.check(sc, round)
		if t.Failed() {
			return
		}
	}
	t.Logf("%d of %d files public", public, rounds*3)
	// A run in which nothing was ever public would prove nothing.
	if public == 0 || public == rounds*3 {
		t.Errorf("%d of %d files public", public, rounds*3)
	}
}
