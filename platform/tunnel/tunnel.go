// Package tunnel is what the relay and the agent share to carry players: one QUIC
// connection for each node, and in it one stream for each player.
package tunnel

import (
	"crypto"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"io"
	"math/big"
	"time"

	"github.com/quic-go/quic-go"
)

// ALPN names the protocol between node and relay. The relay opens a stream with the
// 16 bytes of a server's id; the node answers Ready or NotRunning, and from then on
// the stream is the player's connection.
const ALPN = "modkitsu-node/1"

// Answers of a node to a new stream.
const (
	Ready      byte = 0
	NotRunning byte = 1
)

// linger is how long the second direction may go on when the first has ended.
const linger = 10 * time.Second

// Config is the QUIC of both ends.
func Config() *quic.Config {
	return &quic.Config{HandshakeIdleTimeout: 10 * time.Second, MaxIdleTimeout: 30 * time.Second,
		KeepAlivePeriod: 10 * time.Second, MaxIncomingStreams: 2000, MaxIncomingUniStreams: -1}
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
