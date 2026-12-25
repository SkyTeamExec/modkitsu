package ratelimit_test

import (
	"testing"
	"time"

	"github.com/UnknowUser0/modkitsu/platform/ratelimit"
	"github.com/UnknowUser0/modkitsu/platform/testkit"
)

func TestAllow(t *testing.T) {
	url, stop := testkit.Redis(t)
	l, err := ratelimit.New(url)
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	for i := range 3 {
		if ok, _ := l.Allow(ctx, "a", 3, time.Second); !ok {
			t.Fatalf("request %d refused", i+1)
		}
	}
	ok, retry := l.Allow(ctx, "a", 3, time.Second)
	if ok || retry <= 0 || retry > time.Second {
		t.Fatalf("4th request: ok=%v retry=%v", ok, retry)
	}
	if ok, _ := l.Allow(ctx, "b", 3, time.Second); !ok {
		t.Error("keys share a counter")
	}
	time.Sleep(retry + 100*time.Millisecond)
	if ok, _ := l.Allow(ctx, "a", 3, time.Second); !ok {
		t.Error("window did not reset")
	}

	stop()
	start := time.Now()
	if ok, _ := l.Allow(ctx, "a", 0, time.Second); !ok {
		t.Error("must fail open when Redis is down")
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Errorf("failing open took %v", d)
	}
}
