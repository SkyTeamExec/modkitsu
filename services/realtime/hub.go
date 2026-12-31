package main

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/google/uuid"
	"github.com/nats-io/nats.go"

	"github.com/UnknowUser0/modkitsu/platform/auth"
	"github.com/UnknowUser0/modkitsu/platform/event"
	"github.com/UnknowUser0/modkitsu/platform/httpx"
)

const (
	maxPerUser    = 50  // tabs of one person
	maxPerAddress = 300 // of people who are not signed in: a school shares one address
	maxTopics     = 10
	maxAsks       = 120       // changes of topics in one connection a minute
	stayFor       = time.Hour // the session may have ended since; the page comes back with what it has now
	heartbeat     = 25 * time.Second
	writeWithin   = 10 * time.Second
	feedEvery     = 5 * time.Minute
	topicLauncher = "launcher"

	// closeAgain says: come back, at a moment of your own.
	closeAgain = websocket.StatusServiceRestart
)

// news is one message to a page.
type news struct {
	Topic string          `json:"topic"`
	Data  json.RawMessage `json:"data,omitempty"`
	// Within is over how many milliseconds those who hear this should spread their next request.
	Within int `json:"within,omitempty"`
}

type conn struct {
	caller string
	limit  int
	role   auth.Role
	topics map[string]bool // guarded by hub.mu
	out    chan []byte
	slow   chan struct{} // closed when it does not keep up
	once   sync.Once
}

// hub knows who follows what. Every replica has its own, and hears all news.
type hub struct {
	max      int
	origin   string
	clientIP func(*http.Request) string

	mu       sync.RWMutex
	open     int
	callers  map[string]int
	follow   map[string]map[*conn]bool // by topic
	launcher json.RawMessage           // the newest one, for launchers that connect later
}

func newHub(most int, origin string, clientIP func(*http.Request) string) *hub {
	return &hub{max: most, origin: origin, clientIP: clientIP, callers: map[string]int{}, follow: map[string]map[*conn]bool{}}
}

func (h *hub) join(c *conn, own string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.open >= h.max || h.callers[c.caller] >= c.limit {
		return &httpx.Error{Status: http.StatusTooManyRequests, Code: "too_many_connections", Detail: "too many open pages; this one does not update by itself"}
	}
	h.open++
	h.callers[c.caller]++
	if own != "" {
		h.add(c, own)
	}
	return nil
}

// add needs mu.
func (h *hub) add(c *conn, topic string) {
	if h.follow[topic] == nil {
		h.follow[topic] = map[*conn]bool{}
	}
	h.follow[topic][c], c.topics[topic] = true, true
}

// remove needs mu.
func (h *hub) remove(c *conn, topic string) {
	delete(c.topics, topic)
	delete(h.follow[topic], c)
	if len(h.follow[topic]) == 0 {
		delete(h.follow, topic)
	}
}

func (h *hub) leave(c *conn) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.open--
	if h.callers[c.caller]--; h.callers[c.caller] <= 0 {
		delete(h.callers, c.caller)
	}
	for topic := range c.topics {
		h.remove(c, topic)
	}
}

// may says whether c can follow a topic that it asks for. A person's own is not asked for.
func (c *conn) may(topic string) bool {
	switch topic {
	case event.LiveServers, event.LiveSeason, topicLauncher:
		return true
	case event.LiveModeration:
		return c.role.AtLeast(auth.RoleModerator)
	case event.LiveFleet:
		return c.role.AtLeast(auth.RoleAdmin)
	}
	kind, id, _ := strings.Cut(topic, ".")
	parsed, err := uuid.Parse(id)
	return (kind == "project" || kind == "server") && err == nil && parsed.String() == id
}

// asks replaces what c follows besides its own, and answers what it may not.
func (h *hub) asks(c *conn, topics []string) (refused []string) {
	wanted := map[string]bool{}
	for _, t := range topics {
		if len(wanted) < maxTopics && c.may(t) {
			wanted[t] = true
		} else {
			refused = append(refused, t)
		}
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	hadLauncher := c.topics[topicLauncher]
	for t := range c.topics {
		if !wanted[t] && !strings.HasPrefix(t, "user.") {
			h.remove(c, t)
		}
	}
	for t := range wanted {
		h.add(c, t)
	}
	if wanted[topicLauncher] && !hadLauncher && h.launcher != nil {
		c.send(frame(topicLauncher, h.launcher, 0))
	}
	return refused
}

func (c *conn) send(message []byte) {
	select {
	case c.out <- message:
	default: // it reads everything anew when it comes back
		c.once.Do(func() { close(c.slow) })
	}
}

func frame(topic string, data json.RawMessage, listeners int) []byte {
	if strings.HasPrefix(topic, "user.") {
		topic = "user" // whose it is, they know
	}
	b, _ := json.Marshal(news{Topic: topic, Data: data, Within: listeners}) // about a thousand requests a second
	return b
}

func (h *hub) tell(topic string, data json.RawMessage) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	to := h.follow[topic]
	if len(to) == 0 {
		return
	}
	message := frame(topic, data, len(to))
	for c := range to {
		c.send(message)
	}
}

// all tells everybody that they may have missed something.
func (h *hub) all() {
	h.mu.RLock()
	defer h.mu.RUnlock()
	message := frame("missed", nil, h.open)
	told := map[*conn]bool{}
	for _, to := range h.follow {
		for c := range to {
			if !told[c] {
				told[c] = true
				c.send(message)
			}
		}
	}
}

// run passes the news on until ctx ends.
func (h *hub) run(ctx context.Context, nc *nats.Conn) {
	sub, err := nc.Subscribe(event.LiveSubject+">", func(m *nats.Msg) {
		data := json.RawMessage(m.Data)
		if len(data) == 0 {
			data = nil
		} else if !json.Valid(data) {
			return
		}
		h.tell(strings.TrimPrefix(m.Subject, event.LiveSubject), data)
	})
	if err != nil {
		slog.ErrorContext(ctx, "changes are not heard", "error", err)
		return
	}
	defer func() { _ = sub.Unsubscribe() }()
	back := nc.StatusChanged(nats.CONNECTED)
	for {
		select {
		case <-ctx.Done():
			return
		case _, ok := <-back:
			if !ok {
				back = nil
				continue
			}
			h.all()
		}
	}
}

// watchFeed tells launchers of a new release, so that they need not ask for it.
func (h *hub) watchFeed(ctx context.Context, feed string) {
	client := &http.Client{Timeout: 20 * time.Second}
	for {
		version, err := newest(ctx, client, feed)
		if err != nil {
			slog.WarnContext(ctx, "the newest launcher is not known", "error", err)
		} else {
			h.released(version)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(feedEvery):
		}
	}
}

func (h *hub) released(version string) {
	data, _ := json.Marshal(map[string]string{"version": version})
	h.mu.Lock()
	same := string(h.launcher) == string(data)
	h.launcher = data
	h.mu.Unlock()
	if !same {
		h.tell(topicLauncher, data)
	}
}

func newest(ctx context.Context, client *http.Client, feed string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, feed, nil)
	if err != nil {
		return "", err
	}
	res, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = res.Body.Close() }()
	var of struct {
		Version string `json:"version"`
	}
	if res.StatusCode != http.StatusOK {
		return "", &httpx.Error{Status: res.StatusCode, Code: "feed", Detail: res.Status}
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&of); err != nil {
		return "", err
	}
	return of.Version, nil
}

// connect is the WebSocket of one page or launcher. It asks with {"follow": ["project.<id>"]},
// which replaces what it asked before; what is a signed-in person's own comes by itself.
func (h *hub) connect(w http.ResponseWriter, r *http.Request) {
	p, signedIn := auth.From(r.Context())
	c := &conn{caller: "ip:" + h.clientIP(r), limit: maxPerAddress, role: p.Role, topics: map[string]bool{},
		out: make(chan []byte, 16), slow: make(chan struct{})}
	own := ""
	if signedIn {
		own = "user." + p.UserID.String()
		c.caller, c.limit = own, maxPerUser
	}
	if err := h.join(c, own); err != nil {
		httpx.Handle(func(http.ResponseWriter, *http.Request) error { return err })(w, r)
		return
	}
	defer h.leave(c)
	draining := httpx.Draining(r.Context())
	// A page of another site is refused; a launcher names none.
	ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{OriginPatterns: []string{h.origin}})
	if err != nil {
		return // already answered
	}
	defer func() { _ = ws.CloseNow() }()
	ws.SetReadLimit(4096)
	ctx, cancel := context.WithCancel(context.WithoutCancel(r.Context()))
	defer cancel()
	go func() {
		defer cancel()
		h.listen(ctx, ws, c)
	}()

	// Not all at the same moment.
	end := time.NewTimer(stayFor - rand.N(stayFor/4)) // #nosec G404 -- no secret
	beat := time.NewTicker(heartbeat)
	defer end.Stop()
	defer beat.Stop()
	for {
		var err error
		select {
		case <-ctx.Done():
			return
		case <-draining:
			_ = ws.Close(closeAgain, "restart")
			return
		case <-end.C:
			_ = ws.Close(closeAgain, "renew")
			return
		case <-c.slow:
			_ = ws.Close(websocket.StatusTryAgainLater, "too slow")
			return
		case <-beat.C:
			ping, done := context.WithTimeout(ctx, writeWithin)
			err = ws.Ping(ping)
			done()
		case message := <-c.out:
			write, done := context.WithTimeout(ctx, writeWithin)
			err = ws.Write(write, websocket.MessageText, message)
			done()
		}
		if err != nil {
			return
		}
	}
}

// listen reads what the page wants to follow until the connection ends.
func (h *hub) listen(ctx context.Context, ws *websocket.Conn, c *conn) {
	asked, since := 0, time.Now()
	for {
		_, raw, err := ws.Read(ctx)
		if err != nil {
			return
		}
		if time.Since(since) > time.Minute {
			asked, since = 0, time.Now()
		}
		var in struct {
			Follow []string `json:"follow"`
		}
		if asked++; asked > maxAsks || json.Unmarshal(raw, &in) != nil {
			_ = ws.Close(websocket.StatusPolicyViolation, "not understood")
			return
		}
		answer, _ := json.Marshal(map[string]any{"topic": "following", "refused": h.asks(c, in.Follow)})
		c.send(answer)
	}
}
