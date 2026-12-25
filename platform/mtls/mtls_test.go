package mtls_test

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/health"
	healthv1 "google.golang.org/grpc/health/grpc_health_v1"

	"github.com/UnknowUser0/modkitsu/platform/mtls"
	"github.com/UnknowUser0/modkitsu/platform/mtls/devca"
)

func newCA(t *testing.T) *devca.CA {
	t.Helper()
	ca, err := devca.New()
	if err != nil {
		t.Fatal(err)
	}
	return ca
}

// issue writes a certificate for name and returns its directory.
func issue(t *testing.T, ca *devca.CA, dir, name string) string {
	t.Helper()
	if err := ca.Write(dir, name); err != nil {
		t.Fatal(err)
	}
	return dir
}

func setEnv(t *testing.T, dir string) {
	t.Helper()
	for env, file := range map[string]string{"GRPC_TLS_CERT": "tls.crt", "GRPC_TLS_KEY": "tls.key", "GRPC_TLS_CA": "ca.crt"} {
		path := ""
		if dir != "" {
			path = filepath.Join(dir, file)
		}
		t.Setenv(env, path)
	}
}

// serve runs a server with the certificate in dir that lets "catalog" call it.
func serve(t *testing.T, dir string) string {
	t.Helper()
	setEnv(t, dir)
	creds, err := mtls.Server("127.0.0.1:0", []string{"catalog"})
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := grpc.NewServer(grpc.Creds(creds))
	healthv1.RegisterHealthServer(s, health.NewServer())
	go func() { _ = s.Serve(ln) }()
	t.Cleanup(s.Stop)
	return ln.Addr().String()
}

// client is the credentials of the service whose certificate is in dir, which
// expects to reach "identity".
func client(t *testing.T, dir string) credentials.TransportCredentials {
	t.Helper()
	setEnv(t, dir)
	creds, err := mtls.Client("identity:9090")
	if err != nil {
		t.Fatal(err)
	}
	return creds
}

func call(t *testing.T, addr, authority string, creds credentials.TransportCredentials) error {
	t.Helper()
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(creds), grpc.WithAuthority(authority))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, err = healthv1.NewHealthClient(conn).Check(ctx, &healthv1.HealthCheckRequest{})
	return err
}

func TestCallers(t *testing.T) {
	ca, other := newCA(t), newCA(t)
	addr := serve(t, issue(t, ca, t.TempDir(), "identity"))
	catalog := issue(t, ca, t.TempDir(), "catalog")

	if err := call(t, addr, "identity", client(t, catalog)); err != nil {
		t.Fatalf("allowed caller: %v", err)
	}

	roots := x509.NewCertPool()
	pem, err := os.ReadFile(filepath.Join(catalog, "ca.crt"))
	if err != nil || !roots.AppendCertsFromPEM(pem) {
		t.Fatal("ca", err)
	}
	// Trusts our CA but holds its certificate from another.
	forged := issue(t, other, t.TempDir(), "catalog")
	if err := os.WriteFile(filepath.Join(forged, "ca.crt"), pem, 0o600); err != nil {
		t.Fatal(err)
	}
	for name, creds := range map[string]credentials.TransportCredentials{
		"plaintext":    insecure.NewCredentials(),
		"no cert":      credentials.NewTLS(&tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS13}),
		"wrong CA":     client(t, forged),
		"wrong caller": client(t, issue(t, ca, t.TempDir(), "scan")),
	} {
		if err := call(t, addr, "identity", creds); err == nil {
			t.Errorf("%s was served", name)
		}
	}
	// The client refuses a server that is not who it dialled, or not of its CA.
	if err := call(t, addr, "community", client(t, catalog)); err == nil {
		t.Error("accepted a server under another name")
	}
	impostor := serve(t, issue(t, other, t.TempDir(), "identity"))
	if err := call(t, impostor, "identity", client(t, catalog)); err == nil {
		t.Error("accepted a server of another CA")
	}
}

func TestRenewal(t *testing.T) {
	serverDir, clientDir := t.TempDir(), t.TempDir()
	ca := newCA(t)
	addr := serve(t, issue(t, ca, serverDir, "identity"))
	creds := client(t, issue(t, ca, clientDir, "catalog"))
	if err := call(t, addr, "identity", creds); err != nil {
		t.Fatal(err)
	}
	// Both sides read the files again for the next connection.
	ca = newCA(t)
	issue(t, ca, serverDir, "identity")
	if err := call(t, addr, "identity", creds); err == nil {
		t.Fatal("the server still shows the old certificate")
	}
	issue(t, ca, clientDir, "catalog")
	if err := call(t, addr, "identity", creds); err != nil {
		t.Fatalf("after renewal: %v", err)
	}
}

func TestPlaintextOnlyOnLoopback(t *testing.T) {
	setEnv(t, "")
	for addr, ok := range map[string]bool{
		"127.0.0.1:9090": true, "[::1]:9090": true, "localhost:9090": true,
		":9090": false, "0.0.0.0:9090": false, "identity:9090": false, "10.0.0.1:9090": false, "nonsense": false,
	} {
		if _, err := mtls.Server(addr, []string{"catalog"}); (err == nil) != ok {
			t.Errorf("Server(%q) = %v", addr, err)
		}
		if _, err := mtls.Client(addr); (err == nil) != ok {
			t.Errorf("Client(%q) = %v", addr, err)
		}
	}
	// Half a configuration is a mistake, not a request for plaintext.
	t.Setenv("GRPC_TLS_CA", "ca.crt")
	if _, err := mtls.Client("127.0.0.1:9090"); err == nil {
		t.Error("a partial configuration was accepted")
	}
	// A server finds bad files at start, not at the first call.
	setEnv(t, t.TempDir())
	if _, err := mtls.Server(":9090", []string{"catalog"}); err == nil {
		t.Error("missing files were accepted")
	}
}
