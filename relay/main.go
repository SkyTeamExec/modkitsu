// Command modkitsu-relay carries players to Minecraft servers that no port was
// opened for. Nodes connect to it over QUIC (UDP), launchers over TLS (TCP), on one
// port number. It keeps nothing but its own keys, and asks ModKitsu about everyone.
//
//	RELAY_TOKEN=<token> modkitsu-relay --url https://modkitsu.com --listen :25560
//
// The code is needed once; an admin gets it from the admin page. Another one registers it anew.
package main

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/google/uuid"

	"github.com/UnknowUser0/modkitsu/agent/link"
	"github.com/UnknowUser0/modkitsu/platform/nodeproto"
	"github.com/UnknowUser0/modkitsu/platform/tunnel"
)

var version = "dev" // set when built

// state is what a relay keeps. The private keys never leave it.
type state struct {
	URL  string             `json:"url"`
	ID   uuid.UUID          `json:"id"`
	Sign ed25519.PrivateKey `json:"sign_key"`
	Cert []byte             `json:"certificate"`
	Key  []byte             `json:"certificate_key"`
	// Used is the hash of the last code it was started with, which stays in the environment.
	Used []byte `json:"used,omitempty"`
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx); err != nil && !errors.Is(err, context.Canceled) {
		slog.Error("exit", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	url := flag.String("url", "https://modkitsu.com", "ModKitsu")
	listen := flag.String("listen", ":25560", "where nodes (UDP) and launchers (TCP) connect")
	path := flag.String("state", "/var/lib/modkitsu-relay/state.json", "where the keys of this relay are kept")
	flag.Parse()

	var s state
	b, err := os.ReadFile(*path)
	if err == nil {
		if err := json.Unmarshal(b, &s); err != nil {
			return fmt.Errorf("read %s: %w", *path, err)
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	token := os.Getenv("RELAY_TOKEN")
	used := sha256.Sum256([]byte(token))
	switch {
	case token != "" && !bytes.Equal(used[:], s.Used): // new, or registered anew after it was removed
		fresh, err := enroll(ctx, *url, token, func(s state) error { return save(*path+".try", s) })
		switch {
		case err == nil:
			s = fresh
		case errors.Is(err, errRefused) && s.ID != uuid.Nil:
			// Relays of before remember no code: this is the one they are registered with.
			slog.WarnContext(ctx, "the code was not taken, going on as the relay it is", "error", err)
		case errors.Is(err, errRefused):
			return wait(ctx, err)
		default:
			return err
		}
		s.Used = used[:]
		if err := save(*path, s); err != nil {
			return err
		}
		_ = os.Remove(*path + ".try")
	case s.ID == uuid.Nil:
		return wait(ctx, errors.New("not registered yet: set RELAY_TOKEN to the code from the admin page"))
	}
	r, err := newRelay(s)
	if err != nil {
		return err
	}
	if err := r.serve(ctx, *listen); errors.Is(err, errRemoved) {
		return wait(ctx, err)
	} else if err != nil {
		return err
	}
	return nil
}

// wait is for what only a person can change. To exit would make Docker start it again and again.
func wait(ctx context.Context, reason error) error {
	slog.ErrorContext(ctx, "waiting: make a new code on the admin page and start this relay with it", "reason", reason)
	<-ctx.Done()
	return ctx.Err()
}

var errRefused = errors.New("the code was refused")

func save(path string, s state) error {
	b, err := json.Marshal(s)
	if err != nil {
		return err
	}
	if err := os.WriteFile(path+".new", b, 0o600); err != nil {
		return err
	}
	return os.Rename(path+".new", path)
}

// enroll makes the keys of this relay and registers their public halves. keep runs
// before the token is spent, so that a folder that cannot be written costs nothing.
func enroll(ctx context.Context, base, token string, keep func(state) error) (s state, err error) {
	s.URL = strings.TrimSuffix(base, "/")
	if err := link.Secure(s.URL); err != nil {
		return s, err
	}
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return s, err
	}
	s.Sign = private
	// P-256: the TLS of Windows, which launchers use there, knows no Ed25519.
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return s, err
	}
	cert, err := tunnel.Certificate(key)
	if err != nil {
		return s, err
	}
	s.Cert = cert.Certificate[0]
	if s.Key, err = x509.MarshalPKCS8PrivateKey(key); err != nil {
		return s, err
	}
	if err := keep(s); err != nil {
		return s, fmt.Errorf("keep the keys: %w", err)
	}
	body, err := json.Marshal(map[string]any{"token": token, "sign_key": []byte(public), "pin": nodeproto.Pin(s.Cert)})
	if err != nil {
		return s, err
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.URL+"/v1/relay/enroll", bytes.NewReader(body))
	if err != nil {
		return s, err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return s, err
	}
	defer func() { _ = res.Body.Close() }()
	var out struct {
		ID     uuid.UUID `json:"relay_id"`
		Detail string    `json:"detail"`
	}
	err = json.NewDecoder(io.LimitReader(res.Body, 1<<16)).Decode(&out)
	if err == nil && res.StatusCode == http.StatusUnauthorized {
		return s, fmt.Errorf("%w: %s", errRefused, out.Detail)
	}
	if err != nil || res.StatusCode != http.StatusCreated {
		return s, fmt.Errorf("register: %s: %s", res.Status, out.Detail)
	}
	s.ID = out.ID
	return s, nil
}

func (s state) certificate() (tls.Certificate, error) {
	key, err := x509.ParsePKCS8PrivateKey(s.Key)
	return tls.Certificate{Certificate: [][]byte{s.Cert}, PrivateKey: key}, err
}
