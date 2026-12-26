package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// novuClient speaks the few calls of the Novu REST API that are needed; a
// self-hosted Novu serves the same ones as the cloud.
type novuClient struct {
	url, key string
	session  string // in place of the key, while asking for the key
}

var novuHTTP = &http.Client{
	Timeout: 10 * time.Second,
	// The key must not follow a redirect elsewhere.
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// do sends one request. Any status outside 2xx and ok is an error.
func (c *novuClient) do(ctx context.Context, method, path, idempotency string, in, out any, ok ...int) (int, error) {
	var body io.Reader
	if in != nil {
		raw, err := json.Marshal(in)
		if err != nil {
			return 0, err
		}
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.url+path, body)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Authorization", "ApiKey "+c.key)
	if c.session != "" {
		req.Header.Set("Authorization", "Bearer "+c.session)
	}
	req.Header.Set("Content-Type", "application/json")
	if idempotency != "" {
		req.Header.Set("Idempotency-Key", idempotency)
	}
	res, err := novuHTTP.Do(req)
	if err != nil {
		return 0, fmt.Errorf("novu: %w", err)
	}
	defer func() { _ = res.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return 0, fmt.Errorf("novu: %w", err)
	}
	for _, s := range ok {
		if res.StatusCode == s {
			return s, nil
		}
	}
	if res.StatusCode/100 != 2 {
		return res.StatusCode, fmt.Errorf("novu: %s %s = %d %.200s", method, path, res.StatusCode, raw)
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			return res.StatusCode, fmt.Errorf("novu: %w", err)
		}
	}
	return res.StatusCode, nil
}

// mailServer is where Novu sends email through, always over TLS.
type mailServer struct{ Host, Port, User, Password, From string }

// signIn gets the API key with the password of the account that deploy/docker/novu.yaml makes.
func (c *novuClient) signIn(ctx context.Context, account, password string) error {
	var login struct{ Data struct{ Token string } }
	if _, err := c.do(ctx, http.MethodPost, "/v1/auth/login", "", map[string]string{"email": account, "password": password}, &login); err != nil {
		return err
	}
	var environments struct {
		Data []struct {
			Name    string
			APIKeys []struct{ Key string }
		}
	}
	asker := &novuClient{url: c.url, session: login.Data.Token}
	if _, err := asker.do(ctx, http.MethodGet, "/v1/environments", "", nil, &environments); err != nil {
		return err
	}
	for _, e := range environments.Data {
		if e.Name == "Production" && len(e.APIKeys) > 0 {
			c.key = e.APIKeys[0].Key
			return nil
		}
	}
	return errors.New("novu: no key for the Production environment")
}

// useMailServer creates or updates the way out for email, so that changed settings take effect.
func (c *novuClient) useMailServer(ctx context.Context, m mailServer) error {
	const name = "modkitsu-smtp"
	implicit := m.Port == "465" // others start in the clear and must then switch
	in := map[string]any{
		"providerId": "nodemailer", "channel": "email", "name": name, "identifier": name, "active": true, "check": false,
		"credentials": map[string]any{"host": m.Host, "port": m.Port, "user": m.User, "password": m.Password,
			"from": m.From, "senderName": "ModKitsu", "secure": implicit, "requireTls": !implicit},
	}
	var have struct {
		Data []struct {
			ID         string `json:"_id"`
			Identifier string
		}
	}
	if _, err := c.do(ctx, http.MethodGet, "/v1/integrations", "", nil, &have); err != nil {
		return err
	}
	for _, i := range have.Data {
		if i.Identifier == name {
			_, err := c.do(ctx, http.MethodPut, "/v1/integrations/"+i.ID, "", in, nil)
			return err
		}
	}
	_, err := c.do(ctx, http.MethodPost, "/v1/integrations", "", in, nil)
	return err
}

func workflowID(kind string) string { return "modkitsu-" + strings.ReplaceAll(kind, "_", "-") }

// trigger starts the workflow of a kind for one person. id makes a retry safe
// where Novu has idempotency on.
func (c *novuClient) trigger(ctx context.Context, kind, subscriber, email, id, message, url string) error {
	var out struct {
		Data struct {
			Status string `json:"status"`
		} `json:"data"`
	}
	_, err := c.do(ctx, http.MethodPost, "/v1/events/trigger", id, map[string]any{
		"name":          workflowID(kind),
		"to":            map[string]string{"subscriberId": subscriber, "email": email},
		"payload":       map[string]string{"message": message, "url": url},
		"transactionId": id,
	}, &out)
	// Accepted requests can still run nothing, for example without a workflow.
	if err == nil && out.Data.Status != "processed" {
		err = fmt.Errorf("novu: trigger status %q", out.Data.Status)
	}
	return err
}

// forget removes a subscriber and what Novu keeps about them.
func (c *novuClient) forget(ctx context.Context, subscriber string) error {
	_, err := c.do(ctx, http.MethodDelete, "/v2/subscribers/"+subscriber, "", nil, nil, http.StatusNotFound)
	return err
}

// setup creates the workflows that are missing, with the given step types.
// Existing ones are left as somebody may have edited them.
func (c *novuClient) setup(ctx context.Context, steps []string) error {
	controls := map[string]map[string]string{
		// A message holds a project title, which its creator typed: escaped in HTML.
		"email":  {"subject": "{{payload.message}}", "body": `<p>{{payload.message | escape}}</p><p><a href="{{payload.url | escape}}">Open ModKitsu</a></p>`, "editorType": "html"},
		"in_app": {"body": "{{payload.message}}"},
	}
	var list []map[string]any
	for _, s := range steps {
		if controls[s] == nil {
			return fmt.Errorf("unknown step type %q: use email or in_app", s)
		}
		list = append(list, map[string]any{"name": s, "type": s, "controlValues": controls[s]})
	}
	if len(list) == 0 {
		return errors.New("usage: notification setup-novu email [in_app]")
	}
	for _, kind := range kinds {
		id := workflowID(kind)
		status, err := c.do(ctx, http.MethodGet, "/v2/workflows/"+id, "", nil, nil, http.StatusNotFound)
		if err != nil {
			return err
		}
		if status != http.StatusNotFound {
			continue
		}
		if _, err := c.do(ctx, http.MethodPost, "/v2/workflows", "", map[string]any{
			"name": id, "workflowId": id, "active": true, "steps": list,
		}, nil); err != nil {
			return err
		}
	}
	return nil
}
