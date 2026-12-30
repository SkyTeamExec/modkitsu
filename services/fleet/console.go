package main

// The console of a server: what it writes, followed live, and lines typed into it.

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/UnknowUser0/modkitsu/platform/httpx"
	"github.com/UnknowUser0/modkitsu/platform/nodeproto"
)

// stream is one reader of one console.
type stream struct {
	node         uuid.UUID
	server, user uuid.UUID
	lines        chan []string // closed when nothing more will come
}

const maxStreamsPerNode = 20 // what an agent follows at once

func (h *hub) open(node, server, user uuid.UUID) (uuid.UUID, *stream, bool) {
	id := uuid.New()
	s := &stream{node, server, user, make(chan []string, 64)}
	h.mu.Lock()
	defer h.mu.Unlock()
	n := 0
	for _, other := range h.streams {
		if other.node == node {
			n++
		}
	}
	if n >= maxStreamsPerNode {
		return id, nil, false
	}
	h.streams[id] = s
	return id, s, true
}

func (h *hub) close(id uuid.UUID) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.streams, id)
}

// lines passes on what a node sent for one of its own streams.
func (h *hub) lines(node, id uuid.UUID, lines []string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if s := h.streams[id]; s != nil && s.node == node {
		select {
		case s.lines <- lines:
		default: // a reader this far behind loses lines rather than holding up the node
		}
	}
}

func (h *hub) end(node, id uuid.UUID) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if s := h.streams[id]; s != nil && s.node == node {
		delete(h.streams, id)
		close(s.lines)
	}
}

// shut ends the consoles someone reads, when what they may do changes.
func (h *hub) shut(user uuid.UUID) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for id, s := range h.streams {
		if s.user == user {
			delete(h.streams, id)
			close(s.lines)
		}
	}
}

// drop ends every stream of a node; the caller holds the lock.
func (h *hub) drop(node uuid.UUID) {
	for id, s := range h.streams {
		if s.node == node {
			delete(h.streams, id)
			close(s.lines)
		}
	}
}

func tell(ctx context.Context, c *websocket.Conn, m nodeproto.Message) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return wsjson.Write(ctx, c, m)
}

func (a *api) readConsole(w http.ResponseWriter, r *http.Request) error {
	s, err := a.myServer(r, permConsoleRead)
	if err != nil {
		return err
	}
	conn := a.hub.conn(s.NodeID)
	if conn == nil {
		return errOffline
	}
	id, in, ok := a.hub.open(s.NodeID, s.ID, caller(r).UserID)
	if !ok {
		return httpx.Conflict("too_many_consoles", "too many consoles of this node are open")
	}
	defer a.hub.close(id)
	if err := tell(r.Context(), conn, nodeproto.Message{Type: nodeproto.TypeWatch, Stream: &id, Server: &s.ID}); err != nil {
		return errOffline
	}
	// The agent stops following even though the reader's request is over.
	defer func() {
		_ = tell(context.WithoutCancel(r.Context()), conn, nodeproto.Message{Type: nodeproto.TypeUnwatch, Stream: &id})
	}()

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no")
	out := http.NewResponseController(w)
	write := func(text string) bool {
		// The server's write timeout is for answers that end.
		_ = out.SetWriteDeadline(time.Now().Add(30 * time.Second))
		if _, err := io.WriteString(w, text); err != nil {
			return false
		}
		return out.Flush() == nil
	}
	if !write(": connected\n\n") {
		return nil
	}
	alive := time.NewTicker(15 * time.Second)
	defer alive.Stop()
	// The session that opened this ends; the reader signs in again to go on.
	over := time.After(15 * time.Minute)
	for {
		select {
		case lines, open := <-in.lines:
			if !open {
				return nil
			}
			var b strings.Builder
			for _, l := range lines {
				// A line cannot forge another event.
				fmt.Fprintf(&b, "data: %s\n\n", strings.Map(func(r rune) rune {
					if r == '\r' || r == '\n' {
						return ' '
					}
					return r
				}, l))
			}
			if !write(b.String()) {
				return nil
			}
		case <-alive.C:
			if !write(": alive\n\n") {
				return nil
			}
		case <-over:
			return nil
		case <-r.Context().Done():
			return nil
		}
	}
}

func (a *api) typeConsole(w http.ResponseWriter, r *http.Request) error {
	s, err := a.myServer(r, permConsoleCommand)
	if err != nil {
		return err
	}
	in, ok := httpx.DecodeJSON[struct {
		Line string `json:"line"`
	}](w, r)
	if !ok {
		return nil
	}
	switch {
	case in.Line == "" || len(in.Line) > 1000 || strings.ContainsFunc(in.Line, unicode.IsControl):
		return httpx.Invalid("invalid_line", "a command is one line of at most 1000 characters")
	case s.Status != nodeproto.Running:
		return httpx.Conflict("not_running", "the server is not running")
	case a.hub.conn(s.NodeID) == nil:
		return errOffline
	}
	// The audit says who typed, not what: commands may hold passwords.
	err = a.change(r, s, "server.console", powerTime, nodeproto.ServerConsole, func(context.Context, pgx.Tx) (any, error) {
		return nodeproto.Console{ID: s.ID, Line: in.Line}, nil
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusAccepted)
	return nil
}
