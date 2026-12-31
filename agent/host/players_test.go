package host

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/UnknowUser0/modkitsu/platform/mcstatus"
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
