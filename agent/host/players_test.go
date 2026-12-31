package host

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/UnknowUser0/modkitsu/platform/mcstatus"
	"github.com/UnknowUser0/modkitsu/platform/nodeproto"
)

func TestPlayers(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer func() { _ = c.Close() }()
		_ = mcstatus.Answer(c, []byte(`{"players":{"online":3,"max":20,"sample":[{"name":"Momiji"},{"name":"\u00a7aVisit our shop"},{"name":"Ren_2"}]}}`))
	}()
	got := players(context.Background(), ln.Addr().(*net.TCPAddr).Port)
	if got == nil || got.Online != 3 || got.Most != 20 || !slices.Equal(got.Names, []string{"Momiji", "Ren_2"}) {
		t.Fatalf("players: %+v", got)
	}
	_ = ln.Close()
	if got := players(context.Background(), ln.Addr().(*net.TCPAddr).Port); got != nil {
		t.Fatalf("nobody answers: %+v", got)
	}
}

func TestCrowdKnowsMoreThanOneAnswer(t *testing.T) {
	c, now := &crowd{}, time.Now()
	after := func(d time.Duration, online int, names ...string) string {
		p := &nodeproto.Players{Online: online, Names: names}
		now = now.Add(d)
		c.add(p, now)
		return strings.Join(p.Names, " ")
	}
	for i, step := range []struct{ got, want string }{
		{after(0, 5, "eve", "Ann"), "Ann eve"},
		{after(5*time.Second, 5, "bob", "eve"), "Ann bob eve"},
		{after(5*time.Second, 5, "cid", "Dan"), "Ann bob cid Dan eve"},
		{after(5*time.Second, 4, "cid", "bob"), "bob cid Dan eve"}, // one left: whoever was named longest ago
		{after(50*time.Second, 4, "fay", "bob"), "bob cid Dan fay"},
		{after(2*time.Minute, 4, "gus", "hal"), "gus hal"},
		{after(5*time.Second, 1, "gus"), "gus"}, // all there are
		{after(5*time.Second, 0), ""},
	} {
		if step.got != step.want {
			t.Errorf("step %d: %q, not %q", i, step.got, step.want)
		}
	}
}

func TestOnlineMode(t *testing.T) {
	h, id, dir := filesHost(t)
	if !h.onlineMode(id) {
		t.Error("the game defaults to accounts of Microsoft")
	}
	if err := os.WriteFile(filepath.Join(dir, "server.properties"), []byte("motd=x\nonline-mode=false\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if h.onlineMode(id) {
		t.Error("online-mode=false was not seen")
	}
}
