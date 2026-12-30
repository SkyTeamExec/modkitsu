package main

// PayPal, as far as an invoice needs it: a one-time order, its capture, and whether
// a webhook is really theirs. https://developer.paypal.com/docs/api/orders/v2/

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

type paypal struct {
	base, client, secret, webhook string
	http                          *http.Client

	mu    sync.Mutex
	token string
	until time.Time
}

// paypalFromEnv is nil while the variables are not set: then nothing can be paid.
func paypalFromEnv() (*paypal, error) {
	p := &paypal{client: os.Getenv("PAYPAL_CLIENT_ID"), secret: os.Getenv("PAYPAL_CLIENT_SECRET"), webhook: os.Getenv("PAYPAL_WEBHOOK_ID")}
	if p.client == "" && p.secret == "" && p.webhook == "" {
		return nil, nil
	}
	if p.client == "" || p.secret == "" || p.webhook == "" {
		return nil, errors.New("set all of PAYPAL_CLIENT_ID, PAYPAL_CLIENT_SECRET and PAYPAL_WEBHOOK_ID, or none")
	}
	switch mode := cmp.Or(os.Getenv("PAYPAL_MODE"), "sandbox"); mode {
	case "live":
		p.base = "https://api-m.paypal.com"
	case "sandbox":
		p.base = "https://api-m.sandbox.paypal.com"
	default:
		return nil, fmt.Errorf("PAYPAL_MODE is %q; it must be sandbox or live", mode)
	}
	return p, nil
}

// paypalID keeps what goes into an address to what PayPal's ids are made of.
var paypalID = regexp.MustCompile(`^[A-Z0-9]{1,36}$`)

type paypalMoney struct {
	Currency string `json:"currency_code"`
	Value    string `json:"value"`
}

func dollars(cents int) paypalMoney {
	return paypalMoney{"USD", fmt.Sprintf("%d.%02d", cents/100, cents%100)}
}

type paypalCapture struct {
	ID     string      `json:"id"`
	Status string      `json:"status"`
	Amount paypalMoney `json:"amount"`
}

type paypalOrder struct {
	ID     string `json:"id"`
	Status string `json:"status"`
	Units  []struct {
		CustomID string `json:"custom_id"` // our invoice
		Payments struct {
			Captures []paypalCapture `json:"captures"`
		} `json:"payments"`
	} `json:"purchase_units"`
	Links []struct {
		Href string `json:"href"`
		Rel  string `json:"rel"`
	} `json:"links"`
}

func (o paypalOrder) invoice() uuid.UUID {
	if len(o.Units) != 1 {
		return uuid.Nil
	}
	id, _ := uuid.Parse(o.Units[0].CustomID)
	return id
}

func (o paypalOrder) capture() (paypalCapture, bool) {
	if len(o.Units) != 1 || len(o.Units[0].Payments.Captures) == 0 {
		return paypalCapture{}, false
	}
	return o.Units[0].Payments.Captures[0], true
}

type paypalError struct {
	status int
	body   string
}

func (e *paypalError) Error() string { return fmt.Sprintf("PayPal answered %d: %s", e.status, e.body) }

func (p *paypal) do(req *http.Request, out any) error {
	res, err := p.http.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	b, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return err
	}
	if res.StatusCode >= 300 {
		return &paypalError{res.StatusCode, clip(string(b), 500)}
	}
	return json.Unmarshal(b, out)
}

func (p *paypal) access(ctx context.Context) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if time.Now().Before(p.until) {
		return p.token, nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.base+"/v1/oauth2/token", strings.NewReader(url.Values{"grant_type": {"client_credentials"}}.Encode()))
	if err != nil {
		return "", err
	}
	req.SetBasicAuth(p.client, p.secret)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	var out struct {
		Token   string `json:"access_token"`
		Seconds int    `json:"expires_in"`
	}
	if err := p.do(req, &out); err != nil {
		return "", err
	}
	p.token, p.until = out.Token, time.Now().Add(time.Duration(out.Seconds)*time.Second-time.Minute)
	return p.token, nil
}

// call sends body as it is. once makes PayPal do a repeated request one time only.
func (p *paypal) call(ctx context.Context, method, path string, body []byte, once string, out any) error {
	token, err := p.access(ctx)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, method, p.base+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Prefer", "return=representation")
	if once != "" {
		req.Header.Set("PayPal-Request-Id", once)
	}
	return p.do(req, out)
}

// order asks for the money of an invoice and says where its owner agrees to pay it.
func (p *paypal) order(ctx context.Context, invoice uuid.UUID, cents int, what, back string) (id, approve string, err error) {
	body, err := json.Marshal(map[string]any{
		"intent": "CAPTURE",
		"purchase_units": []any{map[string]any{"custom_id": invoice.String(), "description": clip(what, 127),
			"amount": dollars(cents)}},
		"payment_source": map[string]any{"paypal": map[string]any{"experience_context": map[string]any{
			"brand_name": "ModKitsu", "shipping_preference": "NO_SHIPPING", "user_action": "PAY_NOW",
			"return_url": back + "?invoice=" + invoice.String(), "cancel_url": back}}},
	})
	if err != nil {
		return "", "", err
	}
	var o paypalOrder
	if err := p.call(ctx, http.MethodPost, "/v2/checkout/orders", body, uuid.NewString(), &o); err != nil {
		return "", "", err
	}
	for _, l := range o.Links {
		if l.Rel == "payer-action" || l.Rel == "approve" {
			return o.ID, l.Href, nil
		}
	}
	return "", "", errors.New("PayPal gave no page to pay on")
}

func (p *paypal) read(ctx context.Context, order string) (o paypalOrder, err error) {
	if !paypalID.MatchString(order) {
		return o, errors.New("not an order")
	}
	return o, p.call(ctx, http.MethodGet, "/v2/checkout/orders/"+order, nil, "", &o)
}

// collect takes the money of an order that was agreed to.
func (p *paypal) collect(ctx context.Context, order string) (o paypalOrder, err error) {
	err = p.call(ctx, http.MethodPost, "/v2/checkout/orders/"+order+"/capture", []byte("{}"), "capture-"+order, &o)
	if e, ok := errors.AsType[*paypalError](err); ok && strings.Contains(e.body, "ORDER_ALREADY_CAPTURED") {
		return p.read(ctx, order) // the webhook and the returning visitor met
	}
	return o, err
}

// refunded says whether all the money of a capture went back.
func (p *paypal) refunded(ctx context.Context, capture string) (bool, error) {
	if !paypalID.MatchString(capture) {
		return false, errors.New("not a capture")
	}
	var c paypalCapture
	err := p.call(ctx, http.MethodGet, "/v2/payments/captures/"+capture, nil, "", &c)
	return c.Status == "REFUNDED", err
}

// genuine asks PayPal whether it sent this webhook.
func (p *paypal) genuine(ctx context.Context, h http.Header, event []byte) (bool, error) {
	about, err := json.Marshal(map[string]string{"auth_algo": h.Get("Paypal-Auth-Algo"), "cert_url": h.Get("Paypal-Cert-Url"),
		"transmission_id": h.Get("Paypal-Transmission-Id"), "transmission_sig": h.Get("Paypal-Transmission-Sig"),
		"transmission_time": h.Get("Paypal-Transmission-Time"), "webhook_id": p.webhook})
	if err != nil {
		return false, err
	}
	// The event goes back byte for byte: the signature is over exactly these.
	body := append(append(append(about[:len(about)-1:len(about)-1], `,"webhook_event":`...), event...), '}')
	var out struct {
		Status string `json:"verification_status"`
	}
	err = p.call(ctx, http.MethodPost, "/v1/notifications/verify-webhook-signature", body, "", &out)
	if e, ok := errors.AsType[*paypalError](err); ok && e.status == http.StatusBadRequest {
		return false, nil // not even the form of a signature
	}
	return out.Status == "SUCCESS", err
}
