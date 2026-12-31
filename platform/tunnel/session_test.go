package tunnel

import (
	"bytes"
	"crypto/rand"
	"io"
	mrand "math/rand/v2"
	"net"
	"sync"
	"testing"
	"time"
)

// pair is a TCP connection on this machine: both of its ends.
func pair(t *testing.T) (a, b *net.TCPConn) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	c, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	d, err := ln.Accept()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = c.Close(), d.Close() })
	return c.(*net.TCPConn), d.(*net.TCPConn)
}

// ends carries game and server over ways that cut breaks, as launcher and node do.
type ends struct {
	mu   sync.Mutex
	ways []*net.TCPConn
	n    int
}

func (e *ends) cut() {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, w := range e.ways {
		_ = w.SetLinger(0) // what is on its way is lost
		_ = w.Close()
	}
	e.ways = nil
}

func (e *ends) used() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.n
}

func (e *ends) carry(t *testing.T, launcher, node *Session) <-chan error {
	done := make(chan error, 1)
	go func() {
		for !launcher.Done() {
			a, b := pair(t)
			e.mu.Lock()
			e.ways, e.n = append(e.ways, a, b), e.n+1
			e.mu.Unlock()
			go func() {
				g, err := ReadGreeting(b)
				if err == nil {
					_ = node.Answer(b, g)
				}
			}()
			if err := launcher.Ask(a); err == ErrGone {
				done <- err
				return
			}
		}
		done <- nil
	}()
	return done
}

func random(n int) []byte {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return b
}

// Whatever breaks and when, both sides get every byte once and in order.
func TestSessionLosesNothing(t *testing.T) {
	t.Parallel()
	game, launcherEnd := pair(t)
	server, nodeEnd := pair(t)
	launcher, node := NewSession(launcherEnd), NewSession(nodeEnd)
	var e ends
	done := e.carry(t, launcher, node)
	up, down := random(6<<20), random(24<<20) // more than is kept for sending again
	stop := make(chan struct{})
	go func() {
		for {
			select {
			case <-stop:
				return
			case <-time.After(time.Duration(5+mrand.IntN(60)) * time.Millisecond):
				e.cut()
			}
		}
	}()
	slow := func(c *net.TCPConn, b []byte) {
		for len(b) > 0 {
			n := min(len(b), 1+mrand.IntN(100_000))
			if _, err := c.Write(b[:n]); err != nil {
				t.Error(err)
				return
			}
			b = b[n:]
			time.Sleep(time.Millisecond)
		}
		_ = c.CloseWrite()
	}
	go slow(game, up)
	go slow(server, down)
	var wg sync.WaitGroup
	for _, x := range []struct {
		c    *net.TCPConn
		want []byte
	}{{game, down}, {server, up}} {
		wg.Go(func() {
			_ = x.c.SetReadDeadline(time.Now().Add(60 * time.Second))
			got, err := io.ReadAll(x.c)
			if err != nil || !bytes.Equal(got, x.want) {
				t.Errorf("got %d of %d bytes, the same: %v, %v", len(got), len(x.want), bytes.Equal(got, x.want), err)
			}
		})
	}
	wg.Wait()
	close(stop)
	select {
	case err := <-done:
		if err != nil && err != ErrGone {
			t.Error(err)
		}
	case <-time.After(15 * time.Second):
		t.Error("the session does not end")
	}
	if n := e.used(); n < 5 {
		t.Errorf("only %d ways were used", n)
	}
}

// A way that says nothing any more is given up, though nobody closed it.
func TestSessionLeavesASilentWay(t *testing.T) {
	t.Parallel()
	_, local := pair(t)
	s := NewSession(local)
	defer s.Close()
	a, b := pair(t)
	go func() {
		_, _ = ReadGreeting(b)
		_, _ = b.Write(make([]byte, 9)) // welcome, and then nothing
		_, _ = io.Copy(io.Discard, b)
	}()
	began := time.Now()
	if err := s.Ask(a); err == nil || s.Done() {
		t.Fatalf("a silent way was kept: %v", err)
	}
	if took := time.Since(began); took < deaf-time.Second || took > deaf+3*time.Second {
		t.Errorf("it took %v", took)
	}
}

// A game that is busy, such as with loading a world, is not a broken way.
func TestSessionWaitsForASlowGame(t *testing.T) {
	t.Parallel()
	game, launcherEnd := pair(t)
	server, nodeEnd := pair(t)
	launcher, node := NewSession(launcherEnd), NewSession(nodeEnd)
	defer launcher.Close()
	defer node.Close()
	var e ends
	e.carry(t, launcher, node)
	data := random(30 << 20)
	go func() { _, _ = server.Write(data) }()
	time.Sleep(deaf + 3*time.Second)
	got := make([]byte, len(data))
	_ = game.SetReadDeadline(time.Now().Add(30 * time.Second))
	if _, err := io.ReadFull(game, got); err != nil || !bytes.Equal(got, data) {
		t.Fatalf("not the same: %v", err)
	}
	if n := e.used(); n != 1 {
		t.Errorf("%d ways were used", n)
	}
}

// Whoever says nothing before leaving is still heard leaving.
func TestSessionEndsAtOnce(t *testing.T) {
	t.Parallel()
	game, launcherEnd := pair(t)
	server, nodeEnd := pair(t)
	launcher, node := NewSession(launcherEnd), NewSession(nodeEnd)
	var e ends
	done := e.carry(t, launcher, node)
	_ = server.Close()
	_ = game.SetReadDeadline(time.Now().Add(5 * time.Second))
	if b, err := io.ReadAll(game); err != nil || len(b) != 0 {
		t.Fatalf("%q, %v", b, err)
	}
	_ = game.Close()
	select {
	case err := <-done:
		if err != nil {
			t.Error(err)
		}
	case <-time.After(5 * time.Second):
		t.Error("the session does not end")
	}
}

func TestSessionRefusesNonsense(t *testing.T) {
	t.Parallel()
	_, local := pair(t)
	s := NewSession(local)
	defer s.Close()
	for name, said := range map[string][]byte{
		"a large frame":       {frameData, 0xff, 0, 0, 0},
		"an unknown frame":    {9, 0, 0, 0, 0},
		"acknowledging ahead": {frameAck, 0, 0, 0, 8, 0, 0, 0, 0, 0, 0, 0, 5},
	} {
		a, b := pair(t)
		go func() { _, _ = b.Write(said); _, _ = io.Copy(io.Discard, b) }()
		if err := s.Answer(a, Greeting{}); err == nil {
			t.Errorf("%s was taken", name)
		}
	}
	if s.Done() {
		t.Error("nonsense ended the session")
	}
}
