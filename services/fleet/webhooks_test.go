package main

import (
	"crypto/x509"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/UnknowUser0/modkitsu/platform/nodeproto"
)

func TestWebhook(t *testing.T) {
	var mu sync.Mutex
	var got []string
	hook := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/hook" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		got = append(got, string(body))
		mu.Unlock()
	}))
	t.Cleanup(hook.Close)
	roots := x509.NewCertPool()
	roots.AddCert(hook.Certificate())
	a := startWith(t, func(s *settings) {
		s.OfflineAfter, s.HookRoots, s.HookHosts = 2*time.Second, roots, []string{hook.Listener.Addr().String()}
	})
	a.open(t)
	owner := mfaUser()
	heard := func(words ...string) {
		t.Helper()
		within10s(t, "no message with "+strings.Join(words, " and "), func() bool {
			mu.Lock()
			defer mu.Unlock()
			return slices.ContainsFunc(got, func(body string) bool {
				return !slices.ContainsFunc(words, func(w string) bool { return !strings.Contains(body, w) })
			})
		})
	}

	for _, bad := range []string{"http://discord.com/api/webhooks/1/x", "https://user:pass@discord.com/", "https://example.com/hook", "https://discord.com.example.com/", "nonsense"} {
		a.want(t, owner, "PUT", "/v1/me/webhook", `{"url":"`+bad+`"}`, 422, "invalid_url")
	}
	// An address that does not take the message is not kept.
	a.want(t, owner, "PUT", "/v1/me/webhook", `{"url":"`+hook.URL+`/nothing"}`, 422, "webhook_refused")
	a.want(t, owner, "PUT", "/v1/me/webhook", `{"url":"`+hook.URL+`/hook"}`, 204, "")
	heard(`"content"`, `"event":"test"`)
	if r := a.want(t, owner, "GET", "/v1/me/webhook", "", 200, ""); r.S("url") != hook.URL+"/hook" {
		t.Fatalf("webhook: %s", r.Raw)
	}

	n := a.node(t, owner)
	id := a.want(t, owner, "POST", "/v1/servers", server(n.id, ""), 201, "").S("id")
	a.waitStatus(t, owner, id, "stopped")
	n.mu.Lock()
	n.state[uuid.MustParse(id)] = nodeproto.Crashed
	n.mu.Unlock()
	heard(`"event":"crashed"`, "Kebun")
	n.stop()
	heard(`"event":"node_offline"`)

	a.want(t, owner, "DELETE", "/v1/me/webhook", "", 204, "")
	if r := a.want(t, owner, "GET", "/v1/me/webhook", "", 200, ""); r.S("url") != "" {
		t.Fatalf("still there: %s", r.Raw)
	}
}

// The address of a webhook is chosen by a stranger: nothing inside the network of the platform.
func TestWebhookStaysPublic(t *testing.T) {
	hook := httptest.NewTLSServer(http.NotFoundHandler())
	t.Cleanup(hook.Close)
	a := startWith(t, func(s *settings) { s.Dialable, s.HookHosts = nil, []string{hook.Listener.Addr().String()} })
	a.want(t, mfaUser(), "PUT", "/v1/me/webhook", `{"url":"`+hook.URL+`/hook"}`, 422, "webhook_refused")
}
