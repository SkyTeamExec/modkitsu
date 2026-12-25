package main

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"

	catalogv1 "github.com/UnknowUser0/modkitsu/api/proto/catalog/v1"
	"github.com/UnknowUser0/modkitsu/platform/auth"
	"github.com/UnknowUser0/modkitsu/platform/event"
	"github.com/UnknowUser0/modkitsu/platform/testkit/svctest"
)

func TestMembershipNeedsConsent(t *testing.T) {
	a := start(t)
	ownerC, guest := newUser(), newUser()
	id := a.want(t, ownerC, "POST", "/v1/projects", projectBody("consent"), 201, "").S("id")
	path := "/v1/projects/" + id
	// Nobody gets a share they have not agreed to.
	a.want(t, ownerC, "PUT", path+"/members", members(ownerC, "owner", 5000, guest, "maintainer", 5000), 422, "invalid_shares")
	// An invited owner does not count.
	a.want(t, ownerC, "PUT", path+"/members", members(ownerC, "maintainer", 10000, guest, "owner", 0), 422, "invalid_members")
	got := a.want(t, ownerC, "PUT", path+"/members", members(ownerC, "owner", 10000, guest, "maintainer", 0), 200, "")
	if !strings.Contains(got.Raw, `"accepted":false`) {
		t.Fatalf("invitation not marked: %s", got.Raw)
	}

	// Invited is not a member: no access, no listing of the project as their own.
	a.want(t, guest, "PATCH", path, `{"title":"Mine"}`, 404, "")
	a.want(t, guest, "GET", "/v1/projects/consent", "", 404, "")
	a.want(t, guest, "POST", path+"/versions", versionBody, 404, "")
	if r := a.want(t, guest, "GET", "/v1/me/projects", "", 200, ""); strings.Contains(r.Raw, id) {
		t.Fatalf("invited project listed: %s", r.Raw)
	}
	if r := a.want(t, guest, "GET", "/v1/me/invitations", "", 200, ""); !strings.Contains(r.Raw, id) || !strings.Contains(r.Raw, `"role":"maintainer"`) {
		t.Fatalf("invitation not listed: %s", r.Raw)
	}
	a.want(t, newUser(), "POST", path+"/members/accept", "", 404, "")
	a.want(t, nil, "POST", path+"/members/accept", "", 401, "")

	// Declining is leaving, and accepting afterwards is impossible.
	a.want(t, guest, "DELETE", path+"/members/"+guest.ID.String(), "", 204, "")
	a.want(t, guest, "POST", path+"/members/accept", "", 404, "")

	a.want(t, ownerC, "PUT", path+"/members", members(ownerC, "owner", 10000, guest, "maintainer", 0), 200, "")
	a.accept(t, guest, id)
	a.want(t, guest, "PATCH", path, `{"title":"Ours"}`, 200, "")
	// Saving the team again keeps the consent.
	a.want(t, ownerC, "PUT", path+"/members", members(ownerC, "owner", 6000, guest, "uploader", 4000), 200, "")
	a.want(t, guest, "POST", path+"/versions", versionBody, 201, "")
	// Leaving returns the share.
	a.want(t, guest, "DELETE", path+"/members/"+guest.ID.String(), "", 204, "")
	if got := a.Str(t, "SELECT sum(share_bps)::text || ' ' || count(*)::text FROM project_members WHERE project_id = $1", id); got != "10000 1" {
		t.Fatalf("after leaving: %s", got)
	}
	a.want(t, ownerC, "DELETE", path+"/members/"+ownerC.ID.String(), "", 409, "last_owner")
}

func TestDeletedAccountIsErased(t *testing.T) {
	a := start(t)
	m := a.team(t, "erase")
	v := a.want(t, m.owner, "POST", "/v1/projects/"+m.id+"/versions", versionBody, 201, "").S("id")
	a.upload(t, m.id, v, m.owner, hashOf("a"), true)
	solo := a.want(t, m.viewer, "POST", "/v1/projects", projectBody("solo"), 201, "").S("id")

	a.Publish(t, event.UserDeleted, map[string]any{"user_id": m.owner.ID})
	a.Publish(t, event.UserDeleted, map[string]any{"user_id": m.viewer.ID})
	gone := func(id who) string {
		return a.Str(t, `SELECT ((SELECT count(*) FROM project_members WHERE user_id = $1)
			+ (SELECT count(*) FROM versions WHERE author_id = $1)
			+ (SELECT count(*) FROM version_files WHERE uploader_id = $1)
			+ (SELECT count(*) FROM idempotency_keys WHERE user_id = $1)
			+ (SELECT count(*) FROM version_downloads WHERE user_id = $1))::text`, id.ID)
	}
	svctest.Eventually(t, "both accounts to be erased", func() bool { return gone(m.owner) == "0" && gone(m.viewer) == "0" })
	// The highest accepted member takes over, with the share.
	if got := a.Str(t, "SELECT string_agg(role || ':' || share_bps, ',' ORDER BY share_bps) FROM project_members WHERE project_id = $1", m.id); got != "uploader:1000,owner:9000" {
		t.Fatalf("team after erasure: %s", got)
	}
	if got := a.Str(t, "SELECT count(*)::text FROM project_members WHERE project_id = $1", solo); got != "0" {
		t.Fatalf("solo project keeps %s members", got)
	}
	// And cannot come back, also not by an upload that is heard of afterwards.
	late := a.want(t, m.maintainer, "POST", "/v1/projects/"+m.id+"/versions", strings.Replace(versionBody, "1.0.0", "1.0.1", 1), 201, "").S("id")
	a.upload(t, m.id, late, m.owner, hashOf("e"), true)
	if got := gone(m.owner); got != "0" {
		t.Fatalf("a late upload brought the account back: %s", got)
	}
	a.want(t, m.maintainer, "PUT", "/v1/projects/"+m.id+"/members",
		members(m.maintainer, "owner", 9000, m.uploader, "uploader", 1000, m.owner, "viewer", 0), 422, "invalid_members")
}

func TestMaliciousPublishedFile(t *testing.T) {
	a := start(t)
	m := a.team(t, "blocked")
	v := a.want(t, m.owner, "POST", "/v1/projects/"+m.id+"/versions", versionBody, 201, "").S("id")
	a.upload(t, m.id, v, m.owner, hashOf("b"), true)
	a.Exec(t, "UPDATE version_files SET verdict = 'clean'; UPDATE versions SET status = 'published', published_at = now()")
	a.Exec(t, "UPDATE projects SET visibility = 'public' WHERE id = $1", m.id)

	// Only signed-in downloads are remembered, once each.
	downloader := newUser()
	download := "/v1/versions/" + v + "/download"
	a.want(t, nil, "GET", download, "", 302, "")
	a.want(t, downloader, "GET", download, "", 302, "")
	a.want(t, downloader, "GET", download, "", 302, "")
	if got := a.Str(t, "SELECT count(*)::text FROM version_downloads"); got != "1" {
		t.Fatalf("downloads recorded: %s", got)
	}

	conn, err := grpc.NewClient(a.GRPCAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	rpc := catalogv1.NewCatalogServiceClient(conn)
	ctx := context.Background()
	list, err := rpc.ListDownloaders(ctx, &catalogv1.ListDownloadersRequest{VersionId: v, Limit: 10})
	if err != nil || len(list.UserIds) != 1 || list.UserIds[0] != downloader.ID.String() {
		t.Fatalf("downloaders = %v, %v", list, err)
	}
	p, err := rpc.GetProjectAccess(ctx, &catalogv1.GetProjectAccessRequest{ProjectId: m.id, UserId: m.uploader.ID.String(), VersionId: v})
	if err != nil || p.Role != "uploader" || p.VersionNumber != "1.0.0" || p.Visibility != "public" || p.Slug != "blocked" || len(p.MemberIds) != 4 {
		t.Fatalf("access = %v, %v", p, err)
	}
	if _, err := rpc.GetProjectAccess(ctx, &catalogv1.GetProjectAccessRequest{ProjectId: m.owner.ID.String()}); status.Code(err) != codes.NotFound {
		t.Fatalf("unknown project: %v", err)
	}

	a.publishEvent(t, scanCompleted, fileVerdict{SHA512: hashOf("b"), Verdict: "malicious"})
	svctest.Eventually(t, "the block to be announced", func() bool { return strings.Contains(a.events(t, versionBlocked), v) })

	person := svctest.NewCaller(auth.RoleUser)
	a.Publish(t, event.UserDeleted, map[string]any{"user_id": downloader.ID})
	a.Publish(t, event.UserDeleted, map[string]any{"user_id": person.ID})
	svctest.Eventually(t, "download records to be erased", func() bool {
		return a.Str(t, "SELECT count(*)::text FROM version_downloads") == "0"
	})
}

func TestDownloadsAreAnnouncedAndCounted(t *testing.T) {
	a := start(t)
	m := a.team(t, "counted")
	v := a.want(t, m.owner, "POST", "/v1/projects/"+m.id+"/versions", versionBody, 201, "").S("id")
	a.upload(t, m.id, v, m.owner, hashOf("c"), true)
	a.Exec(t, "UPDATE version_files SET verdict = 'clean'; UPDATE versions SET status = 'published', published_at = now()")
	a.Exec(t, "UPDATE projects SET visibility = 'public' WHERE id = $1", m.id)
	download := a.URL + "/v1/versions/" + v + "/download"
	get := func(method, agent string) {
		t.Helper()
		if got := svctest.Do(t, nil, method, download, "", "User-Agent", agent, "CF-IPCountry", "ID"); got.Status != 302 {
			t.Fatalf("download: %d %s", got.Status, got.Raw)
		}
	}
	get("GET", "PrismLauncher/9.0")
	get("GET", "Googlebot/2.1") // a bot
	get("HEAD", "curl/8.5.0")   // asks, does not download
	sent := a.events(t, downloadRecorded)
	if strings.Count(sent, v) != 1 || !strings.Contains(sent, `"country": "ID"`) || !strings.Contains(sent, `"visitor_hash": "`) || strings.Contains(sent, "127.0.0.1") {
		t.Fatalf("announced: %s", sent)
	}

	// A closed day adds to the count, however often it is delivered.
	day := map[string]any{"day": "2027-01-01", "part": 1, "parts": 1, "projects": []map[string]any{
		{"project_id": m.id, "downloads": 7, "views": 3}, {"project_id": uuid.New(), "downloads": 1, "views": 0}}}
	a.publishTwice(t, dayClosed, day)
	downloads := func() string { return a.Str(t, "SELECT downloads::text FROM projects WHERE id = $1", m.id) }
	svctest.Eventually(t, "the count", func() bool { return downloads() == "7" })
	a.publishEvent(t, dayClosed, map[string]any{"day": "2027-01-02", "part": 1, "parts": 1, "projects": []map[string]any{{"project_id": m.id, "downloads": 1}}})
	svctest.Eventually(t, "the next day", func() bool { return downloads() == "8" })
	if !strings.Contains(a.events(t, projectChanged), m.id) {
		t.Fatal("search is not told")
	}

	conn, err := grpc.NewClient(a.GRPCAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	got, err := catalogv1.NewCatalogServiceClient(conn).ListShares(context.Background(),
		&catalogv1.ListSharesRequest{ProjectIds: []string{m.id, uuid.NewString()}})
	if err != nil || len(got.Projects) != 1 || got.Projects[0].ProjectId != m.id || len(got.Projects[0].Shares) != 3 {
		t.Fatalf("shares = %v, %v", got, err)
	}
	var all int32
	for _, s := range got.Projects[0].Shares {
		all += s.ShareBps
	}
	if all != 10000 {
		t.Fatalf("shares add up to %d", all)
	}
}

// publishTwice delivers one event, with one id, two times.
func (a app) publishTwice(t *testing.T, subject string, data any) {
	t.Helper()
	nc, js, err := event.Connect(a.NATSURL)
	if err != nil {
		t.Fatal(err)
	}
	defer nc.Close()
	raw, _ := json.Marshal(data)
	msg, _ := json.Marshal(event.Envelope{ID: uuid.New(), Type: subject, OccurredAt: time.Now(), Data: raw})
	svctest.Eventually(t, "publish", func() bool {
		_, err := js.Publish(context.Background(), subject, msg)
		return err == nil
	})
	if _, err := js.Publish(context.Background(), subject, msg); err != nil {
		t.Fatal(err)
	}
}
