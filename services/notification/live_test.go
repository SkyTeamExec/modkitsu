package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/quic-go/quic-go"
	"github.com/quic-go/quic-go/http3"
	"github.com/quic-go/webtransport-go"

	"github.com/UnknowUser0/modkitsu/platform/auth"
	"github.com/UnknowUser0/modkitsu/platform/event"
	"github.com/UnknowUser0/modkitsu/platform/httpx"
	"github.com/UnknowUser0/modkitsu/platform/testkit/svctest"
)

// lines reads a stream in the background; comments and blanks are left out.
func lines(r io.Reader) <-chan string {
	out := make(chan string, 100)
	go func() {
		defer close(out)
		for s := bufio.NewScanner(r); s.Scan(); {
			if l := strings.TrimPrefix(s.Text(), "data: "); l != "" && !strings.HasPrefix(l, ":") {
				out <- l
			}
		}
	}()
	return out
}

func next(t *testing.T, from <-chan string, want string) {
	t.Helper()
	select {
	case got, ok := <-from:
		if !ok || got != want {
			t.Fatalf("news = %q (open: %v), want %q", got, ok, want)
		}
	case <-time.After(15 * time.Second):
		t.Fatalf("no news, want %q", want)
	}
}

func (a app) stream(t *testing.T, c who, query string) <-chan string {
	t.Helper()
	req, _ := http.NewRequestWithContext(t.Context(), "GET", a.URL+"/v1/live"+query, nil)
	if c != nil {
		req.AddCookie(&http.Cookie{Name: auth.SessionCookie, Value: string(c.Role) + "." + c.ID.String()})
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = res.Body.Close() })
	if res.StatusCode != 200 || res.Header.Get("Content-Type") != "text/event-stream" {
		t.Fatalf("stream = %d %s", res.StatusCode, res.Header.Get("Content-Type"))
	}
	return lines(res.Body)
}

func TestLiveEvents(t *testing.T) {
	a := start(t)
	user, mod, id := newUser(), svctest.NewCaller(auth.RoleModerator), uuid.New()
	a.want(t, nil, "GET", "/v1/live", "", 422, "nothing_to_follow")
	a.want(t, nil, "GET", "/v1/live?project=x", "", 422, "invalid_project")
	a.want(t, nil, "GET", "/v1/live?moderation=true", "", 403, "forbidden")
	a.want(t, user, "GET", "/v1/live?moderation=true", "", 403, "forbidden")
	a.want(t, user, "GET", "/v1/live/ticket", "", 404, "not_found") // no WebTransport here

	visitor := a.stream(t, nil, "?project="+id.String())
	own := a.stream(t, user, "")
	staff := a.stream(t, &mod, "?moderation=true")
	// LISTEN runs beside the server; repeat until it is there.
	svctest.Eventually(t, "the first news", func() bool {
		a.Publish(t, projectChanged, map[string]any{"project_id": id})
		select {
		case got := <-visitor:
			return got == "project"
		case <-time.After(300 * time.Millisecond):
			return false
		}
	})
	a.Publish(t, queueChanged, struct{}{})
	next(t, staff, "moderation")
	a.Publish(t, periodSettled, map[string]any{"period": "2027-01", "user_ids": []uuid.UUID{user.ID}})
	next(t, own, "notifications")
	a.want(t, user, "POST", "/v1/me/notifications/read", `{"ids":[]}`, 204, "")
	next(t, own, "notifications")
	// Another service told that something of theirs changed; it may take a moment until this one listens.
	nc, _, err := event.Connect(a.NATSURL)
	if err != nil {
		t.Fatal(err)
	}
	defer nc.Close()
	tell := event.Live(nc, http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { event.Changed(r.Context(), user.ID, user.ID) }))
	svctest.Eventually(t, "news of a change", func() bool {
		tell.ServeHTTP(nil, httptest.NewRequest("POST", "/", nil))
		select {
		case got := <-own:
			return got == "notifications"
		case <-time.After(300 * time.Millisecond):
			return false
		}
	})
	select {
	case got := <-staff:
		t.Errorf("a moderator heard %q, which is not theirs", got)
	default:
	}
}

func TestWebTransport(t *testing.T) {
	probe, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := probe.LocalAddr().String()
	_ = probe.Close()
	a := start(t, func(s *settings) { s.LiveAddr, s.LiveURL = addr, "https://"+addr })
	user := newUser()
	ticket := a.want(t, user, "GET", "/v1/live/ticket", "", 200, "")

	// As a browser does with serverCertificateHashes.
	dialer := &webtransport.Transport{
		QUICConfig: &quic.Config{EnableDatagrams: true, EnableStreamResetPartialDelivery: true},
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true, NextProtos: []string{http3.NextProtoH3}, // #nosec G402 -- checked by its hash below
			VerifyPeerCertificate: func(raw [][]byte, _ [][]*x509.Certificate) error {
				sum := sha256.Sum256(raw[0])
				cert, err := x509.ParseCertificate(raw[0])
				if err != nil || base64.StdEncoding.EncodeToString(sum[:]) != ticket.S("certificate_hash") {
					return errors.New("another certificate")
				}
				if cert.NotAfter.Sub(cert.NotBefore) > 14*24*time.Hour {
					return errors.New("a browser refuses a certificate for so long")
				}
				return nil
			}}}
	defer func() { _ = dialer.Close() }()
	dial := func(origin string) (*webtransport.Session, error) {
		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
		defer cancel()
		_, s, err := dialer.Dial(ctx, ticket.S("url"), http.Header{"Origin": {origin}})
		return s, err
	}
	s, err := dial("https://mods.example.test")
	if err != nil {
		t.Fatal(err)
	}
	in, err := s.AcceptUniStream(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	news := lines(in)
	n := 0
	svctest.Eventually(t, "news over WebTransport", func() bool {
		n++
		a.Publish(t, periodSettled, map[string]any{"period": uuid.NewString(), "user_ids": []uuid.UUID{user.ID}})
		select {
		case got := <-news:
			return got == "notifications"
		case <-time.After(300 * time.Millisecond):
			return false
		}
	})
	if _, err := dial("https://mods.example.test"); err == nil {
		t.Error("a ticket was good for two")
	}
	ticket = a.want(t, user, "GET", "/v1/live/ticket", "", 200, "")
	if _, err := dial("https://elsewhere.example"); err == nil {
		t.Error("another site got in")
	}
}

func TestLiveLimitsAndCertificate(t *testing.T) {
	l := newLive(settings{LiveURL: "https://live.example.test:4433"}, nil)
	who := audience{caller: "ip:1", topics: map[string]string{"project:1": "project"}}
	var last *listener
	for range maxPerCaller {
		c, err := l.join(who)
		if err != nil {
			t.Fatal(err)
		}
		last = c
	}
	var refused *httpx.Error
	if _, err := l.join(who); !errors.As(err, &refused) || refused.Status != 429 {
		t.Errorf("one caller too many = %v", err)
	}
	l.leave(last)
	c, err := l.join(who)
	if err != nil {
		t.Errorf("after one left = %v", err)
	}
	// Who does not read is let go instead of holding up the others.
	for range cap(c.news) + 2 {
		l.tell("project:1")
	}
	select {
	case <-c.gone:
	default:
		t.Error("a listener that does not read stays")
	}

	now := time.Now()
	if err := l.renew(now); err != nil {
		t.Fatal(err)
	}
	before := l.hash
	if _ = l.renew(now.Add(24 * time.Hour)); l.hash != before {
		t.Error("the certificate changes every day")
	}
	if _ = l.renew(now.Add(certLife / 2)); l.hash == before {
		t.Error("the certificate is never renewed")
	}
}
