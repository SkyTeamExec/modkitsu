package event

import (
	"context"
	"net/http"
	"slices"

	"github.com/google/uuid"
	"github.com/nats-io/nats.go"
)

// LiveSubject begins the subjects that say of a person, by id, that something of theirs changed. Open
// pages then read it anew. Nothing is kept: whoever does not hear it sees the change at the next look.
const LiveSubject = "live.user."

type liveKey struct{}

// Live lets the requests of h tell about changes with Changed.
func Live(nc *nats.Conn, h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), liveKey{}, nc)))
	})
}

// Changed says that something of these people changed, once it can be read.
func Changed(ctx context.Context, users ...uuid.UUID) {
	nc, ok := ctx.Value(liveKey{}).(*nats.Conn)
	if !ok {
		return
	}
	for i, user := range users {
		if user != uuid.Nil && !slices.Contains(users[:i], user) {
			_ = nc.Publish(LiveSubject+user.String(), nil) // a hint: no request fails for it
		}
	}
}
