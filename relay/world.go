package main

// Worlds: a host holds one line, and for every connection of a guest opens another,
// which the relay joins to the guest's.

import (
	"bufio"
	"crypto/rand"
	"crypto/tls"
	"io"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/UnknowUser0/modkitsu/platform/nodeproto"
	"github.com/UnknowUser0/modkitsu/platform/tunnel"
)

// hostPatience is how long a guest waits for the host's line.
const hostPatience = 10 * time.Second

type hostLine struct {
	conn *tls.Conn
	mu   sync.Mutex // one guest is announced at a time
}

type arrival struct {
	conn *tls.Conn
	in   *bufio.Reader
	done chan struct{}
}

// hold keeps the host's line until it ends, and the world with it.
func (r *relay) hold(id uuid.UUID, c *tls.Conn, in *bufio.Reader) {
	line := &hostLine{conn: c}
	line.mu.Lock()
	r.mu.Lock()
	r.worlds[id] = line
	r.mu.Unlock()
	_ = c.SetDeadline(time.Time{})
	_, err := c.Write([]byte{comeIn})
	line.mu.Unlock()
	if err == nil {
		// The host says nothing more: this ends when the line does.
		_, _ = io.Copy(io.Discard, in)
	}
	r.mu.Lock()
	gone := r.worlds[id] == line
	if gone {
		delete(r.worlds, id)
	}
	r.mu.Unlock()
	if gone {
		r.tell(nodeproto.RelayMessage{Type: nodeproto.TypeGone, World: &id})
	}
}

// announce asks the host for a line and waits for it.
func (r *relay) announce(id uuid.UUID) (arrival, bool) {
	key, answer := rand.Text(), make(chan arrival, 1)
	r.mu.Lock()
	line := r.worlds[id]
	r.coming[key] = answer
	r.mu.Unlock()
	defer func() {
		r.mu.Lock()
		delete(r.coming, key)
		r.mu.Unlock()
	}()
	if line == nil {
		return arrival{}, false
	}
	line.mu.Lock()
	_ = line.conn.SetWriteDeadline(time.Now().Add(hello))
	_, err := io.WriteString(line.conn, "guest "+key+"\n")
	line.mu.Unlock()
	if err != nil {
		_ = line.conn.Close()
		return arrival{}, false
	}
	select {
	case a := <-answer:
		return a, true
	case <-time.After(hostPatience):
		return arrival{}, false
	}
}

// visit carries a guest to the host.
func (r *relay) visit(id uuid.UUID, c *tls.Conn, in *bufio.Reader, first []byte, login bool, refuse func(byte, string)) {
	host, ok := r.announce(id)
	if !ok {
		refuse(refused, "The host of this world is not connected.")
		return
	}
	defer close(host.done)
	ahead, _ := in.Peek(in.Buffered())
	if _, err := host.conn.Write(append(first, ahead...)); err != nil {
		return
	}
	if login {
		_ = c.SetDeadline(time.Time{})
	} else {
		_ = c.SetDeadline(time.Now().Add(looking))
	}
	tunnel.Pipe(c, host.conn)
}

// answerGuest takes the line a host opened for one guest and keeps it until that
// guest is through with it. What it was asked with is the only proof it needs.
func (r *relay) answerGuest(key string, c *tls.Conn, in *bufio.Reader, inside func()) {
	r.mu.Lock()
	answer := r.coming[key]
	delete(r.coming, key)
	r.mu.Unlock()
	if answer == nil {
		return
	}
	inside()
	_ = c.SetDeadline(time.Time{})
	done := make(chan struct{})
	answer <- arrival{c, in, done}
	<-done
}
