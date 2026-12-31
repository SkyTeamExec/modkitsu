package main

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
)

// The key of start and of launcher/core/tests/offline.rs.
var leaseKey = ed25519.NewKeyFromSeed(bytes.Repeat([]byte{7}, 32))

// The launcher has the same lease in its tests, so that both agree on every byte of it.
func TestLeaseIsWhatTheLauncherChecks(t *testing.T) {
	l := lease{AccountID: "0198c0de-0000-7000-8000-000000000001", Handle: "kitsune_fox", Epoch: 1,
		IssuedAt: 1798400000, ExpiresAt: 1799004800, Nonce: "n"}
	l.sign(leaseKey)
	got, err := json.Marshal(l)
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"account_id":"0198c0de-0000-7000-8000-000000000001","handle":"kitsune_fox","epoch":1,"issued_at":1798400000,"expires_at":1799004800,"nonce":"n","signature":"uZrKD0xXKtypvzH6g/99oT5m5LQFeWXu35tr8XGNP4UxKGh6VUlHUtRRP6K1grx5YWJUt84silFmvXtR264MBg=="}`; string(got) != want {
		t.Errorf("lease = %s", got)
	}
}

func TestOfflineHandle(t *testing.T) {
	for username, want := range map[string]string{
		"alice": "alice", "kitsune-fox": "kitsune_fox", "a-name-longer-than-sixteen": "a_name_longer_th",
		"user-admin": "user_admin", "---": "___",
	} {
		if got := offlineHandle(username, 0); got != want {
			t.Errorf("offlineHandle(%s) = %s, want %s", username, got, want)
		}
		for try := 1; try < 50; try++ {
			if got := offlineHandle(username, try); !offlineHandlePattern.MatchString(got) || got == want {
				t.Errorf("offlineHandle(%s, %d) = %s", username, try, got)
			}
		}
	}
}

func TestOfflineLease(t *testing.T) {
	a := start(t)
	c, bob := a.login(t, "github", "alice"), a.login(t, "github", "bob")
	const nonce = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJ-_01234"
	ask := func(c *client) lease {
		t.Helper()
		r := c.want(t, "POST", "/v1/me/offline-lease", `{"nonce":"`+nonce+`"}`, 200, "")
		var l lease
		if err := json.Unmarshal([]byte(r.raw), &l); err != nil {
			t.Fatal(err)
		}
		signature, err := base64.StdEncoding.DecodeString(l.Signature)
		words := fmt.Sprintf("modkitsu-offline-lease-v1\n%s\n%s\n%d\n%d\n%d\n%s", l.AccountID, l.Handle, l.Epoch, l.IssuedAt, l.ExpiresAt, l.Nonce)
		if err != nil || !ed25519.Verify(leaseKey.Public().(ed25519.PublicKey), []byte(words), signature) {
			t.Errorf("not signed: %s", r.raw)
		}
		if now := time.Now().Unix(); l.Nonce != nonce || l.IssuedAt < now-60 || l.IssuedAt > now || l.ExpiresAt-l.IssuedAt != 7*24*3600 {
			t.Errorf("lease = %s", r.raw)
		}
		return l
	}
	first := ask(c)
	if id := c.want(t, "GET", "/v1/me", "", 200, "").s("id"); first.AccountID != id || first.Handle != "alice" || first.Epoch != 1 {
		t.Errorf("lease = %+v", first)
	}

	// Nobody chooses, and nobody asks for the name of somebody else.
	for _, body := range []string{
		`{"nonce":"` + nonce + `","handle":"Notch"}`, `{"nonce":"` + nonce + `","name":"Notch"}`,
		`{"nonce":"` + nonce + `","account_id":"` + ask(bob).AccountID + `"}`, `[]`, ``,
	} {
		c.want(t, "POST", "/v1/me/offline-lease", body, 400, "invalid_json")
	}
	for _, bad := range []string{"", "short", strings.Repeat("a", 65), `aaaaaaaaaaaaaaaaaaaa\nb`, "aaaaaaaaaaaaaaaaaaaa b"} {
		c.want(t, "POST", "/v1/me/offline-lease", `{"nonce":"`+bad+`"}`, 422, "invalid_nonce")
	}
	c.want(t, "PUT", "/v1/me/offline-player", `{"name":"Notch"}`, 404, "")

	// The name goes with the user name, and nobody else ever plays under the old one.
	c.want(t, "PATCH", "/v1/me", `{"username":"kitsune"}`, 200, "")
	if l := ask(c); l.Handle != "kitsune" || l.Epoch != 2 {
		t.Errorf("after the change: %+v", l)
	}
	if l := ask(c); l.Handle != "kitsune" || l.Epoch != 2 {
		t.Errorf("asked again: %+v", l)
	}
	a.exec(t, "DELETE FROM former_names")
	bob.want(t, "PATCH", "/v1/me", `{"username":"alice"}`, 200, "")
	taken := ask(bob)
	if !strings.HasPrefix(taken.Handle, "alice_") || !offlineHandlePattern.MatchString(taken.Handle) {
		t.Errorf("bob plays as %s", taken.Handle)
	}
	if l := ask(bob); l.Handle != taken.Handle {
		t.Errorf("the name of bob became %s", l.Handle)
	}
	if r := c.want(t, "GET", "/v1/me/export", "", 200, ""); !strings.Contains(r.raw, offlineUUID("kitsune").String()) || !strings.Contains(r.raw, `"former_offline_names":["alice"]`) {
		t.Errorf("the export lacks a name: %s", r.raw)
	}
	c.want(t, "DELETE", "/v1/me", "", 204, "")
	if n := a.str(t, "SELECT count(*)::text FROM former_offline_names WHERE name IN ('alice', 'kitsune')"); n != "0" {
		t.Error("a deleted account keeps its names")
	}
}

// Two launchers of one account that ask at once get the same name.
func TestOfflineLeaseAtOnce(t *testing.T) {
	a := start(t)
	c := a.login(t, "github", "alice")
	var wait sync.WaitGroup
	names := make([]string, 8)
	for i := range names {
		wait.Go(func() {
			names[i] = c.do(t, "POST", "/v1/me/offline-lease", `{"nonce":"aaaaaaaaaaaaaaaaaaaaaa"}`).s("handle")
		})
	}
	wait.Wait()
	for _, name := range names {
		if name != "alice" {
			t.Fatalf("names = %q", names)
		}
	}
}

// Without a key everything else goes on.
func TestOfflineLeaseWithoutKey(t *testing.T) {
	a := start(t, func(s *settings) { s.LeaseKey = nil })
	c := a.login(t, "github", "alice")
	c.want(t, "POST", "/v1/me/offline-lease", `{"nonce":"aaaaaaaaaaaaaaaaaaaaaa"}`, 503, "offline_unavailable")
	c.want(t, "GET", "/v1/me", "", 200, "")
}

func TestOfflineUUID(t *testing.T) {
	// What the game itself makes of this name.
	if got := offlineUUID("Notch").String(); got != "b50ad385-829d-3141-a216-7e7d7539ba7f" {
		t.Errorf("offlineUUID(Notch) = %s", got)
	}
	if v := offlineUUID("steve").Version(); v != 3 {
		t.Errorf("version %d", v)
	}
	if offlineUUID("Steve") == offlineUUID("steve") {
		t.Error("the game tells these apart")
	}
}
