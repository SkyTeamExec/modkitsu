package main

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc"

	catalogv1 "github.com/UnknowUser0/modkitsu/api/proto/catalog/v1"
	"github.com/UnknowUser0/modkitsu/platform/auth"
	"github.com/UnknowUser0/modkitsu/platform/event"
	"github.com/UnknowUser0/modkitsu/platform/testkit"
	"github.com/UnknowUser0/modkitsu/platform/testkit/svctest"
)

type fakeCatalog struct {
	catalogv1.UnimplementedCatalogServiceServer
	mu     sync.Mutex
	shares map[string][]*catalogv1.Share
}

func (f *fakeCatalog) ListShares(_ context.Context, r *catalogv1.ListSharesRequest) (*catalogv1.ListSharesResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := &catalogv1.ListSharesResponse{}
	for _, id := range r.ProjectIds {
		out.Projects = append(out.Projects, &catalogv1.ProjectShares{ProjectId: id, Shares: f.shares[id]})
	}
	return out, nil
}

type app struct {
	svctest.Running
	catalog *fakeCatalog
}

type who = *svctest.Caller

func as(role auth.Role) who { c := svctest.NewCaller(role); return &c }

func start(t *testing.T) app {
	t.Helper()
	redisURL, _ := testkit.Redis(t)
	catalog := &fakeCatalog{shares: map[string][]*catalogv1.Share{}}
	grpcAddr := svctest.GRPC(t, func(s *grpc.Server) { catalogv1.RegisterCatalogServiceServer(s, catalog) })
	def, err := newService(settings{
		Env:         auth.Env{IdentityAddr: svctest.Identity(t), RedisURL: redisURL, PerIP: 100000, PerCaller: 100000},
		CatalogAddr: grpcAddr,
	})
	if err != nil {
		t.Fatal(err)
	}
	return app{svctest.Service(t, def), catalog}
}

func (a app) want(t *testing.T, c who, method, path, body string, status int, code string) svctest.Response {
	t.Helper()
	return svctest.Want(t, c, method, a.URL+path, body, status, code)
}

// ago is the month n months before this one.
func ago(n int) time.Time {
	now := time.Now().UTC()
	return time.Date(now.Year(), now.Month()-time.Month(n), 1, 0, 0, 0, 0, time.UTC)
}
func period(n int) string { return ago(n).Format("2006-01") }

// close announces every day of a month as analytics does, with the views on its
// first day, last day first and each announcement twice.
func (a app) close(t *testing.T, m time.Time, views map[uuid.UUID]int) {
	t.Helper()
	var days int
	for d := m.AddDate(0, 1, -1); !d.Before(m); d = d.AddDate(0, 0, -1) {
		projects := []map[string]any{}
		if d.Equal(m) {
			for id, v := range views {
				projects = append(projects, map[string]any{"project_id": id, "views": v, "downloads": 99})
			}
		}
		data := map[string]any{"day": d.Format(time.DateOnly), "part": 1, "parts": 1, "projects": projects}
		a.Publish(t, dayClosed, data)
		a.Publish(t, dayClosed, data)
		days++
	}
	svctest.Eventually(t, "the days of "+m.Format("2006-01"), func() bool {
		return a.Str(t, "SELECT count(*)::text FROM day_parts WHERE day >= $1 AND day < $2", m, m.AddDate(0, 1, 0)) == itoa(days)
	})
}

func itoa(n int) string { b, _ := json.Marshal(n); return string(b) }

// unbalanced counts the ledger transactions that do not sum to zero.
func (a app) ledger(t *testing.T) (transactions, unbalanced string) {
	t.Helper()
	return a.Str(t, "SELECT count(*)::text FROM ledger_transactions"),
		a.Str(t, "SELECT count(*)::text FROM (SELECT 1 FROM ledger_entries GROUP BY transaction_id, currency HAVING sum(amount_micros) <> 0) u")
}

func (a app) balance(t *testing.T, c who) float64 {
	t.Helper()
	return a.want(t, c, "GET", "/v1/me/revenue", "", 200, "").Body["balance_micros"].(float64)
}

func TestSettleAndReverse(t *testing.T) {
	a := start(t)
	admin, owner, helper, other := as(auth.RoleAdmin), as(auth.RoleUser), as(auth.RoleUser), as(auth.RoleUser)
	big, small := uuid.New(), uuid.New()
	a.catalog.shares[big.String()] = []*catalogv1.Share{{UserId: owner.ID.String(), ShareBps: 7000}, {UserId: helper.ID.String(), ShareBps: 3000}}
	a.catalog.shares[small.String()] = []*catalogv1.Share{{UserId: other.ID.String(), ShareBps: 10000}}
	settle := func(p string, micros string) string { return `{"period":"` + p + `","net_micros":` + micros + `}` }
	const path = "/v1/admin/revenue/settlements"

	// Nothing has been earned: the balance is zero and nothing can be taken out.
	if a.balance(t, owner) != 0 {
		t.Fatal("money from nowhere")
	}
	a.want(t, owner, "POST", "/v1/me/payouts", "", 409, "payouts_disabled")
	a.want(t, owner, "POST", path, settle(period(1), "1000003"), 403, "forbidden")
	a.want(t, admin, "POST", path, settle(period(0), "1000003"), 409, "period_open")
	a.want(t, admin, "POST", path, settle(period(1), "1000003"), 409, "days_open")
	for _, bad := range []string{settle("2027-13", "5"), settle(period(1), "0"), settle(period(1), "-5")} {
		a.want(t, admin, "POST", path, bad, 422, "")
	}
	a.want(t, admin, "POST", path, settle(period(1), "1.5"), 400, "")

	a.close(t, ago(2), nil)
	a.want(t, admin, "POST", path, settle(period(2), "1000003"), 409, "no_views")
	a.close(t, ago(1), map[uuid.UUID]int{big: 2, small: 1})

	// Concurrent calls settle once.
	var wg sync.WaitGroup
	codes := make([]int, 4)
	for i := range codes {
		wg.Go(func() { codes[i] = svctest.Do(t, admin, "POST", a.URL+path, settle(period(1), "1000003")).Status })
	}
	wg.Wait()
	created := 0
	for _, c := range codes {
		if c == 201 {
			created++
		} else if c != 200 {
			t.Fatalf("settle: %v", codes)
		}
	}
	if n, unbalanced := a.ledger(t); created != 1 || n != "1" || unbalanced != "0" {
		t.Fatalf("%d created, %s transactions, %s unbalanced", created, n, unbalanced)
	}
	a.want(t, admin, "POST", path, settle(period(1), "5"), 409, "already_settled")
	// The pool of 800002 splits 533335/266667; the first project then 373335/160000.
	if o, h, s := a.balance(t, owner), a.balance(t, helper), a.balance(t, other); o != 373335 || h != 160000 || s != 266667 {
		t.Fatalf("balances %v %v %v", o, h, s)
	}
	if got := a.Str(t, "SELECT string_agg(account || '=' || amount_micros, ' ') FROM ledger_entries WHERE account NOT LIKE 'user:%'"); !strings.Contains(got, "ad_network=-1000003") || !strings.Contains(got, "platform=200001") {
		t.Fatalf("other accounts: %s", got)
	}
	announced := a.Str(t, "SELECT string_agg(payload->'data'->>'user_ids', ' ') FROM outbox WHERE subject = $1 AND payload->'data'->>'period' = $2", periodSettled, period(1))
	for _, u := range []who{owner, helper, other} {
		if !strings.Contains(announced, u.ID.String()) {
			t.Fatalf("announced %s", announced)
		}
	}

	history := a.want(t, owner, "GET", "/v1/me/revenue", "", 200, "")
	item := history.Body["items"].([]any)[0].(map[string]any)
	if item["period"] != period(1) || item["kind"] != "ad_revenue" || item["amount_micros"] != 373335.0 || history.Body["payouts_enabled"] != false {
		t.Fatalf("history: %s", history.Raw)
	}

	// A correction is a second transaction, made once.
	tx := item["transaction_id"].(string)
	reversal := "/v1/admin/revenue/transactions/" + tx + "/reversal"
	a.want(t, owner, "POST", reversal, "", 403, "forbidden")
	a.want(t, admin, "POST", "/v1/admin/revenue/transactions/"+uuid.NewString()+"/reversal", "", 404, "")
	first := a.want(t, admin, "POST", reversal, "", 201, "")
	a.want(t, admin, "POST", reversal, "", 200, "")
	a.want(t, admin, "POST", "/v1/admin/revenue/transactions/"+first.S("transaction_id")+"/reversal", "", 409, "not_reversible")
	if n, unbalanced := a.ledger(t); n != "2" || unbalanced != "0" || a.balance(t, owner) != 0 || a.balance(t, other) != 0 {
		t.Fatalf("after reversal: %s transactions, %s unbalanced, owner %v", n, unbalanced, a.balance(t, owner))
	}
	// Then the period can be settled with the right amount.
	a.want(t, admin, "POST", path, settle(period(1), "2000000"), 201, "")
	if a.balance(t, other) != 533333 {
		t.Fatalf("settled again: %v", a.balance(t, other))
	}
	list := a.want(t, admin, "GET", path, "", 200, "")
	if len(list.Body["items"].([]any)) != 2 {
		t.Fatalf("settlements: %s", list.Raw)
	}
	if got := a.Str(t, "SELECT string_agg(action, ',' ORDER BY id) FROM audit_log"); got != "settle,reverse,settle" {
		t.Fatalf("audit: %s", got)
	}
}

func TestLedgerIsEnforcedByTheDatabase(t *testing.T) {
	a := start(t)
	ctx := context.Background()
	insert := func(amounts ...int64) error {
		tx, err := a.Pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		id := uuid.New()
		if _, err := tx.Exec(ctx, "INSERT INTO ledger_transactions (id, idempotency_key, kind) VALUES ($1, $2, 'ad_revenue')", id, id.String()); err != nil {
			t.Fatal(err)
		}
		for _, v := range amounts {
			// An unbalanced transaction stands until it tries to commit.
			if _, err := tx.Exec(ctx, "INSERT INTO ledger_entries (id, transaction_id, account, amount_micros) VALUES (uuidv7(), $1, 'x', $2)", id, v); err != nil {
				t.Fatal(err)
			}
		}
		return tx.Commit(ctx)
	}
	if err := insert(5, -4); err == nil || !strings.Contains(err.Error(), "does not sum to zero") {
		t.Fatalf("unbalanced: %v", err)
	}
	if err := insert(5, -3, -2); err != nil {
		t.Fatal(err)
	}
	a.Exec(t, "INSERT INTO audit_log (actor_id, action, target_id) VALUES (uuidv7(), 'x', uuidv7())")
	for _, sql := range []string{
		"UPDATE ledger_entries SET amount_micros = 1", "DELETE FROM ledger_entries", "TRUNCATE ledger_entries",
		"UPDATE ledger_transactions SET kind = 'payout'", "TRUNCATE ledger_transactions CASCADE", "DELETE FROM audit_log", "TRUNCATE audit_log",
	} {
		if _, err := a.Pool.Exec(ctx, sql); err == nil || !strings.Contains(err.Error(), "append only") {
			t.Errorf("%s: %v", sql, err)
		}
	}
	svctest.AppendOnly(t, a.App, "audit_log", "ledger_entries", "ledger_transactions")
}

func TestRates(t *testing.T) {
	a := start(t)
	admin := as(auth.RoleAdmin)
	const path = "/v1/admin/revenue/rates"
	a.want(t, as(auth.RoleModerator), "GET", path, "", 403, "forbidden")
	rate := func(p, bps string) string { return `{"period":"` + p + `","creator_bps":` + bps + `}` }
	for _, p := range []string{period(1), period(0)} {
		a.want(t, admin, "POST", path, rate(p, "9000"), 409, "not_future")
	}
	a.want(t, admin, "POST", path, rate(period(-1), "10001"), 422, "invalid_rate")
	a.want(t, admin, "POST", path, rate(period(-2), "9000"), 204, "")
	// A rate that is not yet in force can still be changed.
	a.want(t, admin, "POST", path, rate(period(-2), "8500"), 204, "")
	list := a.want(t, admin, "GET", path, "", 200, "")
	if !strings.Contains(list.Raw, `"creator_bps":8500`) || !strings.Contains(list.Raw, `"creator_bps":8000`) || strings.Contains(list.Raw, "9000") {
		t.Fatalf("rates: %s", list.Raw)
	}
	// The log keeps what each change replaced.
	if got := a.Str(t, "SELECT string_agg((detail->>'old_creator_bps') || '>' || (detail->>'new_creator_bps'), ',' ORDER BY id) FROM audit_log WHERE action = 'set_rate'"); got != "8000>9000,9000>8500" {
		t.Fatalf("audit of rates: %s", got)
	}
	// Each period keeps the rate that was in force at its start.
	for p, want := range map[int]int64{1: 8000, 0: 8000, -1: 8000, -2: 8500, -7: 8500} {
		got, err := rateFor(context.Background(), a.Pool, ago(p))
		if err != nil || got != want {
			t.Errorf("rate of %s = %d, %v; want %d", period(p), got, err, want)
		}
	}
}

func TestDeletedAccountGetsNothing(t *testing.T) {
	a := start(t)
	admin, gone, stays := as(auth.RoleAdmin), as(auth.RoleUser), as(auth.RoleUser)
	p := uuid.New()
	// Catalog may not have heard yet.
	a.catalog.shares[p.String()] = []*catalogv1.Share{{UserId: gone.ID.String(), ShareBps: 5000}, {UserId: stays.ID.String(), ShareBps: 5000}}
	a.Publish(t, event.UserDeleted, map[string]any{"user_id": gone.ID})
	a.close(t, ago(1), map[uuid.UUID]int{p: 1})
	svctest.Eventually(t, "erasure", func() bool { return a.Str(t, "SELECT count(*)::text FROM deleted_users") == "1" })
	a.want(t, admin, "POST", "/v1/admin/revenue/settlements", `{"period":"`+period(1)+`","net_micros":1000}`, 201, "")
	if a.balance(t, gone) != 0 || a.balance(t, stays) != 400 {
		t.Fatalf("%v %v", a.balance(t, gone), a.balance(t, stays))
	}
}

func TestOpenAPIDocumentsEveryRoute(t *testing.T) {
	var patterns []string
	for _, r := range (&api{}).routes() {
		patterns = append(patterns, r.pattern)
	}
	svctest.Documented(t, patterns...)
}
