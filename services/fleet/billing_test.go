package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/UnknowUser0/modkitsu/platform/event"
)

// fakePayPal keeps orders the way PayPal does: made, agreed to by the payer, captured.
type fakePayPal struct {
	*httptest.Server
	mu       sync.Mutex
	invoices map[string]string // by order
	amounts  map[string]string
	status   map[string]string
	captured int  // how often money was taken
	short    bool // the payer paid another amount
	refunded bool
}

func (p *fakePayPal) order(id string) string {
	captures, amount := "", p.amounts[id]
	if p.short {
		amount = "0.01"
	}
	if p.status[id] == "COMPLETED" {
		captures = fmt.Sprintf(`{"id":"CAP%s","status":"COMPLETED","amount":{"currency_code":"USD","value":"%s"}}`, id, amount)
	}
	return fmt.Sprintf(`{"id":"%s","status":"%s","purchase_units":[{"custom_id":"%s","payments":{"captures":[%s]}}],
		"links":[{"rel":"payer-action","href":"https://paypal.example/pay/%s"}]}`, id, p.status[id], p.invoices[id], captures, id)
}

func (p *fakePayPal) agree(id string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.status[id] = "APPROVED"
}

func newFakePayPal(t *testing.T) *fakePayPal {
	p := &fakePayPal{invoices: map[string]string{}, amounts: map[string]string{}, status: map[string]string{}}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/oauth2/token", func(w http.ResponseWriter, r *http.Request) {
		if id, secret, _ := r.BasicAuth(); id != "client" || secret != "secret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(`{"access_token":"T","expires_in":32400}`))
	})
	mux.HandleFunc("POST /v2/checkout/orders", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Units []struct {
				CustomID string `json:"custom_id"`
				Amount   struct{ Value string }
			} `json:"purchase_units"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		p.mu.Lock()
		defer p.mu.Unlock()
		id := fmt.Sprintf("ORDER%d", len(p.status)+1)
		p.invoices[id], p.amounts[id], p.status[id] = in.Units[0].CustomID, in.Units[0].Amount.Value, "PAYER_ACTION_REQUIRED"
		_, _ = w.Write([]byte(p.order(id)))
	})
	mux.HandleFunc("GET /v2/checkout/orders/{id}", func(w http.ResponseWriter, r *http.Request) {
		p.mu.Lock()
		defer p.mu.Unlock()
		_, _ = w.Write([]byte(p.order(r.PathValue("id"))))
	})
	mux.HandleFunc("POST /v2/checkout/orders/{id}/capture", func(w http.ResponseWriter, r *http.Request) {
		p.mu.Lock()
		defer p.mu.Unlock()
		id := r.PathValue("id")
		if p.status[id] != "APPROVED" {
			w.WriteHeader(http.StatusUnprocessableEntity)
			_, _ = w.Write([]byte(`{"details":[{"issue":"ORDER_ALREADY_CAPTURED"}]}`))
			return
		}
		p.status[id] = "COMPLETED"
		p.captured++
		_, _ = w.Write([]byte(p.order(id)))
	})
	mux.HandleFunc("GET /v2/payments/captures/{id}", func(w http.ResponseWriter, r *http.Request) {
		status := "COMPLETED"
		if p.refunded {
			status = "REFUNDED"
		}
		_, _ = w.Write([]byte(`{"status":"` + status + `"}`))
	})
	mux.HandleFunc("POST /v1/notifications/verify-webhook-signature", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Sig   string          `json:"transmission_sig"`
			Hook  string          `json:"webhook_id"`
			Event json.RawMessage `json:"webhook_event"`
		}
		status := "FAILURE"
		if json.NewDecoder(r.Body).Decode(&in) == nil && in.Sig == "good" && in.Hook == "HOOK" && len(in.Event) > 0 {
			status = "SUCCESS"
		}
		if in.Sig == "" { // PayPal refuses to look at what cannot be a signature
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"name":"INVALID_REQUEST"}`))
			return
		}
		_, _ = w.Write([]byte(`{"verification_status":"` + status + `"}`))
	})
	p.Server = httptest.NewServer(mux)
	t.Cleanup(p.Close)
	return p
}

func (a app) webhook(t *testing.T, sig, body string) int {
	t.Helper()
	req, _ := http.NewRequest("POST", a.URL+"/v1/billing/paypal/webhook", strings.NewReader(body))
	req.Header.Set("Paypal-Transmission-Sig", sig)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	return res.StatusCode
}

func billed(t *testing.T) (app, *fakePayPal) {
	p := newFakePayPal(t)
	a := startWith(t, func(s *settings) {
		s.PayPal = &paypal{base: p.URL, client: "client", secret: "secret", webhook: "HOOK"}
		s.OfflineAfter = 200 * time.Millisecond // how often the background looks
	})
	a.open(t)
	return a, p
}

func (a app) days(t *testing.T, user who) string {
	t.Helper()
	return a.Str(t, "SELECT round(extract(epoch FROM expires_at - now()) / 86400)::text FROM user_plans WHERE user_id = $1", user.ID)
}

func TestPayingForAPlan(t *testing.T) {
	a, p := billed(t)
	one, other, admin := newUser(), newUser(), newAdmin()
	big := a.plan(t, admin, `{"name":"Big","price_cents":1050,"period_months":1,"limits":{"servers":5}}`)
	hidden := a.plan(t, admin, `{"name":"Old","price_cents":100,"active":false}`)
	if r := a.want(t, one, "GET", "/v1/plans", "", 200, ""); !strings.Contains(r.Raw, "Big") || strings.Contains(r.Raw, "Old") {
		t.Fatalf("offered: %s", r.Raw)
	}
	a.want(t, one, "POST", "/v1/me/subscription", `{"plan_id":"`+hidden+`"}`, 422, "invalid_plan")
	first := a.want(t, one, "POST", "/v1/me/subscription", `{"plan_id":"`+big+`"}`, 201, "").S("id")
	id := a.want(t, one, "POST", "/v1/me/subscription", `{"plan_id":"`+big+`"}`, 201, "").S("id")
	pay := "/v1/me/invoices/" + id
	a.want(t, one, "POST", "/v1/me/invoices/"+first+"/pay", "", 409, "not_open") // replaced
	a.want(t, other, "POST", pay+"/pay", "", 404, "")
	a.want(t, other, "POST", pay+"/capture", "", 404, "")
	if got := a.want(t, one, "POST", pay+"/pay", "", 200, "").S("url"); got != "https://paypal.example/pay/ORDER1" {
		t.Fatalf("pay at %s", got)
	}
	// Coming back without having agreed pays nothing.
	if s := a.want(t, one, "POST", pay+"/capture", "", 200, "").S("status"); s != "open" {
		t.Fatalf("unpaid is %s", s)
	}
	if r := a.want(t, one, "GET", "/v1/me/plan", "", 200, ""); r.S("name") != "Free" || r.Body["payments"] != true {
		t.Fatalf("plan before paying: %s", r.Raw)
	}
	p.agree("ORDER1")
	// The browser comes back and PayPal calls, at the same time.
	var group sync.WaitGroup
	for range 3 {
		group.Go(func() { a.webhook(t, "good", `{"event_type":"CHECKOUT.ORDER.APPROVED","resource":{"id":"ORDER1"}}`) })
	}
	group.Go(func() { a.want(t, one, "POST", pay+"/capture", "", 200, "") })
	group.Wait()
	if s := a.want(t, one, "POST", pay+"/capture", "", 200, "").S("status"); s != "paid" || p.captured != 1 {
		t.Fatalf("%s, taken %d times", s, p.captured)
	}
	if r := a.want(t, one, "GET", "/v1/me/plan", "", 200, ""); r.S("name") != "Big" || r.Body["renews"] != true || r.Body["expires_at"] == nil {
		t.Fatalf("plan after paying: %s", r.Raw)
	}
	if n := a.Str(t, "SELECT count(*)::text || ' ' || sum(cents) FROM plan_payments"); n != "1 1050" {
		t.Fatalf("payments: %s", n)
	}

	// The next period is added to this one.
	next := a.want(t, one, "POST", "/v1/me/subscription", `{"plan_id":"`+big+`"}`, 201, "").S("id")
	a.want(t, one, "POST", "/v1/me/invoices/"+next+"/pay", "", 200, "")
	p.agree("ORDER2")
	a.want(t, one, "POST", "/v1/me/invoices/"+next+"/capture", "", 200, "")
	if d := a.days(t, one); d < "59" || d > "62" {
		t.Fatalf("two months are %s days", d)
	}

	// Twice as dear: what is left of the old plan counts for half as long.
	huge := a.plan(t, admin, `{"name":"Huge","price_cents":2100,"period_months":1}`)
	up := a.want(t, one, "POST", "/v1/me/subscription", `{"plan_id":"`+huge+`"}`, 201, "").S("id")
	a.want(t, one, "POST", "/v1/me/invoices/"+up+"/pay", "", 200, "")
	p.agree("ORDER3")
	a.want(t, one, "POST", "/v1/me/invoices/"+up+"/capture", "", 200, "")
	if d := a.days(t, one); d < "58" || d > "62" {
		t.Fatalf("a month and half of two are %s days", d)
	}

	// Money that went back takes its period along, and only PayPal can say so.
	refund := `{"event_type":"PAYMENT.CAPTURE.REFUNDED","resource":{"id":"R1","links":[{"rel":"up","href":"https://api.paypal.com/v2/payments/captures/CAPORDER3"}]}}`
	for _, sig := range []string{"forged", ""} {
		if got := a.webhook(t, sig, refund); got != 403 {
			t.Fatalf("webhook signed %q: %d", sig, got)
		}
	}
	if got := a.webhook(t, "good", refund); got != 204 || a.days(t, one) < "58" {
		t.Fatalf("a partial refund took the plan: %d", got)
	}
	p.refunded = true
	for range 2 {
		if got := a.webhook(t, "good", refund); got != 204 {
			t.Fatalf("refund: %d", got)
		}
	}
	if d := a.days(t, one); d < "27" || d > "32" {
		t.Fatalf("after the refund %s days", d)
	}

	a.want(t, one, "DELETE", "/v1/me/subscription", "", 204, "")
	if r := a.want(t, one, "GET", "/v1/me/plan", "", 200, ""); r.S("name") != "Huge" || r.Body["renews"] != false {
		t.Fatalf("after stopping: %s", r.Raw)
	}
	a.Publish(t, event.UserDeleted, map[string]any{"user_id": one.ID})
	within10s(t, "invoices still name the account", func() bool {
		return a.Str(t, "SELECT count(*) FILTER (WHERE user_id IS NOT NULL)::text || count(*) FILTER (WHERE status = 'paid') FROM invoices") == "02"
	})
}

func TestWrongPaymentsGiveNothing(t *testing.T) {
	a, p := billed(t)
	one, admin := newUser(), newAdmin()
	big := a.plan(t, admin, `{"name":"Big","price_cents":1000}`)
	id := a.want(t, one, "POST", "/v1/me/subscription", `{"plan_id":"`+big+`"}`, 201, "").S("id")
	a.want(t, one, "POST", "/v1/me/invoices/"+id+"/pay", "", 200, "")
	p.short = true
	p.agree("ORDER1")
	a.want(t, one, "POST", "/v1/me/invoices/"+id+"/capture", "", 502, "paypal_unavailable")
	if r := a.want(t, one, "GET", "/v1/me/plan", "", 200, ""); r.S("name") != "Free" {
		t.Fatalf("a cent bought %s", r.S("name"))
	}
	// A plan without an end is not sold over.
	a.want(t, admin, "PUT", "/v1/admin/fleet/users/"+one.ID.String()+"/plan", `{"plan_id":"`+big+`"}`, 204, "")
	a.want(t, one, "POST", "/v1/me/subscription", `{"plan_id":"`+big+`"}`, 409, "plan_without_end")

	off := start(t)
	off.open(t)
	off.want(t, one, "POST", "/v1/me/subscription", `{"plan_id":"`+uuid.NewString()+`"}`, 503, "payments_off")
	if got := off.webhook(t, "good", `{}`); got != 404 {
		t.Fatalf("webhook without PayPal: %d", got)
	}
}

func TestInvoicesComeBeforeTheEnd(t *testing.T) {
	a, _ := billed(t)
	one, admin := newUser(), newAdmin()
	big := a.plan(t, admin, `{"name":"Big","price_cents":1000}`)
	if _, err := a.Pool.Exec(t.Context(), "INSERT INTO user_plans (user_id, plan_id, expires_at, renews) VALUES ($1, $2, now() + interval '6 days', true)", one.ID, big); err != nil {
		t.Fatal(err)
	}
	stage := func(told, ends, plan string) {
		t.Helper()
		if _, err := a.Pool.Exec(t.Context(), "UPDATE user_plans SET expires_at = now() + $2::interval WHERE user_id = $1", one.ID, ends); err != nil {
			t.Fatal(err)
		}
		within10s(t, "not told "+told, func() bool {
			return a.Str(t, "SELECT told::text FROM user_plans WHERE user_id = $1", one.ID) == told
		})
		if got := a.want(t, one, "GET", "/v1/me/plan", "", 200, "").S("name"); got != plan {
			t.Fatalf("%s from the end the plan is %s", ends, got)
		}
	}
	stage("1", "6 days", "Big")
	if n := a.Str(t, "SELECT count(*)::text FROM invoices WHERE user_id = $1 AND status = 'open' AND cents = 1000", one.ID); n != "1" {
		t.Fatalf("%s open invoices", n)
	}
	stage("2", "-1 day", "Big") // a few days to pay late
	stage("3", "-4 days", "Free")
	if n := a.Str(t, "SELECT count(*)::text FROM outbox WHERE subject = $1", alertRaised); n == "0" {
		t.Fatal("nobody was told")
	}
}

func TestYearAndSale(t *testing.T) {
	a, p := billed(t)
	one, two, admin := newUser(), newUser(), newAdmin()
	big := a.plan(t, admin, `{"name":"Big","price_cents":1000,"year_price_cents":9000,"discount_percent":25}`)
	monthly := a.plan(t, admin, `{"name":"Monthly","price_cents":1000}`)
	a.want(t, admin, "PATCH", "/v1/admin/fleet/plans/"+big, `{"discount_percent":91}`, 422, "invalid_discount")
	a.want(t, one, "POST", "/v1/me/subscription", `{"plan_id":"`+monthly+`","yearly":true}`, 422, "invalid_period")

	year := a.want(t, one, "POST", "/v1/me/subscription", `{"plan_id":"`+big+`","yearly":true}`, 201, "")
	if year.Body["cents"] != 6750.0 || year.Body["period_months"] != 12.0 {
		t.Fatalf("a year on sale: %s", year.Raw)
	}
	a.want(t, one, "POST", "/v1/me/invoices/"+year.S("id")+"/pay", "", 200, "")
	p.agree("ORDER1")
	a.want(t, one, "POST", "/v1/me/invoices/"+year.S("id")+"/capture", "", 200, "")
	if d := a.days(t, one); d < "365" || d > "366" {
		t.Fatalf("a year is %s days", d)
	}
	// Whoever paid a year is asked for a year again.
	if _, err := a.Pool.Exec(t.Context(), "UPDATE user_plans SET expires_at = now() + interval '6 days' WHERE user_id = $1", one.ID); err != nil {
		t.Fatal(err)
	}
	within10s(t, "no invoice for the next year", func() bool {
		return a.Str(t, "SELECT count(*)::text FROM invoices WHERE user_id = $1 AND status = 'open' AND period_months = 12 AND cents = 6750", one.ID) == "1"
	})

	// A sale that is over changes nothing.
	a.want(t, admin, "PATCH", "/v1/admin/fleet/plans/"+big, `{"discount_percent":25,"discount_until":"2000-01-01T00:00:00Z"}`, 200, "")
	if r := a.want(t, two, "POST", "/v1/me/subscription", `{"plan_id":"`+big+`"}`, 201, ""); r.Body["cents"] != 1000.0 {
		t.Fatalf("after the sale: %s", r.Raw)
	}
}
