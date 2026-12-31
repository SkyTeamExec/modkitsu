// Package tunnel is what the relay and the agent share to carry players: one QUIC
// connection for each node, and in it one stream for each player.
package tunnel

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"io"
	"log/slog"
	"math/big"
	"time"

	"github.com/google/uuid"
	"github.com/quic-go/quic-go"

	"github.com/UnknowUser0/modkitsu/platform/nodeproto"
)

// The protocols a relay speaks on its UDP port. It opens a stream to a node with a Call;
// the node answers with one byte, and from then on the stream is the player's connection:
// the frames of a session if the call has one. Between relays the same, with the id of
// the node in front.
const (
	ALPN      = "modkitsu-node/2"
	RelayALPN = "modkitsu-relay/1"
)

// Answers to a new stream.
const (
	Ready      byte = 0
	NotRunning byte = 1
	NoWay      byte = 2 // a relay cannot reach the node
)

// Call is what a stream begins with.
type Call struct {
	Server  uuid.UUID
	Session uuid.UUID // zero for a connection that ends with its way, or Voice
}

// linger is how long the second direction may go on when the first has ended.
const linger = 10 * time.Second

// Config is the QUIC of both ends.
func Config() *quic.Config {
	return &quic.Config{HandshakeIdleTimeout: 10 * time.Second, MaxIdleTimeout: 10 * time.Second,
		KeepAlivePeriod: 2 * time.Second, MaxIncomingStreams: 2000, MaxIncomingUniStreams: -1}
}

// Certificate carries the public half of key. Nobody vouches for it: each end knows
// the other's key or certificate from ModKitsu.
func Certificate(key crypto.Signer) (tls.Certificate, error) {
	of := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "modkitsu"},
		NotBefore: time.Now().Add(-24 * time.Hour), NotAfter: time.Now().AddDate(50, 0, 0),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth}}
	der, err := x509.CreateCertificate(rand.Reader, of, of, key.Public(), key)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, err
}

// Dial connects to the relay at address, as the holder of me. Exactly the certificate
// with this pin is right, as nobody vouches for it.
func Dial(ctx context.Context, address, pin, alpn string, me tls.Certificate) (*quic.Conn, error) {
	return quic.DialAddr(ctx, address, &tls.Config{MinVersion: tls.VersionTLS13, NextProtos: []string{alpn},
		Certificates:       []tls.Certificate{me},
		InsecureSkipVerify: true, //nolint:gosec // VerifyPeerCertificate below
		VerifyPeerCertificate: func(raw [][]byte, _ [][]*x509.Certificate) error {
			if len(raw) == 0 || nodeproto.Pin(raw[0]) != pin {
				return errors.New("this is not the relay ModKitsu named")
			}
			return nil
		}}, Config())
}

// Keep calls connect again and again until ctx ends, with longer waits while it fails.
func Keep(ctx context.Context, relay string, connect func(context.Context) error) {
	for attempt := 0; ; attempt++ {
		started := time.Now()
		err := connect(ctx)
		if ctx.Err() != nil {
			return
		}
		slog.WarnContext(ctx, "relay lost", "relay", relay, "error", err)
		if time.Since(started) > time.Minute {
			attempt = 0
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(min(time.Second<<min(attempt, 5), 30*time.Second)):
		}
	}
}

// End is one side of a pipe, as *net.TCPConn and *tls.Conn are.
type End interface {
	io.ReadWriteCloser
	CloseWrite() error
	SetDeadline(t time.Time) error
}

// Stream makes a QUIC stream an End.
type Stream struct{ *quic.Stream }

// CloseWrite says that no more comes; what was written still arrives.
func (s Stream) CloseWrite() error { return s.Stream.Close() }

// Close ends both directions.
func (s Stream) Close() error {
	s.CancelRead(0)
	return s.Stream.Close()
}

// Pipe carries bytes both ways until both have ended, and closes both ends.
func Pipe(a, b End) {
	done := make(chan struct{}, 2)
	one := func(to, from End) {
		_, _ = io.Copy(to, from)
		_ = to.CloseWrite()
		done <- struct{}{}
	}
	go one(a, b)
	go one(b, a)
	<-done
	// The last words of the other direction, such as why a player was thrown out.
	late := time.AfterFunc(linger, func() {
		_ = a.SetDeadline(time.Now())
		_ = b.SetDeadline(time.Now())
	})
	<-done
	late.Stop()
	_ = a.Close()
	_ = b.Close()
}
