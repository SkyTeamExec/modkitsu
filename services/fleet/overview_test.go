package main

import (
	"strings"
	"testing"
	"time"

	"github.com/UnknowUser0/modkitsu/platform/event"
	"github.com/UnknowUser0/modkitsu/platform/testkit/svctest"
)

func TestAdminSeesPlatformAndIncome(t *testing.T) {
	a := start(t)
	a.open(t)
	owner, admin := mfaUser(), newAdmin()
	n := a.node(t, owner)
	id := a.want(t, owner, "POST", "/v1/servers", server(n.id, ""), 201, "").S("id")
	a.waitStatus(t, owner, id, "stopped")
	a.want(t, owner, "POST", "/v1/servers/"+id+"/power", `{"action":"start"}`, 202, "")
	a.waitStatus(t, owner, id, "running")

	a.want(t, admin, "POST", "/v1/admin/fleet/plans", `{"name":"Big","price_cents":-1}`, 422, "invalid_price")
	a.want(t, admin, "POST", "/v1/admin/fleet/plans", `{"name":"Big","period_months":0}`, 422, "invalid_period")
	plan := a.want(t, admin, "POST", "/v1/admin/fleet/plans", `{"name":"Big","price_cents":500,"period_months":3}`, 201, "")
	if plan.Body["price_cents"] != 500.0 || plan.Body["period_months"] != 3.0 {
		t.Fatalf("plan: %s", plan.Raw)
	}
	give := "/v1/admin/fleet/users/" + owner.ID.String() + "/plan"
	due := time.Now().Add(72 * time.Hour).UTC().Format(time.RFC3339)
	a.want(t, admin, "PUT", give, `{"plan_id":"`+plan.S("id")+`","paid_cents":-5}`, 422, "invalid_payment")
	a.want(t, admin, "PUT", give, `{"plan_id":"`+plan.S("id")+`","expires_at":"`+due+`","paid_cents":500}`, 204, "")
	a.want(t, admin, "PUT", give, `{"plan_id":"`+plan.S("id")+`","expires_at":"`+due+`"}`, 204, "") // a gift is no income

	o := a.want(t, admin, "GET", "/v1/admin/fleet/overview", "", 200, "")
	for key, want := range map[string]float64{"nodes": 1, "nodes_online": 1, "servers": 1, "servers_running": 1, "servers_crashed": 0,
		"memory_mb": 1024, "owners": 1, "relays": 0, "players": 0, "holders": 1, "due_soon": 1} {
		if o.Body[key] != want {
			t.Errorf("%s = %v, want %v", key, o.Body[key], want)
		}
	}
	income, _ := o.Body["income"].([]any)
	if len(income) != 12 {
		t.Fatalf("income: %s", o.Raw)
	}
	if last := income[11].(map[string]any); last["cents"] != 500.0 || last["month"] != time.Now().UTC().Format("2006-01") {
		t.Fatalf("this month: %v", last)
	}
	for path, want := range map[string]string{"nodes": n.id.String(), "servers": id, "holders": owner.ID.String(), "payments": owner.ID.String()} {
		if r := a.want(t, admin, "GET", "/v1/admin/fleet/"+path, "", 200, ""); !strings.Contains(r.Raw, want) {
			t.Errorf("%s: %s", path, r.Raw)
		}
		a.want(t, owner, "GET", "/v1/admin/fleet/"+path, "", 403, "")
	}
	a.want(t, owner, "GET", "/v1/admin/fleet/overview", "", 403, "")
	for path, want := range map[string]bool{
		"/v1/admin/fleet/servers?q=KEB&status=running,starting&owner_id=" + owner.ID.String() + "&node_id=" + n.id.String(): true,
		"/v1/admin/fleet/servers?q=nothing":                     false,
		"/v1/admin/fleet/servers?status=stopped":                false,
		"/v1/admin/fleet/servers?owner_id=" + admin.ID.String(): false,
		"/v1/admin/fleet/nodes?online=true&q=node":              true,
		"/v1/admin/fleet/nodes?online=false":                    false,
	} {
		if r := a.want(t, admin, "GET", path, "", 200, ""); (len(r.Body["items"].([]any)) == 1) != want {
			t.Errorf("%s: %s", path, r.Raw)
		}
	}
	for path, want := range map[string]int{"/v1/servers?q=kebun&node_id=" + n.id.String(): 1, "/v1/servers?status=stopped": 0, "/v1/nodes?online=true": 1, "/v1/nodes?q=zzz": 0} {
		if r := a.want(t, owner, "GET", path, "", 200, ""); len(r.Body["items"].([]any)) != want {
			t.Errorf("%s: %s", path, r.Raw)
		}
	}
	a.want(t, admin, "GET", "/v1/admin/fleet/servers?owner_id=me", "", 422, "invalid_filter")

	// The money stays in the books when the account goes, without the account.
	a.Publish(t, event.UserDeleted, map[string]any{"user_id": owner.ID})
	within10s(t, "the payment still names the account", func() bool {
		return a.Str(t, "SELECT count(*)::text FROM plan_payments WHERE user_id IS NULL AND cents = 500") == "1"
	})
	svctest.AppendOnly(t, a.App, "audit_log")
}

// With no node connected at all, the lists still answer, and nothing on a node
// that is away is said to run.
func TestNodeThatLeaves(t *testing.T) {
	a := start(t)
	a.open(t)
	owner, admin := mfaUser(), newAdmin()
	n := a.node(t, owner)
	id := a.want(t, owner, "POST", "/v1/servers", server(n.id, ""), 201, "").S("id")
	a.waitStatus(t, owner, id, "stopped")
	a.want(t, owner, "POST", "/v1/servers/"+id+"/power", `{"action":"start"}`, 202, "")
	a.waitStatus(t, owner, id, "running")
	n.stop()
	a.waitStatus(t, owner, id, "offline")
	if r := a.want(t, admin, "GET", "/v1/admin/fleet/nodes", "", 200, ""); len(r.Body["items"].([]any)) != 1 {
		t.Errorf("nodes: %s", r.Raw)
	}
	for path, want := range map[string]int{
		"/v1/nodes?online=false": 1, "/v1/nodes?online=true": 0, "/v1/servers?status=running": 0, "/v1/servers?status=offline": 1,
	} {
		if r := a.want(t, owner, "GET", path, "", 200, ""); len(r.Body["items"].([]any)) != want {
			t.Errorf("%s: %s", path, r.Raw)
		}
	}
	for path, want := range map[string]int{"/v1/admin/fleet/servers?status=running": 0, "/v1/admin/fleet/servers?status=offline": 1} {
		if r := a.want(t, admin, "GET", path, "", 200, ""); len(r.Body["items"].([]any)) != want {
			t.Errorf("%s: %s", path, r.Raw)
		}
	}
	if o := a.want(t, admin, "GET", "/v1/admin/fleet/overview", "", 200, ""); o.Body["servers_running"] != 0.0 || o.Body["memory_mb"] != 0.0 {
		t.Errorf("overview: %s", o.Raw)
	}
}
