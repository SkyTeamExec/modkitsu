package main

import (
	"bufio"
	"crypto/tls"
	"io"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/UnknowUser0/modkitsu/platform/testkit/svctest"
)

// line connects to a relay and says one line.
func line(t *testing.T, address, words string) (net.Conn, *bufio.Reader) {
	t.Helper()
	c, err := tls.Dial("tcp", address, &tls.Config{InsecureSkipVerify: true}) //nolint:gosec // a relay of the test
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	_ = c.SetDeadline(time.Now().Add(20 * time.Second))
	if _, err := io.WriteString(c, words+"\n"); err != nil {
		t.Fatal(err)
	}
	return c, bufio.NewReader(c)
}

func TestWorld(t *testing.T) {
	a := start(t)
	a.open(t)
	admin, host, friend := newAdmin(), mfaUser(), mfaUser()
	program := filepath.Join(t.TempDir(), "relay")
	if out, err := exec.Command("go", "build", "-race", "-o", program, "../../relay").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	base, _ := url.Parse(a.URL)
	address := freePort(t)
	made := a.want(t, admin, "POST", "/v1/admin/fleet/relays", `{"name":"one","address":"`+address+`"}`, 201, "")
	c := exec.Command(program, "--url", "http://"+base.Host, "--listen", address, "--state", filepath.Join(t.TempDir(), "state.json"))
	c.Env = append(os.Environ(), "RELAY_TOKEN="+made.S("token"))
	c.Stdout, c.Stderr = t.Output(), t.Output()
	a.want(t, host, "POST", "/v1/worlds", "", 409, "not_connected")
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Process.Kill(); _ = c.Wait() })
	within10s(t, "the relay did not come online", func() bool {
		items := a.want(t, admin, "GET", "/v1/admin/fleet/relays", "", 200, "").Body["items"].([]any)
		return items[0].(map[string]any)["online"] == true
	})
	// Room for one player through the relay.
	plans := a.want(t, admin, "GET", "/v1/admin/fleet/plans", "", 200, "")
	free := plans.Body["items"].([]any)[0].(map[string]any)["id"].(string)
	a.want(t, admin, "PATCH", "/v1/admin/fleet/plans/"+free, `{"limits":{"relay_players":1}}`, 200, "")

	a.want(t, nil, "POST", "/v1/worlds", "", 401, "")
	world := a.want(t, host, "POST", "/v1/worlds", "", 201, "")
	code := world.S("code")
	join := "/v1/worlds/" + strings.ToLower(code) + "/join"
	// Nobody can come before the host holds the line.
	a.want(t, friend, "POST", join, "", 404, "")
	control, heard := line(t, address, world.S("ticket")+" host")
	if b, err := heard.ReadByte(); err != nil || b != 0 {
		t.Fatalf("the relay did not take the world: %d %v", b, err)
	}
	var ticket string
	within10s(t, "the world did not open", func() bool {
		r := svctest.Do(t, friend, "POST", a.URL+join, "")
		ticket, _ = r.Body["ticket"].(string)
		return ticket != ""
	})

	guest, err := tls.Dial("tcp", address, &tls.Config{InsecureSkipVerify: true}) //nolint:gosec // as above
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = guest.Close() }()
	_ = guest.SetDeadline(time.Now().Add(20 * time.Second))
	if _, err := guest.Write(append([]byte(ticket+"\n"), intent(2)...)); err != nil {
		t.Fatal(err)
	}
	asked, err := heard.ReadString('\n')
	id, ok := strings.CutPrefix(strings.TrimSpace(asked), "guest ")
	if err != nil || !ok {
		t.Fatalf("the host heard %q: %v", asked, err)
	}
	// The host answers with a line of its own, to its game.
	way, in := line(t, address, id+" for")
	go func() { _, _ = io.Copy(way, in) }()
	echoed(t, guest, 2)

	// The plan of the host has no second place.
	second := a.want(t, mfaUser(), "POST", join, "", 201, "").S("ticket")
	full, _ := line(t, address, second)
	if _, err := full.Write(intent(2)); err != nil {
		t.Fatal(err)
	}
	refused(t, full, "room for 1 players")

	// The world ends with the host's line, and the guest with it.
	_ = control.Close()
	within10s(t, "the world stayed open", func() bool { return svctest.Do(t, friend, "POST", a.URL+join, "").Status == 404 })
	if _, err := io.ReadAll(guest); err != nil && strings.Contains(err.Error(), "timeout") {
		t.Fatalf("the guest stayed in: %v", err)
	}
}
