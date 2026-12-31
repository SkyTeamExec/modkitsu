package main

import (
	"testing"

	"github.com/google/uuid"

	"github.com/UnknowUser0/modkitsu/platform/nodeproto"
)

// What one server was given is not there for the next one.
func TestAllocation(t *testing.T) {
	a := start(t)
	a.open(t)
	owner := mfaUser()
	if _, err := a.Pool.Exec(t.Context(), `WITH p AS (INSERT INTO plans (id, name, limits) VALUES ($1, 'Many', '{"servers": 9}') RETURNING id)
		INSERT INTO user_plans (user_id, plan_id) SELECT $2, id FROM p`, uuid.New(), owner.ID); err != nil {
		t.Fatal(err)
	}
	n := a.node(t, owner) // 2 cores and 2048 MB, as hello says, and 10,000 MB of disk
	path := "/v1/nodes/" + n.id.String()
	free := func() map[string]any {
		t.Helper()
		given, _ := a.want(t, owner, "GET", path, "", 200, "").Body["allocated"].(map[string]any)
		out, _ := given["free"].(map[string]any)
		return out
	}
	within10s(t, "the disk was never measured", func() bool { return free()["disk_mb"] == float64(10_000) })

	first := a.want(t, owner, "POST", "/v1/servers", server(n.id, `,"cpu_percent":150,"disk_mb":4000`), 201, "").S("id")
	if f := free(); f["memory_mb"] != float64(1024) || f["cpu_percent"] != float64(50) || f["disk_mb"] != float64(6000) {
		t.Fatalf("free: %v", f)
	}
	second := func(more string, status int, code string) string {
		t.Helper()
		return a.want(t, owner, "POST", "/v1/servers", `{"node_id":"`+n.id.String()+`","name":"Two","loader":"paper","game_version":"26.4.1","runtime":"native","port":25566,"eula":true,`+more+`}`, status, code).S("id")
	}
	second(`"memory_mb":1025`, 409, "no_memory")
	second(`"memory_mb":512,"cpu_percent":51`, 409, "no_cpu")
	second(`"memory_mb":512,"disk_mb":6001`, 409, "no_disk")
	second(`"memory_mb":512,"disk_mb":5`, 422, "invalid_disk")
	// Without amounts it shares what is left of processor and disk.
	id := second(`"memory_mb":512`, 201, "")
	a.want(t, owner, "PATCH", "/v1/servers/"+id, `{"memory_mb":1025}`, 409, "no_memory")
	a.want(t, owner, "PATCH", "/v1/servers/"+id, `{"memory_mb":1024,"cpu_percent":50,"disk_mb":6000}`, 200, "")
	a.want(t, owner, "PATCH", "/v1/servers/"+first, `{"memory_mb":1025}`, 409, "no_memory")
	// One that has more than there is may shrink, and be changed otherwise.
	if _, err := a.Pool.Exec(t.Context(), "UPDATE servers SET memory_mb = 1900 WHERE id = $1", first); err != nil {
		t.Fatal(err)
	}
	a.want(t, owner, "PATCH", "/v1/servers/"+first, `{"name":"Kebun lagi"}`, 200, "")
	a.want(t, owner, "PATCH", "/v1/servers/"+first, `{"memory_mb":1800}`, 200, "")

	// The words for a full disk are ours.
	n.mu.Lock()
	n.reason = nodeproto.DiskFull
	n.mu.Unlock()
	within10s(t, "nobody said that the storage is full", func() bool {
		return a.want(t, owner, "GET", "/v1/servers/"+first, "", 200, "").S("error") != ""
	})
}
