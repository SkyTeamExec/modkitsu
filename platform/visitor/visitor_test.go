package visitor

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/UnknowUser0/modkitsu/platform/testkit"
)

func TestHash(t *testing.T) {
	url, _ := testkit.Redis(t)
	ctx := context.Background()
	// Two replicas share the salt of a day.
	one, err := New(url)
	if err != nil {
		t.Fatal(err)
	}
	two, _ := New(url)
	noon := time.Date(2099, 3, 1, 12, 0, 0, 0, time.UTC)
	one.now = func() time.Time { return noon }
	two.now = one.now
	hash := func(h *Hasher, ip string) string {
		t.Helper()
		got, err := h.Hash(ctx, ip)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	a := hash(one, "203.0.113.7")
	if a != hash(two, "203.0.113.7") || a == hash(one, "203.0.113.8") || len(a) != 32 || strings.Contains(a, "203") {
		t.Fatalf("hash %q", a)
	}
	// The salt is gone with its day, so yesterday's ids cannot be made again.
	at, err := one.rdb.ExpireTime(ctx, "visitor:salt:2099-03-01").Result()
	if err != nil || time.Unix(int64(at/time.Second), 0).UTC() != time.Date(2099, 3, 2, 0, 0, 0, 0, time.UTC) {
		t.Fatalf("salt expires at %v, %v", at, err)
	}
	one.now = func() time.Time { return noon.AddDate(0, 0, 1) }
	if hash(one, "203.0.113.7") == a {
		t.Fatal("the salt did not change with the day")
	}
}

func TestBot(t *testing.T) {
	for _, ua := range []string{"", "Googlebot/2.1", "Mozilla/5.0 (compatible; bingbot/2.0)", "HeadlessChrome/120", "Slackbot-LinkExpanding 1.0", "some-crawler", "Baiduspider"} {
		if !Bot(ua) {
			t.Errorf("%q is a bot", ua)
		}
	}
	// Launchers and tools download for people.
	for _, ua := range []string{"Mozilla/5.0 (X11; Linux x86_64) Firefox/140.0", "curl/8.5.0", "PrismLauncher/9.0"} {
		if Bot(ua) {
			t.Errorf("%q is not a bot", ua)
		}
	}
}
