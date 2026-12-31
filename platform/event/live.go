package event

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"

	"github.com/google/uuid"
	"github.com/nats-io/nats.go"
)

// LiveSubject begins the subjects that say what changed just now: live.user.<id> of what is one
// person's, else the topic that pages follow. The service realtime passes them on to whoever is
// allowed to hear. Nothing is kept: whoever misses it sees the change at the next look.
const LiveSubject = "live."

// Topics besides those of a person, a project ("project.<id>") and a game server ("server.<id>").
const (
	LiveModeration = "moderation" // for moderators
	LiveFleet      = "fleet"      // for administrators
	LiveServers    = "servers"    // the public list of game servers
	LiveSeason     = "season"     // what the site is dressed as
)

type liveKey struct{}

// Live lets the requests of h tell about changes with Changed and Tell.
func Live(nc *nats.Conn, h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), liveKey{}, nc)))
	})
}

// Changed says that something of these people changed, once it can be read.
func Changed(ctx context.Context, users ...uuid.UUID) { TellUsers(ctx, users, nil) }

// TellUsers sends these people data, which they must be allowed to see; nil only says that
// something changed.
func TellUsers(ctx context.Context, users []uuid.UUID, data any) {
	for i, user := range users {
		if user != uuid.Nil && !slices.Contains(users[:i], user) {
			Tell(ctx, "user."+user.String(), data)
		}
	}
}

// Tell sends data to everybody who follows topic; nil only says that something changed.
func Tell(ctx context.Context, topic string, data any) {
	nc, ok := ctx.Value(liveKey{}).(*nats.Conn)
	if !ok {
		return
	}
	var raw []byte
	if data != nil {
		var err error
		if raw, err = json.Marshal(data); err != nil {
			return
		}
	}
	_ = nc.Publish(LiveSubject+topic, raw) // a hint: no request fails for it
}
