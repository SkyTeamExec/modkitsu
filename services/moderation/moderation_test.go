package main

import (
	"context"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	catalogv1 "github.com/UnknowUser0/modkitsu/api/proto/catalog/v1"
	"github.com/UnknowUser0/modkitsu/platform/auth"
	"github.com/UnknowUser0/modkitsu/platform/testkit"
	"github.com/UnknowUser0/modkitsu/platform/testkit/svctest"
)

// fakeCatalog knows one uploader per project or version id.
type fakeCatalog struct {
	catalogv1.UnimplementedCatalogServiceServer
	members map[string]string // target id to user id
	public  sync.Map          // project id, or project id/version id
}

func (f *fakeCatalog) CheckReportTarget(_ context.Context, r *catalogv1.CheckReportTargetRequest) (*catalogv1.CheckReportTargetResponse, error) {
	key := r.GetProjectId()
	if v := r.GetVersionId(); v != "" {
		key += "/" + v
	}
	if _, ok := f.public.Load(key); !ok {
		return nil, status.Error(codes.NotFound, "no")
	}
	return &catalogv1.CheckReportTargetResponse{}, nil
}

func (f *fakeCatalog) AuthorizeUpload(_ context.Context, r *catalogv1.AuthorizeUploadRequest) (*catalogv1.AuthorizeUploadResponse, error) {
	target := r.GetVersionId() + r.GetProjectId()
	if f.members[target] != r.GetUserId() {
		return nil, status.Error(codes.NotFound, "no")
	}
	// A submitted version no longer accepts uploads; the role check came first.
	return nil, status.Error(codes.FailedPrecondition, "closed")
}

// GetProjectAccess knows one team member per project.
func (f *fakeCatalog) GetProjectAccess(_ context.Context, r *catalogv1.GetProjectAccessRequest) (*catalogv1.ProjectAccess, error) {
	out := &catalogv1.ProjectAccess{}
	if f.members[r.GetProjectId()] == r.GetUserId() {
		out.Role = "uploader"
	}
	return out, nil
}

type app struct {
	svctest.Running
	catalog                *fakeCatalog
	mod, other, user, self *svctest.Caller
}

func start(t *testing.T) app {
	t.Helper()
	redisURL, _ := testkit.Redis(t)
	cat := &fakeCatalog{members: map[string]string{}}
	def, err := newService(settings{
		Env:         auth.Env{IdentityAddr: svctest.Identity(t), RedisURL: redisURL, PerIP: 100000, PerCaller: 100000},
		CatalogAddr: svctest.GRPC(t, func(g *grpc.Server) { catalogv1.RegisterCatalogServiceServer(g, cat) }),
	})
	if err != nil {
		t.Fatal(err)
	}
	mod, other, user := svctest.NewCaller(auth.RoleModerator), svctest.NewCaller(auth.RoleAdmin), svctest.NewCaller(auth.RoleUser)
	self := svctest.NewCaller(auth.RoleModerator)
	return app{svctest.Service(t, def), cat, &mod, &other, &user, &self}
}

func (a app) want(t *testing.T, c *svctest.Caller, method, path, body string, status int, code string) svctest.Response {
	t.Helper()
	return svctest.Want(t, c, method, a.URL+path, body, status, code)
}

func hashOf(c string) string { return strings.Repeat(c, 128) }

func (a app) submit(t *testing.T, newCreator bool, by uuid.UUID, shas ...string) reviewData {
	t.Helper()
	d := reviewData{ProjectID: uuid.New(), VersionID: uuid.New(), SubmittedBy: by, NewCreator: newCreator}
	for _, s := range shas {
		d.Files = append(d.Files, file{SHA512: s, Filename: s[:4] + ".jar", Size: 1})
	}
	a.Publish(t, reviewRequested, d)
	a.catalog.members[d.VersionID.String()] = by.String()
	return d
}

func (a app) scanned(t *testing.T, sha, verdict string) {
	t.Helper()
	a.Publish(t, scanCompleted, scanData{SHA512: sha, Verdict: verdict,
		Findings: []finding{{Engine: "classfile", Rule: "webhook", Severity: verdict, Detail: "a.class"}}})
}

// decisions lists what was announced about a version.
func (a app) decisions(t *testing.T, version uuid.UUID) string {
	t.Helper()
	return a.Str(t, `SELECT coalesce(string_agg(payload->'data'->>'decision', ',' ORDER BY created_at, id), '')
		FROM outbox WHERE subject = $1 AND payload->'data'->>'version_id' = $2`, decisionMade, version.String())
}

func (a app) await(t *testing.T, version uuid.UUID, want string) {
	t.Helper()
	svctest.Eventually(t, "decisions "+want, func() bool { return a.decisions(t, version) == want })
}

func (a app) item(t *testing.T, version uuid.UUID) string {
	t.Helper()
	return a.Str(t, "SELECT id::text FROM review_items WHERE kind = 'version' AND version_id = $1", version)
}

func (a app) decide(t *testing.T, c *svctest.Caller, item, decision string, status int, code string) {
	t.Helper()
	a.want(t, c, "POST", "/v1/moderation/items/"+item+"/decision", `{"decision":"`+decision+`","reason":"because"}`, status, code)
}

func (a app) decisionID(t *testing.T, version uuid.UUID, decision string) string {
	t.Helper()
	return a.Str(t, "SELECT id::text FROM decisions WHERE version_id = $1 AND decision = $2", version, decision)
}

func TestAutomaticOutcomes(t *testing.T) {
	a := start(t)
	// Established creator, clean: published without a person, whichever arrives first.
	first := a.submit(t, false, uuid.New(), hashOf("a"), hashOf("b"))
	a.scanned(t, hashOf("a"), "clean")
	a.scanned(t, hashOf("b"), "clean")
	a.await(t, first.VersionID, "approved")
	second := a.submit(t, false, uuid.New(), hashOf("a"))
	a.await(t, second.VersionID, "approved")

	// Malicious: rejected at once, without waiting for the other file.
	bad := a.submit(t, false, uuid.New(), hashOf("c"), hashOf("d"))
	a.scanned(t, hashOf("c"), "malicious")
	a.await(t, bad.VersionID, "rejected")

	// A published file later found malicious is taken down, and stays so.
	a.scanned(t, hashOf("b"), "malicious")
	a.await(t, first.VersionID, "approved,rejected")
	a.scanned(t, hashOf("b"), "clean")
	a.scanned(t, hashOf("e"), "clean") // a later event, so the previous one is done
	later := a.submit(t, false, uuid.New(), hashOf("e"), hashOf("b"))
	a.await(t, later.VersionID, "rejected")

	// Suspicious: a person decides.
	odd := a.submit(t, false, uuid.New(), hashOf("f"))
	a.scanned(t, hashOf("f"), "suspicious")
	a.await(t, odd.VersionID, "in_review")
}

// catalog asks again for copies from Modrinth that were queued before they needed no review.
func TestReviewNoLongerNeeded(t *testing.T) {
	a := start(t)
	fine := a.submit(t, true, uuid.New(), hashOf("a"))
	odd := a.submit(t, true, uuid.New(), hashOf("b"))
	judged := a.submit(t, true, uuid.New(), hashOf("a"))
	a.scanned(t, hashOf("a"), "clean")
	a.scanned(t, hashOf("b"), "suspicious")
	for _, d := range []reviewData{fine, odd, judged} {
		a.await(t, d.VersionID, "in_review")
	}
	a.decide(t, a.mod, a.item(t, judged.VersionID), "reject", 200, "")
	for _, d := range []reviewData{judged, odd, fine} {
		d.NewCreator = false
		a.Publish(t, reviewRequested, d)
	}
	a.await(t, fine.VersionID, "in_review,approved")
	a.await(t, odd.VersionID, "in_review,in_review") // still for a person
	a.await(t, judged.VersionID, "in_review,rejected")
}

func TestReviewQueue(t *testing.T) {
	a := start(t)
	author := uuid.New()
	a.scanned(t, hashOf("a"), "clean")
	old := a.submit(t, false, author, hashOf("a"))
	a.await(t, old.VersionID, "approved")

	d := reviewData{ProjectID: old.ProjectID, VersionID: uuid.New(), SubmittedBy: a.self.ID, NewCreator: true,
		Files: []file{{SHA512: hashOf("b"), Filename: "new.jar", Size: 1}}}
	a.Publish(t, reviewRequested, d)
	a.scanned(t, hashOf("b"), "clean")
	a.await(t, d.VersionID, "in_review")

	a.want(t, nil, "GET", "/v1/moderation/queue", "", 401, "")
	a.want(t, a.user, "GET", "/v1/moderation/queue", "", 403, "")
	q := a.want(t, a.mod, "GET", "/v1/moderation/queue", "", 200, "")
	for _, part := range []string{d.VersionID.String(), `"added":[{"sha512":"` + hashOf("b"), `"removed":[{"sha512":"` + hashOf("a"), `"rule":"webhook"`} {
		if !strings.Contains(q.Raw, part) {
			t.Errorf("queue lacks %s: %s", part, q.Raw)
		}
	}

	item := a.item(t, d.VersionID)
	one := "/v1/moderation/items/" + item
	a.want(t, a.user, "GET", one, "", 403, "")
	a.want(t, a.mod, "GET", "/v1/moderation/items/"+uuid.NewString(), "", 404, "not_found")
	if r := a.want(t, a.mod, "GET", one, "", 200, ""); r.S("status") != "open" || !strings.Contains(q.Raw, r.Raw[1:len(r.Raw)-2]) {
		t.Errorf("item = %s", r.Raw)
	}
	a.decide(t, a.user, item, "approve", 403, "")
	a.decide(t, a.self, item, "approve", 403, "own_submission")
	a.catalog.members[d.ProjectID.String()] = a.other.ID.String()
	a.decide(t, a.other, item, "approve", 403, "own_project")
	a.decide(t, a.mod, uuid.NewString(), "approve", 404, "not_found")
	a.decide(t, a.mod, item, "maybe", 422, "invalid_decision")
	a.want(t, a.mod, "POST", "/v1/moderation/items/"+item+"/decision", `{"decision":"approve"}`, 422, "invalid_reason")
	a.decide(t, a.mod, item, "approve", 200, "")
	a.decide(t, a.mod, item, "reject", 409, "not_open")
	if r := a.want(t, a.mod, "GET", one, "", 200, ""); r.S("status") != "closed" || r.S("outcome") != "approved" {
		t.Errorf("decided item = %s", r.Raw)
	}
	a.await(t, d.VersionID, "in_review,approved")
	if n := a.Str(t, "SELECT count(*)::text FROM audit_log WHERE actor_id = $1", a.mod.ID); n != "1" {
		t.Errorf("audit rows = %s", n)
	}
	svctest.AppendOnly(t, a.App, "audit_log", "decisions")
}

func TestAppeals(t *testing.T) {
	a := start(t)
	owner := svctest.NewCaller(auth.RoleUser)
	v := a.submit(t, true, owner.ID, hashOf("a"))
	a.scanned(t, hashOf("a"), "clean")
	a.await(t, v.VersionID, "in_review")
	a.decide(t, a.mod, a.item(t, v.VersionID), "reject", 200, "")
	rejection := a.decisionID(t, v.VersionID, "rejected")

	// Members only, and nobody else learns that the decision exists.
	list := "/v1/moderation/versions/" + v.VersionID.String() + "/decisions"
	a.want(t, a.user, "GET", list, "", 404, "")
	if r := a.want(t, &owner, "GET", list, "", 200, ""); !strings.Contains(r.Raw, rejection) || !strings.Contains(r.Raw, `"appeal":null`) {
		t.Errorf("decisions = %s", r.Raw)
	}
	appeal := "/v1/moderation/decisions/" + rejection + "/appeal"
	a.want(t, a.user, "POST", appeal, `{"reason":"mine"}`, 404, "")
	id := a.want(t, &owner, "POST", appeal, `{"reason":"false positive"}`, 201, "").S("id")
	a.want(t, &owner, "POST", appeal, `{"reason":"again"}`, 409, "already_appealed")
	if r := a.want(t, &owner, "GET", list, "", 200, ""); !strings.Contains(r.Raw, `"appeal":"open","appeal_reason":null`) {
		t.Errorf("appealed decision = %s", r.Raw)
	}

	decide := "/v1/moderation/appeals/" + id + "/decision"
	body := `{"decision":"accept","reason":"agreed"}`
	a.want(t, &owner, "POST", decide, body, 403, "")
	a.want(t, a.mod, "POST", decide, body, 403, "own_decision")
	if r := a.want(t, a.other, "GET", "/v1/moderation/appeals", "", 200, ""); !strings.Contains(r.Raw, id) {
		t.Errorf("appeals = %s", r.Raw)
	}
	a.catalog.members[v.ProjectID.String()] = a.self.ID.String()
	a.want(t, a.self, "POST", decide, body, 403, "own_project")
	a.want(t, a.other, "POST", decide, body, 200, "")
	a.want(t, a.other, "POST", decide, body, 409, "not_open")
	if r := a.want(t, &owner, "GET", list, "", 200, ""); !strings.Contains(r.Raw, `"appeal":"accepted","appeal_reason":"agreed"`) {
		t.Errorf("decided appeal = %s", r.Raw)
	}
	a.await(t, v.VersionID, "in_review,rejected,approved")

	// A malicious file cannot be appealed back into publication.
	bad := a.submit(t, false, owner.ID, hashOf("b"))
	a.scanned(t, hashOf("b"), "malicious")
	a.await(t, bad.VersionID, "rejected")
	r := a.want(t, &owner, "POST", "/v1/moderation/decisions/"+a.decisionID(t, bad.VersionID, "rejected")+"/appeal", `{"reason":"no"}`, 201, "")
	a.want(t, a.mod, "POST", "/v1/moderation/appeals/"+r.S("id")+"/decision", body, 409, "malicious_file")
}

func TestReports(t *testing.T) {
	a := start(t)
	project := uuid.NewString()
	body := `{"project_id":"` + project + `","reason":"steals accounts"}`
	a.want(t, a.user, "POST", "/v1/reports", body, 404, "")
	a.catalog.public.Store(project, true)
	a.want(t, a.user, "POST", "/v1/reports",
		`{"project_id":"`+project+`","version_id":"`+uuid.NewString()+`","reason":"no such version"}`, 404, "")
	a.want(t, nil, "POST", "/v1/reports", body, 401, "")
	id := a.want(t, a.user, "POST", "/v1/reports", body, 201, "").S("id")
	a.want(t, a.user, "GET", "/v1/moderation/reports", "", 403, "")
	list := a.want(t, a.mod, "GET", "/v1/moderation/reports", "", 200, "")
	if !strings.Contains(list.Raw, id) {
		t.Fatalf("reports = %s", list.Raw)
	}
	item := a.Str(t, "SELECT item_id::text FROM reports WHERE id = $1", id)
	a.decide(t, a.mod, item, "reject", 422, "no_version")
	a.decide(t, a.mod, item, "hide", 200, "")
	if got := a.Str(t, "SELECT payload->'data'->>'decision' FROM outbox WHERE subject = $1", decisionMade); got != "hidden" {
		t.Errorf("decision = %s", got)
	}
	for range maxOpenReports {
		a.want(t, a.user, "POST", "/v1/reports", body, 201, "")
	}
	a.want(t, a.user, "POST", "/v1/reports", body, 409, "too_many_reports")

	var patterns []string
	for _, r := range (&api{}).routes() {
		patterns = append(patterns, r.pattern)
	}
	svctest.Documented(t, patterns...)
}

func TestUnblockedHash(t *testing.T) {
	a := start(t)
	a.scanned(t, hashOf("a"), "malicious")
	bad := a.submit(t, false, uuid.New(), hashOf("a"))
	a.await(t, bad.VersionID, "rejected")
	a.Publish(t, hashUnblocked, map[string]string{"sha512": hashOf("a")})
	svctest.Eventually(t, "verdict to be forgotten", func() bool {
		return a.Str(t, "SELECT count(*)::text FROM file_verdicts WHERE sha512 = $1 AND verdict IS NOT NULL", hashOf("a")) == "0"
	})
	a.scanned(t, hashOf("a"), "clean")
	again := a.submit(t, false, uuid.New(), hashOf("a"))
	a.await(t, again.VersionID, "approved")
}

// reportOn files a report against a version and returns its item.
func (a app) reportOn(t *testing.T, d reviewData) string {
	t.Helper()
	a.catalog.public.Store(d.ProjectID.String()+"/"+d.VersionID.String(), true)
	id := a.want(t, a.user, "POST", "/v1/reports",
		`{"project_id":"`+d.ProjectID.String()+`","version_id":"`+d.VersionID.String()+`","reason":"bad"}`, 201, "").S("id")
	return a.Str(t, "SELECT item_id::text FROM reports WHERE id = $1", id)
}

// acceptAppeal appeals a decision as the owner and lets another moderator accept.
func (a app) acceptAppeal(t *testing.T, owner *svctest.Caller, decision string, status int, code string) {
	t.Helper()
	id := a.want(t, owner, "POST", "/v1/moderation/decisions/"+decision+"/appeal", `{"reason":"please"}`, 201, "").S("id")
	a.want(t, a.other, "POST", "/v1/moderation/appeals/"+id+"/decision", `{"decision":"accept","reason":"agreed"}`, status, code)
}

// An appeal must not publish a file the scanner never judged.
func TestAppealNeedsEveryVerdict(t *testing.T) {
	a := start(t)
	owner := svctest.NewCaller(auth.RoleUser)
	v := a.submit(t, false, owner.ID, hashOf("a"), hashOf("b"))
	a.scanned(t, hashOf("a"), "clean")
	svctest.Eventually(t, "the item", func() bool {
		return a.Str(t, "SELECT count(*)::text FROM review_items WHERE version_id = $1", v.VersionID) == "1"
	})
	a.decide(t, a.mod, a.reportOn(t, v), "reject", 200, "")
	a.acceptAppeal(t, &owner, a.decisionID(t, v.VersionID, "rejected"), 409, "not_scanned")
}

// A rejection through a report settles the version's own item too.
func TestReportRejectionClosesTheVersionItem(t *testing.T) {
	a := start(t)
	owner := svctest.NewCaller(auth.RoleUser)
	v := a.submit(t, true, owner.ID, hashOf("a"))
	a.scanned(t, hashOf("a"), "clean")
	a.await(t, v.VersionID, "in_review")
	a.decide(t, a.mod, a.reportOn(t, v), "reject", 200, "")
	a.decide(t, a.mod, a.item(t, v.VersionID), "approve", 409, "not_open")
}

// Lifting a hide must not reopen a version that was rejected meanwhile.
func TestRestoreKeepsALaterRejection(t *testing.T) {
	a := start(t)
	owner := svctest.NewCaller(auth.RoleUser)
	v := a.submit(t, true, owner.ID, hashOf("a"))
	a.scanned(t, hashOf("a"), "clean")
	a.await(t, v.VersionID, "in_review")
	a.decide(t, a.mod, a.item(t, v.VersionID), "hide", 200, "")
	a.scanned(t, hashOf("a"), "malicious")
	a.await(t, v.VersionID, "in_review,hidden,rejected")
	a.catalog.members[v.ProjectID.String()] = owner.ID.String()
	a.acceptAppeal(t, &owner, a.decisionID(t, v.VersionID, "hidden"), 200, "")
	if got := a.Str(t, "SELECT status || ':' || outcome FROM review_items WHERE version_id = $1", v.VersionID); got != "closed:rejected" {
		t.Errorf("item = %s", got)
	}
}
