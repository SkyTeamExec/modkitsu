package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats.go"
	"github.com/quic-go/quic-go"
	"github.com/quic-go/quic-go/http3"
	"github.com/quic-go/webtransport-go"

	"github.com/UnknowUser0/modkitsu/platform/auth"
	"github.com/UnknowUser0/modkitsu/platform/event"
	"github.com/UnknowUser0/modkitsu/platform/httpx"
)

// Live news say only that something changed, never what: the page then reads it as
// always, with its own permissions. They travel over WebTransport, or as server-sent
// events where a browser or network has no way for that.
const (
	liveChannel = "live" // of Postgres, which passes the news on to every replica

	aboutUser       = "notifications"
	aboutProject    = "project"
	aboutModeration = "moderation"

	maxListeners = 5000 // per replica
	maxPerCaller = 50   // tabs of one person, or of one address when signed out
	listenFor    = time.Hour
	heartbeat    = 25 * time.Second // below the idle limits of proxies
	writeWithin  = 10 * time.Second
	ticketLife   = 30 * time.Second
	certLife     = 12 * 24 * time.Hour // a browser takes a certificate by its hash for two weeks at most
)

// announce tells whoever looks at these topics once tx is committed.
func announce(ctx context.Context, tx interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}, topics ...string) error {
	_, err := tx.Exec(ctx, "SELECT pg_notify($1, topic) FROM unnest($2::text[]) topic", liveChannel, topics)
	return err
}

func topicsOf(kind string, ids []string) []string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = kind + ":" + id
	}
	return out
}

// onProjectChanged comes from catalog, after what changed can be read there.
func onProjectChanged(ctx context.Context, tx pgx.Tx, e event.Envelope) error {
	d, err := decode[versionData](e)
	if err != nil {
		return err
	}
	return announce(ctx, tx, aboutProject+":"+d.ProjectID.String())
}

func onQueueChanged(ctx context.Context, tx pgx.Tx, _ event.Envelope) error {
	return announce(ctx, tx, aboutModeration)
}

// audience is what one page asked to hear about: names by topic.
type audience struct {
	caller string
	topics map[string]string
}

type listener struct {
	audience
	news chan string
	gone chan struct{} // closed when it is too slow
	once sync.Once
}

type live struct {
	webURL, url, addr string // url and addr are empty without WebTransport
	clientIP          func(*http.Request) string

	mu        sync.Mutex
	listeners map[*listener]bool
	callers   map[string]int
	tickets   map[string]ticket

	cert     *tls.Certificate
	hash     string
	certDate time.Time
}

type ticket struct {
	audience
	until time.Time
}

func newLive(s settings, clientIP func(*http.Request) string) *live {
	return &live{webURL: s.WebURL, url: s.LiveURL, addr: s.LiveAddr, clientIP: clientIP,
		listeners: map[*listener]bool{}, callers: map[string]int{}, tickets: map[string]ticket{}}
}

func (l *live) join(who audience) (*listener, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.listeners) >= maxListeners || l.callers[who.caller] >= maxPerCaller {
		return nil, &httpx.Error{Status: http.StatusTooManyRequests, Code: "too_many_listeners", Detail: "too many open pages; this one does not update by itself"}
	}
	c := &listener{audience: who, news: make(chan string, 8), gone: make(chan struct{})}
	l.listeners[c] = true
	l.callers[who.caller]++
	return c, nil
}

func (l *live) leave(c *listener) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.listeners, c)
	if l.callers[c.caller]--; l.callers[c.caller] <= 0 {
		delete(l.callers, c.caller)
	}
}

func (l *live) tell(topic string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	// shortcut: walks every listener, index them by topic when maxListeners grows
	for c := range l.listeners {
		name, ok := c.topics[topic]
		if !ok {
			continue
		}
		select {
		case c.news <- name:
		default: // it reads everything anew when it comes back
			c.once.Do(func() { close(c.gone) })
		}
	}
}

// run passes the news on until ctx ends, and serves WebTransport if there is an address for it.
func (l *live) run(ctx context.Context, pool *pgxpool.Pool, nc *nats.Conn) {
	var wg sync.WaitGroup
	defer wg.Wait()
	// Changes that a service tells of straight away, to every replica.
	changes, err := nc.Subscribe(event.LiveSubject+"*", func(m *nats.Msg) {
		l.tell("user:" + strings.TrimPrefix(m.Subject, event.LiveSubject))
	})
	if err != nil {
		slog.ErrorContext(ctx, "changes are not heard", "error", err)
	} else {
		defer func() { _ = changes.Unsubscribe() }()
	}
	if l.addr != "" {
		wg.Go(func() {
			if err := l.serve(ctx); err != nil && ctx.Err() == nil {
				// Pages fall back to server-sent events.
				slog.ErrorContext(ctx, "webtransport stopped", "error", err)
			}
		})
	}
	for ctx.Err() == nil {
		// shortcut: news during a lost connection are missed until the next ones, send all pages a hint then if it matters
		if err := l.follow(ctx, pool); ctx.Err() == nil {
			slog.WarnContext(ctx, "live news interrupted", "error", err)
			select {
			case <-ctx.Done():
			case <-time.After(time.Second):
			}
		}
	}
}

func (l *live) follow(ctx context.Context, pool *pgxpool.Pool) error {
	pooled, err := pool.Acquire(ctx)
	if err != nil {
		return err
	}
	conn := pooled.Hijack() // LISTEN must not go back into the pool
	defer func() {
		cctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
		defer cancel()
		_ = conn.Close(cctx)
	}()
	if _, err := conn.Exec(ctx, "LISTEN "+liveChannel); err != nil {
		return err
	}
	for {
		n, err := conn.WaitForNotification(ctx)
		if err != nil {
			return err
		}
		l.tell(n.Payload)
	}
}

// audience reads what a page wants to hear about, and leaves out what the caller may not.
func (l *live) audience(r *http.Request) (audience, error) {
	p, signedIn := auth.From(r.Context())
	who := audience{caller: "ip:" + l.clientIP(r), topics: map[string]string{}}
	if signedIn {
		who.caller = "user:" + p.UserID.String()
		who.topics[who.caller] = aboutUser
	}
	q := r.URL.Query()
	if v := q.Get("project"); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			return who, httpx.Invalid("invalid_project", "project must be an ID")
		}
		who.topics[aboutProject+":"+id.String()] = aboutProject
	}
	if q.Get("moderation") == "true" {
		if !p.Role.AtLeast(auth.RoleModerator) {
			return who, httpx.ErrForbidden
		}
		who.topics[aboutModeration] = aboutModeration
	}
	if len(who.topics) == 0 {
		return who, httpx.Invalid("nothing_to_follow", "sign in or name a project")
	}
	return who, nil
}

// events is the stream for browsers and networks without WebTransport.
func (l *live) events(w http.ResponseWriter, r *http.Request) error {
	who, err := l.audience(r)
	if err != nil {
		return err
	}
	c, err := l.join(who)
	if err != nil {
		return err
	}
	defer l.leave(c)
	rc := http.NewResponseController(w)
	// The limits of the server are for ordinary requests.
	if err := rc.SetReadDeadline(time.Time{}); err != nil {
		return err
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("X-Accel-Buffering", "no")
	l.pass(r.Context(), httpx.Draining(r.Context()), c, func(name string) error {
		if err := rc.SetWriteDeadline(time.Now().Add(writeWithin)); err != nil {
			return err
		}
		line := ": still here\n\n"
		if name != "" {
			line = "data: " + name + "\n\n"
		}
		if _, err := io.WriteString(w, line); err != nil {
			return err
		}
		return rc.Flush()
	})
	return nil
}

// pass writes the news of a listener, and an empty name now and then, until either side ends.
func (l *live) pass(ctx context.Context, draining <-chan struct{}, c *listener, write func(string) error) {
	end, beat := time.NewTimer(listenFor), time.NewTicker(heartbeat)
	defer end.Stop()
	defer beat.Stop()
	if write("") != nil { // the first bytes say that it works
		return
	}
	for {
		var name string
		select {
		case <-ctx.Done():
			return
		case <-draining:
			return
		case <-end.C: // the session may have ended since; the page comes back with what it has now
			return
		case <-c.gone:
			return
		case <-beat.C:
		case name = <-c.news:
		}
		if write(name) != nil {
			return
		}
	}
}

// ticket lets the same page in over WebTransport, which sends no cookies.
func (l *live) ticket(w http.ResponseWriter, r *http.Request) error {
	who, err := l.audience(r)
	if err != nil {
		return err
	}
	if l.url == "" {
		return httpx.ErrNotFound
	}
	key := rand.Text()
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()
	for k, t := range l.tickets {
		if now.After(t.until) {
			delete(l.tickets, k)
		}
	}
	if len(l.tickets) >= maxListeners {
		return &httpx.Error{Status: http.StatusTooManyRequests, Code: "too_many_listeners", Detail: "too many open pages"}
	}
	if err := l.renew(now); err != nil {
		return err
	}
	// shortcut: the ticket and the certificate are this replica's; with several, LIVE_URL must name each one
	l.tickets[key] = ticket{who, now.Add(ticketLife)}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"url": l.url + "/live?ticket=" + key, "certificate_hash": l.hash})
	return nil
}

// renew makes the certificate that the ticket vouches for. The caller holds mu.
func (l *live) renew(now time.Time) error {
	if l.cert != nil && now.Sub(l.certDate) < certLife/2 {
		return nil
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	u, err := url.Parse(l.url)
	if err != nil {
		return err
	}
	of := &x509.Certificate{SerialNumber: big.NewInt(now.UnixNano()), Subject: pkix.Name{CommonName: "modkitsu live"},
		NotBefore: now.Add(-24 * time.Hour), NotAfter: now.Add(certLife), // for clocks that are off
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	if ip := net.ParseIP(u.Hostname()); ip != nil {
		of.IPAddresses = []net.IP{ip}
	} else {
		of.DNSNames = []string{u.Hostname()}
	}
	der, err := x509.CreateCertificate(rand.Reader, of, of, &key.PublicKey, key)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(der)
	l.cert, l.hash, l.certDate = &tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, base64.StdEncoding.EncodeToString(sum[:]), now
	return nil
}

// serve is WebTransport, on a UDP port of its own: the proxies in front of the services pass on none.
func (l *live) serve(ctx context.Context) error {
	conn, err := net.ListenPacket("udp", l.addr)
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	defer func() { _ = conn.Close() }()
	mux := http.NewServeMux()
	h3 := &http3.Server{Handler: mux,
		TLSConfig: http3.ConfigureTLSConfig(&tls.Config{MinVersion: tls.VersionTLS13, GetCertificate: func(*tls.ClientHelloInfo) (*tls.Certificate, error) {
			l.mu.Lock()
			defer l.mu.Unlock()
			if l.cert == nil {
				return nil, errors.New("nobody has a ticket")
			}
			return l.cert, nil
		}}),
		QUICConfig: &quic.Config{EnableDatagrams: true, EnableStreamResetPartialDelivery: true, KeepAlivePeriod: heartbeat / 2}}
	webtransport.ConfigureHTTP3Server(h3)
	s := &webtransport.Server{H3: h3, CheckOrigin: func(r *http.Request) bool { return r.Header.Get("Origin") == l.webURL }}
	mux.HandleFunc("/live", func(w http.ResponseWriter, r *http.Request) {
		l.mu.Lock()
		key := r.URL.Query().Get("ticket")
		t, ok := l.tickets[key]
		delete(l.tickets, key)
		l.mu.Unlock()
		if !ok || time.Now().After(t.until) {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		c, err := l.join(t.audience)
		if err != nil {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		defer l.leave(c)
		session, err := s.Upgrade(w, r)
		if err != nil {
			slog.DebugContext(ctx, "webtransport refused", "error", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		defer func() { _ = session.CloseWithError(0, "") }()
		out, err := session.OpenUniStreamSync(session.Context())
		if err != nil {
			return
		}
		l.pass(session.Context(), ctx.Done(), c, func(name string) error {
			if err := out.SetWriteDeadline(time.Now().Add(writeWithin)); err != nil {
				return err
			}
			_, err := io.WriteString(out, name+"\n")
			return err
		})
	})
	stop := context.AfterFunc(ctx, func() { _ = s.Close() })
	defer stop()
	slog.InfoContext(ctx, "webtransport", "addr", conn.LocalAddr().String())
	return s.Serve(conn)
}
