package players

import (
	"net"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/google/uuid"
)

func TestRoutesAreReadBackAsWritten(t *testing.T) {
	path := filepath.Join(t.TempDir(), "relays.json")
	want := Routes{Relays: []Relay{{ID: uuid.New(), Address: "relay.example:25560", Pin: "ab"}}, Servers: map[uuid.UUID]int{uuid.New(): 25565}}
	if err := Save(path, want); err != nil {
		t.Fatal(err)
	}
	got, err := load(path)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("%+v %v", got, err)
	}
}

// Restarting it drops whoever plays through it, so it waits until nobody does.
func TestStepsAsideForANewVersionOnlyWhenNobodyPlays(t *testing.T) {
	game, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = game.Close() }()
	l := &Link{}
	for _, c := range []struct {
		installed string
		want      bool
	}{{"1.0.0", false}, {"", false}, {"1.0.1", true}} {
		if got := l.MayStepAside("1.0.0", c.installed); got != c.want {
			t.Errorf("installed %q: %v", c.installed, got)
		}
	}
	l.playing.Add(1)
	if l.MayStepAside("1.0.0", "1.0.1") {
		t.Error("with a player on it")
	}
}
