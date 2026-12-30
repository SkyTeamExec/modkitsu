package link

import (
	"context"
	"crypto/ed25519"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"github.com/google/uuid"

	"github.com/UnknowUser0/modkitsu/platform/nodeproto"
)

// A stop sent while a restart still runs must not overtake it.
func TestCommandsOfOneServerRunInOrder(t *testing.T) {
	one, two := uuid.New(), uuid.New()
	deadline := time.Now().Add(time.Minute)
	command := func(server *uuid.UUID, kind string) nodeproto.Message {
		return nodeproto.Message{Type: nodeproto.TypeCommand, Command: &nodeproto.Command{ID: uuid.New(), Server: server, Kind: kind, Deadline: deadline}}
	}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		ctx := r.Context()
		var m nodeproto.Message
		_ = wsjson.Write(ctx, c, nodeproto.Message{Type: nodeproto.TypeChallenge, Nonce: make([]byte, 32)})
		_ = wsjson.Read(ctx, c, &m)
		_ = wsjson.Write(ctx, c, nodeproto.Message{Type: nodeproto.TypeWelcome})
		for _, m := range []nodeproto.Message{command(&one, "slow"), command(&one, "after slow"), command(&two, "other")} {
			_ = wsjson.Write(ctx, c, m)
		}
		for {
			if wsjson.Read(ctx, c, &m) != nil {
				return
			}
		}
	}))
	defer s.Close()

	var mu sync.Mutex
	var order []string
	release, finished := make(chan struct{}), make(chan struct{})
	_, key, _ := ed25519.GenerateKey(nil)
	c := &Client{State: State{URL: s.URL, NodeID: uuid.New(), Sign: key}, Hello: func() nodeproto.Hello { return nodeproto.Hello{} },
		Handle: func(_ context.Context, cmd nodeproto.Command) (any, error) {
			if cmd.Kind == "slow" {
				<-release
			}
			mu.Lock()
			defer mu.Unlock()
			order = append(order, cmd.Kind)
			if cmd.Kind == "other" {
				close(release) // another server is not held up by a slow one
			}
			if len(order) == 3 {
				close(finished)
			}
			return nil, nil
		}}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = c.Run(ctx) }()
	select {
	case <-finished:
	case <-time.After(10 * time.Second):
		t.Fatalf("stuck after %v", order)
	}
	if order[0] != "other" || order[1] != "slow" || order[2] != "after slow" {
		t.Fatal(order)
	}
}
