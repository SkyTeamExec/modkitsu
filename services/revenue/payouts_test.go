package main

import (
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	catalogv1 "github.com/UnknowUser0/modkitsu/api/proto/catalog/v1"
	"github.com/UnknowUser0/modkitsu/platform/auth"
	"github.com/UnknowUser0/modkitsu/platform/event"
	"github.com/UnknowUser0/modkitsu/platform/testkit/svctest"
)

// verified is a caller whose session passed two-factor authentication.
func verified(role auth.Role) who { c := as(role); c.MFA = true; return c }

// earn settles the month n months ago so that c gets micros of it.
func (a app) earn(t *testing.T, c who, n int, micros int64) {
	t.Helper()
	p := uuid.New()
	a.catalog.mu.Lock()
	a.catalog.shares[p.String()] = []*catalogv1.Share{{UserId: c.ID.String(), ShareBps: 10000}}
	a.catalog.mu.Unlock()
	a.close(t, ago(n), map[uuid.UUID]int{p: 1})
	a.want(t, as(auth.RoleAdmin), "POST", "/v1/admin/revenue/settlements", fmt.Sprintf(`{"period":%q,"net_micros":%d}`, period(n), micros*10/8), 201, "")
}

func (a app) figures(t *testing.T, c who) string {
	t.Helper()
	b := a.want(t, c, "GET", "/v1/me/revenue", "", 200, "").Body
	return fmt.Sprintf("%.0f available %.0f processing %.0f total %d pending",
		b["available_micros"], b["processing_micros"], b["balance_micros"], len(b["pending"].([]any)))
}

func ask(id uuid.UUID, method string, micros int64, to string) string {
	return fmt.Sprintf(`{"id":%q,"method":%q,"amount_micros":%d,"destination":%q,"country":"ID"}`, id, method, micros, to)
}

const payoutsPath, decidePath = "/v1/me/payouts", "/v1/admin/revenue/payouts"

func TestPayouts(t *testing.T) {
	a := start(t)
	admin, c, other := verified(auth.RoleAdmin), verified(auth.RoleUser), verified(auth.RoleUser)
	to := "someone@example.test"
	a.earn(t, c, 4, 10_000_000)
	a.earn(t, c, 1, 5_000_000)
	// Two months after a month ended its revenue can be spent, and not before.
	if got := a.figures(t, c); got != "10000000 available 0 processing 15000000 total 1 pending" {
		t.Fatal(got)
	}
	date := ago(1).AddDate(0, 1, 59).Format("2006-01-02")
	if raw := a.want(t, c, "GET", "/v1/me/revenue", "", 200, "").Raw; !strings.Contains(raw, `"pending":[{"date":"`+date+`","amount_micros":5000000}]`) {
		t.Fatalf("pending: %s", raw)
	}

	// Off until an administrator turns a method on.
	a.want(t, c, "POST", payoutsPath, ask(uuid.New(), "paypal", 2_000_000, to), 409, "payouts_disabled")
	method := `{"enabled":true,"fee_bps":384,"min_fee_micros":250000,"minimum_micros":1000000}`
	a.want(t, c, "PUT", "/v1/admin/revenue/methods/paypal", method, 403, "forbidden")
	a.want(t, admin, "PUT", "/v1/admin/revenue/methods/cash", method, 404, "")
	a.want(t, admin, "PUT", "/v1/admin/revenue/methods/paypal", `{"enabled":true,"fee_bps":0,"min_fee_micros":5,"minimum_micros":5}`, 422, "invalid_method")
	for _, m := range []string{"paypal", "usdc", "gift_card", "charity"} {
		a.want(t, admin, "PUT", "/v1/admin/revenue/methods/"+m, method, 204, "")
	}

	plain := *c
	plain.MFA = false
	a.want(t, &plain, "POST", payoutsPath, ask(uuid.New(), "paypal", 2_000_000, to), 403, "two_factor_needed")
	for name, x := range map[string]struct {
		body string
		code string
	}{
		"no id":         {ask(uuid.Nil, "paypal", 2_000_000, to), "invalid_id"},
		"small":         {ask(uuid.New(), "paypal", 999_999, to), "below_minimum"},
		"negative":      {ask(uuid.New(), "paypal", -5_000_000, to), "below_minimum"},
		"huge":          {ask(uuid.New(), "paypal", 9_000_000_000_000_000_000, to), "below_minimum"},
		"no address":    {ask(uuid.New(), "paypal", 2_000_000, "someone"), "invalid_destination"},
		"named address": {ask(uuid.New(), "paypal", 2_000_000, "A <a@b.test>"), "invalid_destination"},
		"wallet":        {ask(uuid.New(), "usdc", 2_000_000, "0x12"), "invalid_destination"},
		"charity":       {ask(uuid.New(), "charity", 2_000_000, "x"), "invalid_destination"},
		"country":       {strings.Replace(ask(uuid.New(), "gift_card", 2_000_000, to), `"ID"`, `"id"`, 1), "invalid_country"},
	} {
		t.Run(name, func(t *testing.T) { a.want(t, c, "POST", payoutsPath, x.body, 422, x.code) })
	}
	a.want(t, c, "POST", payoutsPath, ask(uuid.New(), "cash", 2_000_000, to), 409, "method_unavailable")
	a.want(t, c, "POST", payoutsPath, ask(uuid.New(), "paypal", 10_000_001, to), 409, "not_enough")

	// At once, twice: one request with one ID, and no more than there is.
	same, codes := uuid.New(), make([]int, 6)
	var wg sync.WaitGroup
	for i := range codes {
		id := same
		if i >= 3 {
			id = uuid.New()
		}
		wg.Go(func() {
			codes[i] = svctest.Do(t, c, "POST", a.URL+payoutsPath, ask(id, "paypal", 10_000_000, to)).Status
		})
	}
	wg.Wait()
	if got := a.figures(t, c); got != "0 available 10000000 processing 5000000 total 1 pending" {
		t.Fatalf("%s after %v", got, codes)
	}
	if n, unbalanced := a.ledger(t); n != "3" || unbalanced != "0" {
		t.Fatalf("%s transactions, %s unbalanced", n, unbalanced)
	}

	open := a.want(t, admin, "GET", decidePath, "", 200, "")
	item := open.Body["items"].([]any)[0].(map[string]any)
	id := item["id"].(string)
	// 3.84% of $10 is more than the lowest fee, and $9.616 cannot be sent.
	if len(open.Body["items"].([]any)) != 1 || item["destination"] != to || item["fee_micros"] != 390_000.0 || item["country"] != "" {
		t.Fatalf("queue: %s", open.Raw)
	}
	a.want(t, c, "GET", decidePath, "", 403, "forbidden")
	if mine := a.want(t, c, "GET", "/v1/me/revenue", "", 200, ""); strings.Contains(mine.Raw, to) || !strings.Contains(mine.Raw, "s…@example.test") {
		t.Fatalf("the address should be shortened: %s", mine.Raw)
	}
	a.want(t, other, "POST", payoutsPath, ask(uuid.MustParse(id), "paypal", 2_000_000, to), 409, "id_taken")

	// Only its owner takes it back, once, and the money returns.
	a.want(t, other, "DELETE", payoutsPath+"/"+id, "", 404, "")
	a.want(t, c, "DELETE", payoutsPath+"/"+id, "", 204, "")
	a.want(t, c, "DELETE", payoutsPath+"/"+id, "", 409, "already_decided")
	if got := a.figures(t, c); got != "10000000 available 0 processing 15000000 total 1 pending" {
		t.Fatal(got)
	}

	decide := func(id uuid.UUID, decision, note string) string {
		return decidePath + "/" + id.String() + "/decision\n" + fmt.Sprintf(`{"decision":%q,"note":%q}`, decision, note)
	}
	send := func(who who, call string, status int, code string) {
		t.Helper()
		path, body, _ := strings.Cut(call, "\n")
		a.want(t, who, "POST", path, body, status, code)
	}
	paid, refused := uuid.New(), uuid.New()
	a.want(t, c, "POST", payoutsPath, ask(paid, "usdc", 4_000_000, "0x"+strings.Repeat("aB", 20)), 201, "")
	a.want(t, c, "POST", payoutsPath, ask(refused, "gift_card", 3_000_000, to), 201, "")
	send(c, decide(paid, "paid", "x"), 403, "forbidden")
	send(admin, decide(paid, "maybe", "x"), 422, "invalid_decision")
	send(admin, decide(paid, "paid", " "), 422, "invalid_note")
	send(admin, decide(uuid.New(), "paid", "x"), 404, "")
	send(admin, decide(paid, "paid", "reference 42"), 204, "")
	send(admin, decide(paid, "rejected", "x"), 409, "already_decided")
	send(admin, decide(refused, "rejected", "Not sold in your country"), 204, "")
	if got := a.figures(t, c); got != "6000000 available 0 processing 11000000 total 1 pending" {
		t.Fatal(got)
	}
	if n, unbalanced := a.ledger(t); unbalanced != "0" {
		t.Fatalf("%s of %s transactions unbalanced", unbalanced, n)
	}
	if got := a.Str(t, "SELECT count(*)::text FROM payouts WHERE destination IS NOT NULL"); got != "0" {
		t.Fatalf("%s addresses kept after the decision", got)
	}
	if got := a.Str(t, "SELECT string_agg(payload->'data'->>'decision', ',' ORDER BY id) FROM outbox WHERE subject = $1", payoutDecided); got != "paid,rejected" {
		t.Fatalf("announced %s", got)
	}
	if past := a.want(t, admin, "GET", decidePath+"?status=decided", "", 200, ""); len(past.Body["items"].([]any)) != 3 || strings.Contains(past.Raw, to) {
		t.Fatalf("decided: %s", past.Raw)
	}
	if got := a.Str(t, "SELECT string_agg(action, ',' ORDER BY id) FROM audit_log WHERE action LIKE '%\\_payout'"); got != "request_payout,cancel_payout,request_payout,request_payout,paid_payout,rejected_payout" {
		t.Fatalf("audit: %s", got)
	}
}

func TestFeeLeavesWholeCents(t *testing.T) {
	m := payoutMethod{FeeBps: 384, MinFee: 250_000}
	for amount, left := range map[int64]int64{10_000_000: 9_610_000, 1_000_000: 750_000, 1_009_999: 750_000, 255_000: 0, maxNet: 961_600_000_000_000} {
		if got := amount - m.fee(amount); got != left {
			t.Errorf("of %d micros %d are left, want %d", amount, got, left)
		}
	}
}

func TestDeletedAccountLeavesNoPayoutBehind(t *testing.T) {
	a := start(t)
	c := verified(auth.RoleUser)
	a.earn(t, c, 4, 10_000_000)
	a.Exec(t, "UPDATE payout_methods SET enabled = true")
	a.want(t, c, "POST", payoutsPath, ask(uuid.New(), "paypal", 2_000_000, "someone@example.test"), 201, "")
	a.Publish(t, event.UserDeleted, map[string]any{"user_id": c.ID})
	svctest.Eventually(t, "erasure", func() bool {
		return a.Str(t, "SELECT status || coalesce(destination, '') || hint || country FROM payouts") == "cancelled"
	})
	if _, unbalanced := a.ledger(t); unbalanced != "0" {
		t.Fatal("the ledger does not add up")
	}
	a.want(t, c, "POST", payoutsPath, ask(uuid.New(), "paypal", 2_000_000, "someone@example.test"), 403, "forbidden")
}
