// Package mtls secures the gRPC connections between services: both ends show a
// certificate of the internal CA, and a server names who may call it.
//
// GRPC_TLS_CERT, GRPC_TLS_KEY and GRPC_TLS_CA are paths. The files are read for
// every new connection, so a renewed certificate needs no restart. With none
// set, only loopback addresses work, in plaintext.
package mtls

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"os"
	"slices"

	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
)

type files struct{ cert, key, ca string }

// Server returns the credentials of a server on the address listen that only the
// services named in callers may call.
func Server(listen string, callers []string) (credentials.TransportCredentials, error) {
	c, plain, err := load(listen, slices.Clone(callers))
	if err != nil || plain != nil {
		return plain, err
	}
	if len(c.callers) == 0 {
		return nil, errors.New("grpc tls: no caller is allowed")
	}
	// Bad files stop the service at start, not at its first call.
	if _, err := c.config(); err != nil {
		return nil, err
	}
	return c, nil
}

// Client returns the credentials to call target, a host:port whose host the
// server's certificate must name. The files are not touched before the first
// connection: a command that never calls needs none.
func Client(target string) (credentials.TransportCredentials, error) {
	c, plain, err := load(target, nil)
	if err != nil || plain != nil {
		return plain, err
	}
	return c, nil
}

// load returns either the TLS credentials or, on loopback without any, plaintext.
func load(addr string, callers []string) (*creds, credentials.TransportCredentials, error) {
	f := files{os.Getenv("GRPC_TLS_CERT"), os.Getenv("GRPC_TLS_KEY"), os.Getenv("GRPC_TLS_CA")}
	if f == (files{}) {
		host, _, err := net.SplitHostPort(addr)
		if ip := net.ParseIP(host); err != nil || (host != "localhost" && (ip == nil || !ip.IsLoopback())) {
			return nil, nil, fmt.Errorf("grpc on %q needs GRPC_TLS_CERT, GRPC_TLS_KEY and GRPC_TLS_CA", addr)
		}
		return nil, insecure.NewCredentials(), nil
	}
	if f.cert == "" || f.key == "" || f.ca == "" {
		return nil, nil, errors.New("grpc tls: set all of GRPC_TLS_CERT, GRPC_TLS_KEY and GRPC_TLS_CA, or none")
	}
	// The embedded value answers Info; every handshake builds its own below.
	base := credentials.NewTLS(&tls.Config{MinVersion: tls.VersionTLS13})
	return &creds{base, f, callers}, nil, nil
}

type creds struct {
	credentials.TransportCredentials
	files   files
	callers []string // of a server
}

func (c *creds) config() (*tls.Config, error) {
	cert, err := tls.LoadX509KeyPair(c.files.cert, c.files.key)
	if err != nil {
		return nil, fmt.Errorf("grpc tls: %w", err)
	}
	pem, err := os.ReadFile(c.files.ca)
	if err != nil {
		return nil, fmt.Errorf("grpc tls: %w", err)
	}
	ca := x509.NewCertPool()
	if !ca.AppendCertsFromPEM(pem) {
		return nil, fmt.Errorf("grpc tls: no certificate in %s", c.files.ca)
	}
	return &tls.Config{
		MinVersion:   tls.VersionTLS13,
		Certificates: []tls.Certificate{cert},
		RootCAs:      ca,
		ClientCAs:    ca,
		ClientAuth:   tls.RequireAndVerifyClientCert,
	}, nil
}

func (c *creds) ClientHandshake(ctx context.Context, authority string, conn net.Conn) (net.Conn, credentials.AuthInfo, error) {
	cfg, err := c.config()
	if err != nil {
		return nil, nil, err
	}
	return credentials.NewTLS(cfg).ClientHandshake(ctx, authority, conn)
}

func (c *creds) ServerHandshake(conn net.Conn) (net.Conn, credentials.AuthInfo, error) {
	cfg, err := c.config()
	if err != nil {
		return nil, nil, err
	}
	// Runs after the chain was verified, also on a resumed session.
	cfg.VerifyConnection = func(s tls.ConnectionState) error {
		peer := s.PeerCertificates[0]
		if !slices.ContainsFunc(c.callers, func(name string) bool { return peer.VerifyHostname(name) == nil }) {
			return fmt.Errorf("grpc tls: %v may not call this service", peer.DNSNames)
		}
		return nil
	}
	return credentials.NewTLS(cfg).ServerHandshake(conn)
}

// Clone shares the value: it never changes. The default would lose the reload.
func (c *creds) Clone() credentials.TransportCredentials { return c }
