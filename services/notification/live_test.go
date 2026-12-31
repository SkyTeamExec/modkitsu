package main

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/nats-io/nats.go"

	"github.com/UnknowUser0/modkitsu/platform/event"
	"github.com/UnknowUser0/modkitsu/platform/testkit/svctest"
)

func TestLiveNewsAreHandedOn(t *testing.T) {
	a := start(t)
	user, id := newUser(), uuid.New()
	nc, _, err := event.Connect(a.NATSURL)
	if err != nil {
		t.Fatal(err)
	}
	defer nc.Close()
	heard := make(chan string, 100)
	if _, err := nc.Subscribe(event.LiveSubject+">", func(m *nats.Msg) { heard <- m.Subject }); err != nil {
		t.Fatal(err)
	}
	next := func(want string) {
		t.Helper()
		for {
			select {
			case got := <-heard:
				if got == want {
					return
				}
				if got != "live.project."+id.String() { // more than one of the first may have come
					t.Fatalf("news = %s, want %s", got, want)
				}
			case <-time.After(15 * time.Second):
				t.Fatalf("no news, want %s", want)
			}
		}
	}
	// LISTEN runs beside the server; repeat until it is there.
	svctest.Eventually(t, "the first news", func() bool {
		a.Publish(t, projectChanged, map[string]any{"project_id": id})
		select {
		case got := <-heard:
			return got == "live.project."+id.String()
		case <-time.After(300 * time.Millisecond):
			return false
		}
	})
	a.Publish(t, queueChanged, struct{}{})
	next("live.moderation")
	a.Publish(t, periodSettled, map[string]any{"period": "2027-01", "user_ids": []uuid.UUID{user.ID}})
	next("live.user." + user.ID.String())
	a.want(t, user, "POST", "/v1/me/notifications/read", `{"ids":[]}`, 204, "")
	next("live.user." + user.ID.String())
}
