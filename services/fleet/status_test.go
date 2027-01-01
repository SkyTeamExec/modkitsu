package main

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
)

// Anybody may ask whether the relays are up, and learns nothing of the machines.
func TestStatus(t *testing.T) {
	a := start(t)
	a.open(t)
	a.want(t, newAdmin(), "POST", "/v1/admin/fleet/relays", `{"name":"secret-box","address":"relay.example.net:25560"}`, 201, "")
	r := a.want(t, nil, "GET", "/v1/status", "", 200, "")
	if !strings.Contains(r.Raw, `{"country":"","online":false,"reaches":0,"latency_ms":0,"days":[`) || strings.Contains(r.Raw, "secret") || strings.Contains(r.Raw, "example") {
		t.Fatalf("status: %s", r.Raw)
	}
}

func TestCountryLinks(t *testing.T) {
	got := countryLinks([][2]string{{"SG", "ID"}, {"ID", "SG"}, {"ID", "ID"}, {"", "DE"}, {"DE", "ID"}})
	if want := [][2]string{{"DE", "ID"}, {"ID", "SG"}}; !slices.Equal(got, want) {
		t.Fatalf("links: %v", got)
	}
}

// Each check is counted, for the parts that answer and those that do not, and the time fleet itself
// was away counts against it.
func TestUptime(t *testing.T) {
	well := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	t.Cleanup(well.Close)
	a := startWith(t, func(s *settings) {
		s.StatusParts = map[string]string{"catalog": well.URL, "search": "http://127.0.0.1:1"}
		s.StatusEvery = 100 * time.Millisecond
	})
	count := func(part string) (checks, up int) {
		t.Helper()
		if err := a.Pool.QueryRow(t.Context(), "SELECT coalesce(sum(checks), 0), coalesce(sum(up), 0) FROM status_days WHERE part = $1", part).Scan(&checks, &up); err != nil {
			t.Fatal(err)
		}
		return checks, up
	}
	until := func(ok func() bool) {
		t.Helper()
		for end := time.Now().Add(10 * time.Second); !ok(); time.Sleep(50 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatal("nothing was measured")
			}
		}
	}
	until(func() bool { c, _ := count("catalog"); s, _ := count("search"); return c > 1 && s > 1 })
	if c, u := count("catalog"); c != u {
		t.Fatalf("catalog answered %d of %d", u, c)
	}
	if _, u := count("search"); u != 0 {
		t.Fatalf("search answered %d times", u)
	}
	if _, err := a.Pool.Exec(t.Context(), "UPDATE status_days SET at = now() - interval '11 minutes' WHERE part = 'fleet'"); err != nil {
		t.Fatal(err)
	}
	until(func() bool { c, u := count("fleet"); return c-u >= 9 })
	r := a.want(t, nil, "GET", "/v1/status", "", 200, "")
	if !strings.Contains(r.Raw, `"part":"search"`) {
		t.Fatalf("status: %s", r.Raw)
	}
}
