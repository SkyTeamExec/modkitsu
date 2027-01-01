package main

// The same news that lands in the inbox, sent to an address of the owner's choosing: a Discord or
// Slack channel, or a program of theirs.

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/UnknowUser0/modkitsu/platform/httpx"
)

// hookClient calls addresses that strangers chose: only public ones, and no redirects.
func hookClient(dialable func(netip.Addr) bool, roots *x509.CertPool) *http.Client {
	var d net.Dialer
	return &http.Client{
		Timeout:       10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12},
			DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
				host, port, err := net.SplitHostPort(address)
				if err != nil {
					return nil, err
				}
				ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
				if err != nil {
					return nil, err
				}
				// The address that was checked is the one that is dialled.
				i := slices.IndexFunc(ips, dialable)
				if i < 0 {
					return nil, errors.New("not a public address")
				}
				return d.DialContext(ctx, network, net.JoinHostPort(ips[i].Unmap().String(), port))
			},
		},
	}
}

// post says one thing. Discord reads content and Slack reads text.
func (a *api) post(ctx context.Context, address, event, message string) error {
	body, err := json.Marshal(map[string]string{"event": event, "content": message, "text": message})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, address, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "ModKitsu (https://modkitsu.com)")
	res, err := a.hooks.Do(req)
	if err != nil {
		return err
	}
	_ = res.Body.Close()
	if res.StatusCode/100 != 2 {
		return fmt.Errorf("it answered %s", res.Status)
	}
	return nil
}

// notify tells the webhooks of people, without holding up who noticed. A message that does not
// arrive is not sent again: the inbox has it too.
func (a *api) notify(ctx context.Context, people []uuid.UUID, event, message string) {
	rows, _ := a.pool.Query(ctx, "SELECT url FROM webhooks WHERE user_id = ANY($1)", people)
	addresses, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		slog.WarnContext(ctx, "webhooks", "error", err)
		return
	}
	for _, address := range addresses {
		go func() {
			if err := a.post(context.WithoutCancel(ctx), address, event, message); err != nil {
				// The address is a secret of its owner's, so it is not written down.
				slog.InfoContext(ctx, "a webhook did not take a message", "event", event)
			}
		}()
	}
}

func (a *api) getWebhook(w http.ResponseWriter, r *http.Request) error {
	var address string
	err := a.pool.QueryRow(r.Context(), "SELECT url FROM webhooks WHERE user_id = $1", caller(r).UserID).Scan(&address)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"url": address})
	return nil
}

func (a *api) putWebhook(w http.ResponseWriter, r *http.Request) error {
	in, ok := httpx.DecodeJSON[struct {
		URL string `json:"url"`
	}](w, r)
	if !ok {
		return nil
	}
	u, err := url.Parse(in.URL)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || len(in.URL) > 500 {
		return httpx.Invalid("invalid_url", "the address must be an https one of at most 500 characters")
	}
	if err := a.post(r.Context(), in.URL, "test", "ModKitsu will tell this address when a server crashes or a node goes quiet."); err != nil {
		return httpx.Invalid("webhook_refused", "a test message could not be delivered to this address")
	}
	if _, err := a.pool.Exec(r.Context(), `INSERT INTO webhooks (user_id, url) VALUES ($1, $2)
		ON CONFLICT (user_id) DO UPDATE SET url = $2`, caller(r).UserID, in.URL); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (a *api) deleteWebhook(w http.ResponseWriter, r *http.Request) error {
	if _, err := a.pool.Exec(r.Context(), "DELETE FROM webhooks WHERE user_id = $1", caller(r).UserID); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
