package main

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/netip"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/UnknowUser0/modkitsu/platform/auth"
	"github.com/UnknowUser0/modkitsu/platform/event"
	"github.com/UnknowUser0/modkitsu/platform/mcstatus"
	"github.com/UnknowUser0/modkitsu/platform/testkit"
	"github.com/UnknowUser0/modkitsu/platform/testkit/svctest"
)

type who = *svctest.Caller

func newUser() who { c := svctest.NewCaller(auth.RoleUser); return &c }

func newAdmin() who { c := svctest.NewCaller(auth.RoleAdmin); c.MFA = true; return &c }

type app struct {
	svctest.Running
	txt *sync.Map // DNS name -> []string
}

func start(t *testing.T) app { return startWith(t, func(*settings) {}) }

func startWith(t *testing.T, change func(*settings)) app {
	t.Helper()
	redisURL, _ := testkit.Redis(t)
	txt := &sync.Map{}
	s := settings{
		Env: auth.Env{IdentityAddr: svctest.Identity(t), RedisURL: redisURL, PerIP: 100000, PerCaller: 100000},
		LookupTXT: func(_ context.Context, name string) ([]string, error) {
			v, _ := txt.Load(name)
			s, _ := v.([]string)
			return s, nil
		},
		// The fake Minecraft server of these tests listens on loopback.
		Dialable:   func(netip.Addr) bool { return true },
		VerifyRate: 100000,
		Sources:    fakeUpstream(t),
	}
	change(&s)
	def, err := newService(s)
	if err != nil {
		t.Fatal(err)
	}
	return app{svctest.Service(t, def), txt}
}

func (a app) want(t *testing.T, c who, method, path, body string, status int, code string) svctest.Response {
	t.Helper()
	return svctest.Want(t, c, method, a.URL+path, body, status, code)
}

// plan makes a plan and returns its id.
func (a app) plan(t *testing.T, admin who, body string) string {
	t.Helper()
	return a.want(t, admin, "POST", "/v1/admin/fleet/plans", body, 201, "").S("id")
}

// open turns the admin switch on, which is off in a fresh install.
func (a app) open(t *testing.T) {
	t.Helper()
	a.want(t, newAdmin(), "PUT", "/v1/admin/fleet/settings", `{"open":true}`, 200, "")
}

func listingBody(address string) string {
	return `{"name":"Kebun","address":"` + address + `","description":"survival","tags":["survival"]}`
}

func TestClosedUntilAnAdminOpensIt(t *testing.T) {
	a := start(t)
	one := newUser()
	a.want(t, one, "POST", "/v1/listings", listingBody("play.example.net"), 404, "not_found")
	a.want(t, nil, "GET", "/v1/listings", "", 404, "not_found")
	a.want(t, one, "PUT", "/v1/admin/fleet/settings", `{"open":true}`, 403, "")
	a.want(t, newAdmin(), "POST", "/v1/listings", listingBody("admin.example.net"), 201, "")
	a.open(t)
	a.want(t, one, "POST", "/v1/listings", listingBody("play.example.net"), 201, "")
}

func TestListingByDNSAndOwnership(t *testing.T) {
	a := start(t)
	a.open(t)
	one, two := newUser(), newUser()

	a.want(t, nil, "POST", "/v1/listings", listingBody("play.example.net"), 401, "")
	for _, bad := range []string{"", "localhost", "127.0.0.1:25565/x", "a b.net", "example.net:0", "example.net:70000", "-a.net"} {
		a.want(t, one, "POST", "/v1/listings", listingBody(bad), 422, "invalid_address")
	}
	a.want(t, one, "POST", "/v1/listings", `{"name":"","address":"play.example.net"}`, 422, "invalid_name")
	a.want(t, one, "POST", "/v1/listings", `{"name":"x","address":"play.example.net","tags":["Bad Tag"]}`, 422, "invalid_tags")

	r := a.want(t, one, "POST", "/v1/listings", listingBody("Play.Example.net:25565"), 201, "")
	id, code := r.S("id"), r.S("verify_code")
	if r.S("address") != "play.example.net" || code == "" {
		t.Fatalf("created: %s", r.Raw)
	}
	a.want(t, one, "POST", "/v1/listings", listingBody("play.example.net"), 409, "listing_exists")

	// Unverified: only the owner sees it.
	a.want(t, nil, "GET", "/v1/listings/"+id, "", 404, "")
	a.want(t, two, "GET", "/v1/listings/"+id, "", 404, "")
	a.want(t, one, "GET", "/v1/listings/"+id, "", 200, "")
	if r := a.want(t, nil, "GET", "/v1/listings", "", 200, ""); strings.Contains(r.Raw, id) {
		t.Fatalf("unverified listing is public: %s", r.Raw)
	}
	a.want(t, two, "PATCH", "/v1/listings/"+id, `{"name":"mine now"}`, 404, "")
	a.want(t, two, "DELETE", "/v1/listings/"+id, "", 404, "")
	a.want(t, two, "POST", "/v1/listings/"+id+"/verify", `{"method":"dns"}`, 404, "")

	a.want(t, one, "POST", "/v1/listings/"+id+"/verify", `{"method":"dns"}`, 409, "not_verified")
	a.txt.Store("_modkitsu.play.example.net", []string{"modkitsu-verify=" + code})
	a.want(t, one, "POST", "/v1/listings/"+id+"/verify", `{"method":"dns"}`, 200, "")

	r = a.want(t, nil, "GET", "/v1/listings/"+id, "", 200, "")
	if strings.Contains(r.Raw, code) || r.Body["verified"] != true {
		t.Fatalf("public view: %s", r.Raw)
	}
	for _, q := range []string{"", "?q=keb", "?tag=survival"} {
		if r := a.want(t, nil, "GET", "/v1/listings"+q, "", 200, ""); !strings.Contains(r.Raw, id) || strings.Contains(r.Raw, code) {
			t.Fatalf("list %q: %s", q, r.Raw)
		}
	}
	if r := a.want(t, nil, "GET", "/v1/listings?tag=skyblock", "", 200, ""); strings.Contains(r.Raw, id) {
		t.Fatalf("tag filter: %s", r.Raw)
	}
	if r := a.want(t, two, "GET", "/v1/listings?mine=true", "", 200, ""); strings.Contains(r.Raw, id) {
		t.Fatalf("mine of another: %s", r.Raw)
	}
	a.want(t, nil, "GET", "/v1/listings?mine=true", "", 401, "")

	// A new address has to be proven again.
	a.want(t, one, "PATCH", "/v1/listings/"+id, `{"address":"other.example.net"}`, 200, "")
	a.want(t, nil, "GET", "/v1/listings/"+id, "", 404, "")
	a.want(t, one, "DELETE", "/v1/listings/"+id, "", 204, "")
	a.want(t, one, "GET", "/v1/listings/"+id, "", 404, "")
}

// The newest proof wins: whoever controls the address now holds the listing.
func TestAddressBelongsToTheLatestProof(t *testing.T) {
	a := start(t)
	a.open(t)
	one, two := newUser(), newUser()
	verify := func(c who) string {
		r := a.want(t, c, "POST", "/v1/listings", listingBody("play.example.net"), 201, "")
		a.txt.Store("_modkitsu.play.example.net", []string{"modkitsu-verify=" + r.S("verify_code")})
		a.want(t, c, "POST", "/v1/listings/"+r.S("id")+"/verify", `{"method":"dns"}`, 200, "")
		return r.S("id")
	}
	first, second := verify(one), verify(two)
	a.want(t, nil, "GET", "/v1/listings/"+first, "", 404, "")
	a.want(t, nil, "GET", "/v1/listings/"+second, "", 200, "")
}

func TestListingByMOTD(t *testing.T) {
	a := start(t)
	a.open(t)
	one := newUser()
	var motd sync.Map
	address := fakeMinecraft(t, &motd)
	r := a.want(t, one, "POST", "/v1/listings", listingBody(address), 201, "")
	verify := "/v1/listings/" + r.S("id") + "/verify"
	motd.Store("motd", "A Minecraft Server")
	a.want(t, one, "POST", verify, `{"method":"motd"}`, 409, "not_verified")
	motd.Store("motd", "Kebun "+r.S("verify_code"))
	a.want(t, one, "POST", verify, `{"method":"motd"}`, 200, "")
	a.want(t, one, "POST", verify, `{"method":"smoke"}`, 422, "invalid_method")
}

// fakeMinecraft answers the status ping with the stored MOTD.
func fakeMinecraft(t *testing.T, motd *sync.Map) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer func() { _ = c.Close() }()
				v, _ := motd.Load("motd")
				body, _ := json.Marshal(map[string]any{"description": map[string]any{"text": "", "extra": []any{map[string]any{"text": v}}}})
				if mcstatus.Answer(c, body) != nil {
					return
				}
				_, _ = io.Copy(io.Discard, c)
			}()
		}
	}()
	return ln.Addr().String()
}

func TestPlans(t *testing.T) {
	a := start(t)
	a.open(t)
	one, admin := newUser(), newAdmin()

	r := a.want(t, one, "GET", "/v1/me/plan", "", 200, "")
	limits, _ := r.Body["limits"].(map[string]any)
	if r.S("name") != "Free" || limits["servers"] != float64(1) || limits["nodes"] != float64(1) || limits["relay_players"] != float64(10) {
		t.Fatalf("default plan: %s", r.Raw)
	}
	a.want(t, one, "GET", "/v1/admin/fleet/plans", "", 403, "")
	free := a.want(t, admin, "GET", "/v1/admin/fleet/plans", "", 200, "")
	id := free.Body["items"].([]any)[0].(map[string]any)["id"].(string)
	a.want(t, admin, "PATCH", "/v1/admin/fleet/plans/"+id, `{"limits":{"nodes":1}}`, 200, "")
	a.want(t, one, "POST", "/v1/nodes/enrollments", "", 403, "mfa_required")
	paying := mfaUser()
	a.node(t, paying)
	a.want(t, paying, "POST", "/v1/nodes/enrollments", "", 409, "plan_limit")
	// The machines are their owners': no plan says how much memory a server gets.
	a.want(t, admin, "PATCH", "/v1/admin/fleet/plans/"+id, `{"limits":{"memory_per_server_mb":1}}`, 400, "")

	a.want(t, admin, "POST", "/v1/admin/fleet/plans", `{"name":"Big","limits":{"servers":-1}}`, 422, "invalid_limits")
	a.want(t, admin, "POST", "/v1/admin/fleet/plans", `{"name":"Big","limits":{"rockets":1}}`, 400, "")
	big := a.want(t, admin, "POST", "/v1/admin/fleet/plans", `{"name":"Big","limits":{"nodes":2}}`, 201, "").S("id")
	a.want(t, admin, "PUT", "/v1/admin/fleet/users/"+paying.ID.String()+"/plan", `{"plan_id":"`+big+`"}`, 204, "")
	a.want(t, paying, "POST", "/v1/nodes/enrollments", "", 201, "")
	a.want(t, admin, "PUT", "/v1/admin/fleet/users/"+one.ID.String()+"/plan", `{"plan_id":"`+big+`"}`, 204, "")
	a.want(t, admin, "PUT", "/v1/admin/fleet/users/"+one.ID.String()+"/plan", `{"plan_id":"`+big+`","expires_at":"2000-01-01T00:00:00Z"}`, 204, "")
	if r := a.want(t, one, "GET", "/v1/me/plan", "", 200, ""); r.S("name") != "Free" {
		t.Fatalf("expired plan still applies: %s", r.Raw)
	}
	svctest.AppendOnly(t, a.App, "audit_log")
	if n := a.Str(t, "SELECT count(*)::text FROM audit_log WHERE actor_id = $1", admin.ID); n == "0" {
		t.Error("admin actions are not audited")
	}
}

func TestDeletedAccountIsErased(t *testing.T) {
	a := start(t)
	a.open(t)
	one := newUser()
	a.want(t, one, "POST", "/v1/listings", listingBody("play.example.net"), 201, "")
	a.Publish(t, event.UserDeleted, map[string]any{"user_id": one.ID})
	for end := time.Now().Add(10 * time.Second); a.Str(t, "SELECT count(*)::text FROM listings") != "0"; time.Sleep(50 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("listing was not erased")
		}
	}
	a.want(t, one, "POST", "/v1/listings", listingBody("play.example.net"), 401, "")
}

func TestOpenAPIDocumentsEveryRoute(t *testing.T) {
	raw, err := os.ReadFile("../../api/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Paths map[string]map[string]any `yaml:"paths"`
	}
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	for _, rt := range (&api{}).routes() {
		method, path, _ := strings.Cut(rt.pattern, " ")
		if doc.Paths[path][strings.ToLower(method)] == nil {
			t.Errorf("api/openapi.yaml lacks %s", rt.pattern)
		}
	}
}

func TestAdministratorsHaveNoPlanLimits(t *testing.T) {
	a, admin := start(t), newAdmin()
	a.open(t)
	free := a.want(t, admin, "GET", "/v1/admin/fleet/plans", "", 200, "")
	id := free.Body["items"].([]any)[0].(map[string]any)["id"].(string)
	a.want(t, admin, "PATCH", "/v1/admin/fleet/plans/"+id, `{"limits":{"nodes":0}}`, 200, "")

	someone := newUser()
	someone.MFA = true
	a.want(t, someone, "POST", "/v1/nodes/enrollments", "", 409, "plan_limit")
	a.want(t, admin, "POST", "/v1/nodes/enrollments", "", 201, "")

	mine := a.want(t, admin, "GET", "/v1/me/plan", "", 200, "")
	if limits := mine.Body["limits"].(map[string]any); len(limits) != 0 {
		t.Fatalf("an administrator is shown limits: %v", limits)
	}
}
