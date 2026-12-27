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

func (a app) submit(t *testing.T, approved bool, by uuid.UUID, shas ...string) reviewData {
	t.Helper()
	d := reviewData{ProjectID: uuid.New(), VersionID: uuid.New(), SubmittedBy: by, Approved: approved}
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

// project is the item of a project's review.
func (a app) project(t *testing.T, project uuid.UUID) string {
	t.Helper()
	return a.Str(t, "SELECT id::text FROM review_items WHERE kind = 'project' AND project_id = $1", project)
}

// announced lists what was announced about a project as a whole.
func (a app) announced(t *testing.T, project uuid.UUID) string {
	t.Helper()
	return a.Str(t, `SELECT coalesce(string_agg(payload->'data'->>'decision', ',' ORDER BY created_at, id), '') FROM outbox
		WHERE subject = $1 AND payload->'data'->>'project_id' = $2 AND payload->'data'->>'version_id' IS NULL`, decisionMade, project.String())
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
	// Of a project that passed its review, clean: published without a person, whichever arrives first.
	first := a.submit(t, true, uuid.New(), hashOf("a"), hashOf("b"))
	a.scanned(t, hashOf("a"), "clean")
	a.scanned(t, hashOf("b"), "clean")
	a.await(t, first.VersionID, "approved")
	second := a.submit(t, true, uuid.New(), hashOf("a"))
	a.await(t, second.VersionID, "approved")

	// Malicious: rejected at once, without waiting for the other file.
	bad := a.submit(t, true, uuid.New(), hashOf("c"), hashOf("d"))
	a.scanned(t, hashOf("c"), "malicious")
	a.await(t, bad.VersionID, "rejected")

	// A published file later found malicious is taken down, and stays so.
	a.scanned(t, hashOf("b"), "malicious")
	a.await(t, first.VersionID, "approved,rejected")
	a.scanned(t, hashOf("b"), "clean")
	a.scanned(t, hashOf("e"), "clean") // a later event, so the previous one is done
	later := a.submit(t, true, uuid.New(), hashOf("e"), hashOf("b"))
	a.await(t, later.VersionID, "rejected")

	// Suspicious: a person decides.
	odd := a.submit(t, true, uuid.New(), hashOf("f"))
	a.scanned(t, hashOf("f"), "suspicious")
	a.await(t, odd.VersionID, "in_review")
}

// The project is reviewed, once, with its newest version as the one to test.
func TestProjectReview(t *testing.T) {
	a := start(t)
	first := a.submit(t, false, uuid.New(), hashOf("a"))
	second, third := first, first
	second.VersionID, second.Files = uuid.New(), []file{{SHA512: hashOf("b"), Filename: "b.jar", Size: 1}}
	third.VersionID, third.Files = uuid.New(), []file{{SHA512: hashOf("c"), Filename: "c.jar", Size: 1}}
	a.Publish(t, reviewRequested, second)
	a.Publish(t, reviewRequested, third)
	a.scanned(t, hashOf("a"), "clean")
	a.await(t, first.VersionID, "in_review")
	a.scanned(t, hashOf("b"), "suspicious")
	a.await(t, second.VersionID, "in_review")

	summary := func() string {
		return strings.TrimSpace(a.want(t, a.mod, "GET", "/v1/moderation/summary", "", 200, "").Raw)
	}
	if got := summary(); got != `{"projects":1,"versions":0,"reports":0,"appeals":0}` {
		t.Errorf("summary = %s", got)
	}
	a.want(t, a.user, "GET", "/v1/moderation/summary", "", 403, "")
	a.want(t, a.mod, "GET", "/v1/moderation/queue?kind=nonsense", "", 422, "invalid_kind")
	if r := a.want(t, a.mod, "GET", "/v1/moderation/queue?kind=version", "", 200, ""); strings.Contains(r.Raw, first.ProjectID.String()) {
		t.Errorf("versions = %s", r.Raw)
	}
	q := a.want(t, a.mod, "GET", "/v1/moderation/queue?kind=project", "", 200, "").Raw
	if !strings.Contains(q, `"kind":"project","project_id":"`+first.ProjectID.String()+`","version_id":"`+second.VersionID.String()) ||
		!strings.Contains(q, `"others":[{"version_id":"`+first.VersionID.String()) || !strings.Contains(q, `"severity":"suspicious"`) {
		t.Errorf("queue = %s", q)
	}

	// Changes are asked for: every version is a draft again, also the one being scanned.
	item := a.project(t, first.ProjectID)
	a.decide(t, a.mod, item, "reject", 422, "invalid_decision")
	a.decide(t, a.mod, item, "return", 200, "")
	if got := a.announced(t, first.ProjectID); got != "returned" {
		t.Errorf("announced = %s", got)
	}
	a.scanned(t, hashOf("c"), "clean")
	a.scanned(t, hashOf("b"), "malicious") // about a draft, so nobody is told
	svctest.Eventually(t, "the verdict", func() bool {
		return a.Str(t, "SELECT verdict FROM file_verdicts WHERE sha512 = $1", hashOf("b")) == "malicious"
	})
	if got := summary(); !strings.Contains(got, `"projects":0`) {
		t.Errorf("summary = %s", got)
	}

	// Sent again, now with another file. The malicious one never gets to a person.
	first.Files = []file{{SHA512: hashOf("d"), Filename: "d.jar", Size: 1}}
	a.Publish(t, reviewRequested, second)
	a.await(t, second.VersionID, "in_review,rejected")
	a.Publish(t, reviewRequested, first)
	a.scanned(t, hashOf("d"), "clean")
	a.await(t, first.VersionID, "in_review,in_review")
	a.Publish(t, reviewRequested, third)
	a.await(t, third.VersionID, "in_review")
	if got := a.project(t, first.ProjectID); got != item {
		t.Errorf("another item %s for the same project", got)
	}
	a.decide(t, a.mod, item, "approve", 200, "")
	a.await(t, first.VersionID, "in_review,in_review,approved")
	a.await(t, third.VersionID, "in_review,approved")
	if got := a.announced(t, first.ProjectID); got != "returned,approved" {
		t.Errorf("announced = %s", got)
	}

	// From now on the scan decides, also about what was sent before the approval.
	late := first
	late.VersionID, late.Files = uuid.New(), []file{{SHA512: hashOf("c"), Filename: "c.jar", Size: 1}}
	a.Publish(t, reviewRequested, late)
	a.await(t, late.VersionID, "approved")
	if got := a.Str(t, "SELECT status || ':' || outcome FROM review_items WHERE id = $1", item); got != "closed:approved" {
		t.Errorf("project item = %s", got)
	}
}

// An accepted appeal against a rejected file does not stand in for the first review.
func TestAppealBeforeTheProjectReview(t *testing.T) {
	a := start(t)
	owner := svctest.NewCaller(auth.RoleUser)
	v := a.submit(t, false, owner.ID, hashOf("a"))
	a.scanned(t, hashOf("a"), "malicious")
	a.await(t, v.VersionID, "rejected")
	a.Publish(t, hashUnblocked, map[string]string{"sha512": hashOf("a")})
	a.scanned(t, hashOf("a"), "clean")
	svctest.Eventually(t, "the verdict", func() bool {
		return a.Str(t, "SELECT coalesce(verdict, '') FROM file_verdicts WHERE sha512 = $1", hashOf("a")) == "clean"
	})
	a.acceptAppeal(t, &owner, a.decisionID(t, v.VersionID, "rejected"), 200, "")
	a.await(t, v.VersionID, "rejected,in_review")
	a.decide(t, a.mod, a.project(t, v.ProjectID), "approve", 200, "")
	a.await(t, v.VersionID, "rejected,in_review,approved")
}

func TestDeletedProjectLeavesTheQueue(t *testing.T) {
	a := start(t)
	v := a.submit(t, false, uuid.New(), hashOf("a"))
	a.scanned(t, hashOf("a"), "clean")
	a.await(t, v.VersionID, "in_review")
	item := a.project(t, v.ProjectID)
	a.Publish(t, projectDeleted, map[string]any{"project_id": v.ProjectID})
	svctest.Eventually(t, "the item to be closed", func() bool {
		return a.Str(t, "SELECT status FROM review_items WHERE id = $1", item) == "closed"
	})
	a.decide(t, a.mod, item, "approve", 409, "not_open")
}

func TestReviewQueue(t *testing.T) {
	a := start(t)
	author := uuid.New()
	a.scanned(t, hashOf("a"), "clean")
	old := a.submit(t, true, author, hashOf("a"))
	a.await(t, old.VersionID, "approved")

	d := reviewData{ProjectID: old.ProjectID, VersionID: uuid.New(), SubmittedBy: a.self.ID, Approved: true,
		Files: []file{{SHA512: hashOf("b"), Filename: "new.jar", Size: 1}}}
	a.Publish(t, reviewRequested, d)
	a.scanned(t, hashOf("b"), "suspicious")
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
	a.decide(t, a.mod, item, "return", 422, "invalid_decision")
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
	a.scanned(t, hashOf("a"), "suspicious")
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
	bad := a.submit(t, true, owner.ID, hashOf("b"))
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
	bad := a.submit(t, true, uuid.New(), hashOf("a"))
	a.await(t, bad.VersionID, "rejected")
	a.Publish(t, hashUnblocked, map[string]string{"sha512": hashOf("a")})
	svctest.Eventually(t, "verdict to be forgotten", func() bool {
		return a.Str(t, "SELECT count(*)::text FROM file_verdicts WHERE sha512 = $1 AND verdict IS NOT NULL", hashOf("a")) == "0"
	})
	a.scanned(t, hashOf("a"), "clean")
	again := a.submit(t, true, uuid.New(), hashOf("a"))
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
	v := a.submit(t, true, owner.ID, hashOf("a"), hashOf("b"))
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
	a.scanned(t, hashOf("a"), "suspicious")
	a.await(t, v.VersionID, "in_review")
	a.decide(t, a.mod, a.reportOn(t, v), "reject", 200, "")
	a.decide(t, a.mod, a.item(t, v.VersionID), "approve", 409, "not_open")
}

// Lifting a hide must not reopen a version that was rejected meanwhile.
func TestRestoreKeepsALaterRejection(t *testing.T) {
	a := start(t)
	owner := svctest.NewCaller(auth.RoleUser)
	v := a.submit(t, true, owner.ID, hashOf("a"))
	a.scanned(t, hashOf("a"), "suspicious")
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

// Lifting the hide of a project that was never approved puts it back into the queue.
func TestRestoredProjectIsReviewed(t *testing.T) {
	a := start(t)
	owner := svctest.NewCaller(auth.RoleUser)
	v := a.submit(t, false, owner.ID, hashOf("a"))
	a.scanned(t, hashOf("a"), "clean")
	a.await(t, v.VersionID, "in_review")
	item := a.project(t, v.ProjectID)
	a.decide(t, a.mod, item, "hide", 200, "")
	a.catalog.members[v.ProjectID.String()] = owner.ID.String()
	a.acceptAppeal(t, &owner, a.Str(t, "SELECT id::text FROM decisions WHERE item_id = $1", item), 200, "")
	if got := a.announced(t, v.ProjectID); got != "hidden,restored" {
		t.Errorf("announced = %s", got)
	}
	a.decide(t, a.other, item, "approve", 200, "")
	a.await(t, v.VersionID, "in_review,approved")
}
