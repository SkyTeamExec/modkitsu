package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	catalogv1 "github.com/UnknowUser0/modkitsu/api/proto/catalog/v1"
	communityv1 "github.com/UnknowUser0/modkitsu/api/proto/community/v1"
	"github.com/UnknowUser0/modkitsu/platform/auth"
	"github.com/UnknowUser0/modkitsu/platform/event"
	"github.com/UnknowUser0/modkitsu/platform/testkit"
	"github.com/UnknowUser0/modkitsu/platform/testkit/svctest"
)

// world is what catalog and community know: one public and one draft project.
type world struct {
	public, draft, version          uuid.UUID
	members, followers, downloaders []string
	broken                          atomic.Bool // followers after the first page cannot be listed
	restarts                        atomic.Int32
}

type fakeCatalog struct {
	catalogv1.UnimplementedCatalogServiceServer
	*world
}

func (f fakeCatalog) GetProjectAccess(_ context.Context, r *catalogv1.GetProjectAccessRequest) (*catalogv1.ProjectAccess, error) {
	visibility := map[string]string{f.public.String(): "public", f.draft.String(): "draft"}[r.ProjectId]
	if visibility == "" {
		return nil, status.Error(codes.NotFound, "no")
	}
	out := &catalogv1.ProjectAccess{Slug: "deep-dread", Title: "Deep Dread", Visibility: visibility, MemberIds: f.members}
	if r.VersionId != "" {
		out.VersionNumber = "2.0.0"
	}
	return out, nil
}

// after returns the ids past cursor, one at a time, so that paging is exercised.
func after(ids []string, cursor string) []string {
	sorted := slices.Sorted(slices.Values(ids))
	for _, id := range sorted {
		if id > cursor {
			return []string{id}
		}
	}
	return nil
}

func (f fakeCatalog) ListDownloaders(_ context.Context, r *catalogv1.ListDownloadersRequest) (*catalogv1.ListDownloadersResponse, error) {
	return &catalogv1.ListDownloadersResponse{UserIds: after(f.downloaders, r.After)}, nil
}

type fakeCommunity struct {
	communityv1.UnimplementedCommunityServiceServer
	*world
}

func (f fakeCommunity) ListFollowers(_ context.Context, r *communityv1.ListFollowersRequest) (*communityv1.ListFollowersResponse, error) {
	if r.After == "" {
		f.restarts.Add(1)
	} else if f.broken.Load() {
		return nil, status.Error(codes.Unavailable, "gone")
	}
	return &communityv1.ListFollowersResponse{UserIds: after(f.followers, r.After)}, nil
}

// fakeNovu answers as the self-hosted API documents:
// POST /v1/events/trigger, DELETE /v2/subscribers/{id}, /v2/workflows.
type fakeNovu struct {
	mu        sync.Mutex
	calls     []call
	failures  int // of the next triggers
	workflows map[string]bool
	smtp      map[string]any
}

type call struct {
	method, path, auth, idempotency string
	body                            map[string]any
}

func (n *fakeNovu) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	n.mu.Lock()
	defer n.mu.Unlock()
	raw, _ := io.ReadAll(r.Body)
	c := call{method: r.Method, path: r.URL.Path, auth: r.Header.Get("Authorization"), idempotency: r.Header.Get("Idempotency-Key")}
	_ = json.Unmarshal(raw, &c.body)
	n.calls = append(n.calls, c)
	switch {
	case c.path == "/v1/auth/login" && c.body["email"] == "novu@example.test" && c.body["password"] == "right":
		_, _ = io.WriteString(w, `{"data":{"token":"a-session"}}`)
	case c.path == "/v1/environments" && c.auth == "Bearer a-session":
		_, _ = io.WriteString(w, `{"data":[{"name":"Development","apiKeys":[{"key":"wrong"}]},{"name":"Production","apiKeys":[{"key":"test-key"}]}]}`)
	case c.auth != "ApiKey test-key":
		w.WriteHeader(http.StatusUnauthorized)
	case r.Method == "POST" && c.path == "/v1/events/trigger":
		if n.failures > 0 {
			n.failures--
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, `{"data":{"acknowledged":true,"status":"processed"}}`)
	case r.Method == "GET" && c.path == "/v1/integrations":
		list := []map[string]any{{"_id": "inbox", "identifier": "novu-inbox"}}
		if n.smtp != nil {
			list = append(list, map[string]any{"_id": "mail", "identifier": n.smtp["identifier"]})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": list})
	case r.Method == "POST" && c.path == "/v1/integrations", r.Method == "PUT" && c.path == "/v1/integrations/mail":
		n.smtp = c.body
	case r.Method == "DELETE" && strings.HasPrefix(c.path, "/v2/subscribers/"):
		w.WriteHeader(http.StatusNotFound) // never seen: that is fine too
	case r.Method == "GET" && strings.HasPrefix(c.path, "/v2/workflows/"):
		if !n.workflows[strings.TrimPrefix(c.path, "/v2/workflows/")] {
			w.WriteHeader(http.StatusNotFound)
		}
	case r.Method == "POST" && c.path == "/v2/workflows":
		n.workflows[c.body["workflowId"].(string)] = true
		w.WriteHeader(http.StatusCreated)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func (n *fakeNovu) made(method, prefix string) (out []call) {
	n.mu.Lock()
	defer n.mu.Unlock()
	for _, c := range n.calls {
		if c.method == method && strings.HasPrefix(c.path, prefix) {
			out = append(out, c)
		}
	}
	return out
}

type app struct {
	svctest.Running
	world   *world
	novu    *fakeNovu
	novuURL string
}

type who = *svctest.Caller

func newUser() who { c := svctest.NewCaller(auth.RoleUser); return &c }

func start(t *testing.T, change ...func(*settings)) app {
	t.Helper()
	redisURL, _ := testkit.Redis(t)
	w := &world{public: uuid.New(), draft: uuid.New(), version: uuid.New()}
	grpcAddr := svctest.GRPC(t, func(s *grpc.Server) {
		catalogv1.RegisterCatalogServiceServer(s, fakeCatalog{world: w})
		communityv1.RegisterCommunityServiceServer(s, fakeCommunity{world: w})
	})
	novu := &fakeNovu{workflows: map[string]bool{}}
	server := httptest.NewServer(novu)
	t.Cleanup(server.Close)
	set := settings{
		Env:         auth.Env{IdentityAddr: svctest.Identity(t), RedisURL: redisURL, PerIP: 100000, PerCaller: 100000},
		CatalogAddr: grpcAddr, CommunityAddr: grpcAddr, WebURL: "https://mods.example.test",
		NovuURL: server.URL, NovuKey: "test-key", RetryDelay: 100 * time.Millisecond,
	}
	for _, f := range change {
		f(&set)
	}
	def, err := newService(set)
	if err != nil {
		t.Fatal(err)
	}
	return app{svctest.Service(t, def), w, novu, server.URL}
}

func (a app) want(t *testing.T, c who, method, path, body string, status int, code string) svctest.Response {
	t.Helper()
	return svctest.Want(t, c, method, a.URL+path, body, status, code)
}

// count says how many notifications of a kind a person has in their inbox.
func (a app) count(t *testing.T, c who, kind string) int {
	t.Helper()
	r := a.want(t, c, "GET", "/v1/me/notifications?limit=100", "", 200, "")
	return strings.Count(r.Raw, `"kind":"`+kind+`"`)
}

func (a app) gets(t *testing.T, c who, kind string, n int) {
	t.Helper()
	svctest.Eventually(t, kind+" to arrive", func() bool { return a.count(t, c, kind) >= n })
	if got := a.count(t, c, kind); got != n {
		t.Fatalf("%d %s notifications, want %d", got, kind, n)
	}
}

// settled waits until n events in all were handled.
func (a app) settled(t *testing.T, n int) {
	t.Helper()
	svctest.Eventually(t, "events to be handled", func() bool {
		// A redelivered event leaves a mark there while it is still being handled.
		return a.Str(t, "SELECT (count(*) >= $1)::text FROM processed_events WHERE consumer NOT LIKE '%!running'", n) == "true"
	})
}

func (a app) published(t *testing.T, project, version uuid.UUID, restored bool) {
	t.Helper()
	a.Publish(t, versionPublished, map[string]any{"project_id": project, "version_id": version, "restored": restored})
}

func allOff(kind string) string {
	return `{"items":[{"kind":"` + kind + `","email":false,"inbox":false}]}`
}

func TestNewVersion(t *testing.T) {
	a := start(t)
	follower, muted, mailed, stranger := newUser(), newUser(), newUser(), newUser()
	a.world.followers = []string{follower.ID.String(), muted.ID.String(), mailed.ID.String()}
	a.want(t, muted, "PUT", "/v1/me/notification-preferences", allOff(kindVersion), 204, "")
	a.want(t, mailed, "PUT", "/v1/me/notification-preferences", `{"items":[{"kind":"new_version","email":true,"inbox":true}]}`, 204, "")
	a.novu.failures = 2

	// Hidden or draft projects and restored versions say nothing.
	a.published(t, a.world.draft, uuid.New(), false)
	a.published(t, a.world.public, uuid.New(), true)
	a.published(t, a.world.public, a.world.version, false)
	a.published(t, a.world.public, a.world.version, false)
	a.settled(t, 4)

	a.gets(t, follower, kindVersion, 1)
	a.gets(t, mailed, kindVersion, 1)
	a.gets(t, muted, kindVersion, 0)
	a.gets(t, stranger, kindVersion, 0)
	r := a.want(t, follower, "GET", "/v1/me/notifications", "", 200, "")
	if !strings.Contains(r.Raw, "Deep Dread 2.0.0 is out") || !strings.Contains(r.Raw, "/projects/deep-dread/") || r.Body["unread"] != 1.0 {
		t.Fatalf("inbox: %s", r.Raw)
	}

	// Email goes through Novu once, after retries, only to who asked for it.
	svctest.Eventually(t, "the email", func() bool {
		return a.Str(t, "SELECT string_agg(status, ',') FROM deliveries WHERE channel = 'email'") == "sent"
	})
	calls := a.novu.made("POST", "/v1/events/trigger")
	if len(calls) != 3 {
		t.Fatalf("%d triggers, want 2 failed and 1 sent", len(calls))
	}
	c := calls[2]
	to, _ := c.body["to"].(map[string]any)
	payload, _ := c.body["payload"].(map[string]any)
	if c.body["name"] != "modkitsu-new-version" || to["subscriberId"] != mailed.ID.String() || to["email"] != mailed.ID.String()+"@example.test" || c.idempotency == "" ||
		c.body["transactionId"] != c.idempotency || calls[0].idempotency != c.idempotency ||
		payload["message"] != "Deep Dread 2.0.0 is out" || !strings.HasPrefix(payload["url"].(string), "https://mods.example.test/projects/deep-dread/") {
		t.Fatalf("trigger: %+v", c)
	}
}

// A fan-out too large for one attempt keeps what it did and goes on from there.
func TestInterruptedFanOut(t *testing.T) {
	a := start(t)
	users := []who{newUser(), newUser(), newUser()}
	for _, u := range users {
		a.world.followers = append(a.world.followers, u.ID.String())
	}
	slices.SortFunc(users, func(x, y who) int { return strings.Compare(x.ID.String(), y.ID.String()) })
	a.world.broken.Store(true)
	a.published(t, a.world.public, a.world.version, false)
	a.gets(t, users[0], kindVersion, 1)
	a.gets(t, users[1], kindVersion, 0)
	a.world.broken.Store(false)
	for _, u := range users {
		a.gets(t, u, kindVersion, 1)
	}
	if n := a.world.restarts.Load(); n != 1 {
		t.Fatalf("started over %d times", n)
	}
	a.settled(t, 1)
	if got := a.Str(t, "SELECT count(*)::text FROM fanouts"); got != "0" {
		t.Fatalf("%s cursors left", got)
	}
}

func TestOtherKinds(t *testing.T) {
	a := start(t)
	owner, author, downloader, quiet, payee := newUser(), newUser(), newUser(), newUser(), newUser()
	a.world.members = []string{owner.ID.String(), author.ID.String()}
	a.world.downloaders = []string{downloader.ID.String(), quiet.ID.String()}
	a.want(t, quiet, "PUT", "/v1/me/notification-preferences", allOff(kindSecurity), 204, "")

	a.Publish(t, commentCreated, map[string]any{"comment_id": uuid.New(), "project_id": a.world.public, "author_id": author.ID})
	a.gets(t, owner, kindComment, 1)
	a.gets(t, author, kindComment, 0)

	asker := newUser()
	for range 2 {
		a.Publish(t, friendAsked, map[string]any{"from_id": asker.ID, "to_id": downloader.ID})
	}
	a.gets(t, downloader, kindFriend, 1)
	// Answered, so there is nothing left to answer; an invitation to play comes on its own.
	a.Publish(t, friendAnswered, map[string]any{"from_id": asker.ID, "to_id": downloader.ID})
	a.gets(t, downloader, kindFriend, 0)
	a.Publish(t, friendInvited, map[string]any{"from_id": asker.ID, "to_id": downloader.ID, "kind": "world", "code": "ABCD2345"})
	a.gets(t, downloader, kindFriend, 1)
	if r := a.want(t, downloader, "GET", "/v1/me/notifications", "", 200, ""); !strings.Contains(r.Raw, "/friends?world=ABCD2345") {
		t.Fatalf("inbox: %s", r.Raw)
	}

	// The versions approved with their project are not news of their own.
	a.Publish(t, decisionMade, map[string]any{"project_id": a.world.draft, "version_id": a.world.version, "decision": "approved", "with_project": true})
	for _, d := range []string{"in_review", "rejected"} {
		a.Publish(t, decisionMade, map[string]any{"project_id": a.world.draft, "version_id": a.world.version, "decision": d})
	}
	a.gets(t, owner, kindDecision, 1)
	if r := a.want(t, owner, "GET", "/v1/me/notifications", "", 200, ""); !strings.Contains(r.Raw, "was rejected") {
		t.Fatalf("inbox: %s", r.Raw)
	}

	for range 2 {
		a.Publish(t, versionBlocked, map[string]any{"project_id": a.world.public, "version_id": a.world.version})
	}
	a.settled(t, 7)
	a.gets(t, downloader, kindSecurity, 1)
	a.gets(t, quiet, kindSecurity, 0)

	a.Publish(t, periodSettled, map[string]any{"period": "2027-01", "user_ids": []uuid.UUID{payee.ID}})
	a.gets(t, payee, kindRevenue, 1)
	for i, decision := range []string{"paid", "rejected"} {
		a.Publish(t, payoutDecided, map[string]any{"payout_id": uuid.New(), "user_id": payee.ID, "decision": decision, "amount_micros": 12_340_000})
		a.gets(t, payee, kindRevenue, 2+i)
	}
	if r := a.want(t, payee, "GET", "/v1/me/notifications", "", 200, ""); !strings.Contains(r.Raw, "withdrawal of $12.34 was sent") || !strings.Contains(r.Raw, "back in your balance") {
		t.Fatalf("inbox: %s", r.Raw)
	}
	for i, d := range []map[string]any{{"alert": "crashed", "reason": "memory", "server_id": uuid.New()}, {"alert": "node_offline"}, {"alert": "plan_due"}, {"alert": "join_request", "server_id": uuid.New()}, {"alert": "join_accepted", "server_id": uuid.New()}} {
		d["user_ids"] = []uuid.UUID{payee.ID}
		a.Publish(t, alertRaised, d)
		a.gets(t, payee, kindServer, 1+i)
	}
	if r := a.want(t, payee, "GET", "/v1/me/notifications", "", 200, ""); !strings.Contains(r.Raw, "ran out of memory") || !strings.Contains(r.Raw, `"link":"/nodes"`) || !strings.Contains(r.Raw, `"link":"/settings/plan"`) || !strings.Contains(r.Raw, `/members"`) || !strings.Contains(r.Raw, "You were let in") {
		t.Fatalf("inbox: %s", r.Raw)
	}
	// Only the warning about a malicious file is mailed without being asked for.
	a.Publish(t, decisionMade, map[string]any{"project_id": a.world.draft, "version_id": nil, "decision": "returned"})
	a.gets(t, owner, kindDecision, 2)
	if r := a.want(t, owner, "GET", "/v1/me/notifications", "", 200, ""); !strings.Contains(r.Raw, "needs changes") {
		t.Fatalf("inbox: %s", r.Raw)
	}
	const mails = "SELECT coalesce(string_agg(user_id || kind || status, ','), '') FROM deliveries WHERE channel = 'email'"
	svctest.Eventually(t, "the warning by email", func() bool { return a.Str(t, mails) == downloader.ID.String()+kindSecurity+"sent" })
	if n := len(a.novu.made("POST", "/v1/events/trigger")); n != 1 {
		t.Fatalf("%d emails, want only the warning", n)
	}
}

func TestInboxAndPreferences(t *testing.T) {
	a := start(t)
	one, two := newUser(), newUser()
	a.want(t, nil, "GET", "/v1/me/notifications", "", 401, "")
	for i := range 3 {
		a.Publish(t, periodSettled, map[string]any{"period": "2027-0" + string(rune('1'+i)), "user_ids": []uuid.UUID{one.ID, two.ID}})
	}
	a.gets(t, one, kindRevenue, 3)
	a.gets(t, two, kindRevenue, 3)
	r := a.want(t, one, "GET", "/v1/me/notifications?limit=2", "", 200, "")
	next := a.want(t, one, "GET", "/v1/me/notifications?limit=2&cursor="+r.S("next_cursor"), "", 200, "")
	items := r.Body["items"].([]any)
	if len(items) != 2 || len(next.Body["items"].([]any)) != 1 {
		t.Fatalf("pages: %s %s", r.Raw, next.Raw)
	}
	id := items[0].(map[string]any)["id"].(string)
	// Nobody can mark somebody else's.
	a.want(t, two, "POST", "/v1/me/notifications/read", `{"ids":["`+id+`"]}`, 204, "")
	a.want(t, one, "POST", "/v1/me/notifications/read", `{"ids":["`+id+`"]}`, 204, "")
	unread := func(c who) any { return a.want(t, c, "GET", "/v1/me/notifications", "", 200, "").Body["unread"] }
	if unread(one) != 2.0 || unread(two) != 3.0 {
		t.Fatalf("unread: %v %v", unread(one), unread(two))
	}
	a.want(t, one, "POST", "/v1/me/notifications/read", `{}`, 204, "")
	if unread(one) != 0.0 || unread(two) != 3.0 {
		t.Fatalf("unread after all: %v %v", unread(one), unread(two))
	}

	got := a.want(t, one, "GET", "/v1/me/notification-preferences", "", 200, "")
	if len(got.Body["items"].([]any)) != len(kinds) || !strings.Contains(got.Raw, `{"kind":"security","email":true,"inbox":true}`) {
		t.Fatalf("defaults: %s", got.Raw)
	}
	a.want(t, one, "PUT", "/v1/me/notification-preferences", allOff("gossip"), 422, "invalid_kind")
	a.want(t, one, "PUT", "/v1/me/notification-preferences", allOff(kindSecurity), 204, "")
	got = a.want(t, one, "GET", "/v1/me/notification-preferences", "", 200, "")
	if !strings.Contains(got.Raw, `{"kind":"security","email":false,"inbox":false}`) {
		t.Fatalf("saved: %s", got.Raw)
	}
}

func TestDeletedAccountIsErased(t *testing.T) {
	a := start(t)
	leaver := newUser()
	a.want(t, leaver, "PUT", "/v1/me/notification-preferences", `{"items":[{"kind":"revenue","email":true,"inbox":true}]}`, 204, "")
	settle := func(period string) {
		a.Publish(t, periodSettled, map[string]any{"period": period, "user_ids": []uuid.UUID{leaver.ID}})
	}
	settle("2027-01")
	a.gets(t, leaver, kindRevenue, 1)
	a.Publish(t, event.UserDeleted, map[string]any{"user_id": leaver.ID})
	left := func() string {
		return a.Str(t, `SELECT ((SELECT count(*) FROM deliveries WHERE user_id = $1) + (SELECT count(*) FROM preferences WHERE user_id = $1))::text`, leaver.ID)
	}
	svctest.Eventually(t, "erasure", func() bool { return left() == "0" })
	svctest.Eventually(t, "Novu to forget the subscriber", func() bool {
		return len(a.novu.made("DELETE", "/v2/subscribers/"+leaver.ID.String())) == 1 &&
			a.Str(t, "SELECT count(*)::text FROM novu_erasures") == "0"
	})
	settle("2027-02")
	a.settled(t, 3)
	if got := left(); got != "0" {
		t.Fatalf("a later event brought the account back: %s", got)
	}
}

// With an account and a mail server, nobody has to set Novu up by hand.
func TestNovuSetsItselfUp(t *testing.T) {
	a := start(t, func(s *settings) {
		s.NovuKey, s.NovuAccount, s.NovuPassword = "", "novu@example.test", "right"
		s.Mail = mailServer{Host: "smtp.example.test", Port: "587", User: "u", Password: "p", From: "no-reply@example.test"}
	})
	warned := newUser()
	a.world.downloaders = []string{warned.ID.String(), svctest.NoEmail.String()}
	a.Publish(t, versionBlocked, map[string]any{"project_id": a.world.public, "version_id": a.world.version})
	// A warning about a malicious file is mailed without being asked for, to whoever has an address.
	svctest.Eventually(t, "the email", func() bool {
		return a.Str(t, "SELECT coalesce(string_agg(user_id || status, ','), '') FROM deliveries WHERE channel = 'email'") == warned.ID.String()+"sent"
	})
	if n := len(a.novu.made("POST", "/v1/events/trigger")); n != 1 {
		t.Fatalf("%d emails, want 1", n)
	}
	if n := len(a.novu.made("POST", "/v2/workflows")); n != len(kinds) {
		t.Fatalf("%d workflows, want %d", n, len(kinds))
	}
	client := &novuClient{url: a.novuURL, key: "test-key"}
	if err := client.useMailServer(t.Context(), mailServer{Host: "other.example.test", Port: "465", From: "x@example.test"}); err != nil {
		t.Fatal(err)
	}
	to, _ := a.novu.smtp["credentials"].(map[string]any)
	if len(a.novu.made("POST", "/v1/integrations")) != 1 || to["host"] != "other.example.test" || to["secure"] != true {
		t.Fatalf("mail server: %v", a.novu.smtp)
	}
	if err := client.signIn(t.Context(), "novu@example.test", "wrong"); err == nil {
		t.Fatal("a wrong password went unnoticed")
	}
}

func TestSetupNovu(t *testing.T) {
	novu := &fakeNovu{workflows: map[string]bool{"modkitsu-comment": true}}
	server := httptest.NewServer(novu)
	defer server.Close()
	client := &novuClient{url: server.URL, key: "test-key"}
	for range 2 { // running it again changes nothing
		if err := client.setup(context.Background(), []string{"email", "in_app"}); err != nil {
			t.Fatal(err)
		}
	}
	made := novu.made("POST", "/v2/workflows")
	// Titles are what creators typed: not HTML.
	if raw, _ := json.Marshal(made[0].body); !strings.Contains(string(raw), "{{payload.message | escape}}\\u003c/p") {
		t.Fatalf("unescaped email body: %s", raw)
	}
	if len(made) != len(kinds)-1 || len(made[0].body["steps"].([]any)) != 2 || made[0].body["active"] != true {
		t.Fatalf("workflows: %+v", made)
	}
	if err := client.setup(context.Background(), []string{"sms"}); err == nil {
		t.Fatal("unknown step type accepted")
	}
	if err := (&novuClient{url: server.URL, key: "wrong"}).setup(context.Background(), []string{"email"}); err == nil {
		t.Fatal("a refused key went unnoticed")
	}
}

func TestOpenAPIDocumentsEveryRoute(t *testing.T) {
	var patterns []string
	for _, r := range (&api{}).routes() {
		patterns = append(patterns, r.pattern)
	}
	svctest.Documented(t, patterns...)
}
