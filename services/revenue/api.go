package main

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	catalogv1 "github.com/UnknowUser0/modkitsu/api/proto/catalog/v1"
	"github.com/UnknowUser0/modkitsu/platform/auth"
	"github.com/UnknowUser0/modkitsu/platform/httpx"
)

type api struct {
	pool    *pgxpool.Pool
	catalog catalogv1.CatalogServiceClient
}

type route struct {
	pattern string
	rule    auth.Rule
	handle  func(http.ResponseWriter, *http.Request) error
}

// routes is the single list of endpoints; the OpenAPI test walks it. None takes
// an API token. The admin role only counts after two-factor authentication.
func (a *api) routes() []route {
	user, admin := auth.Rule{Role: auth.RoleUser}, auth.Rule{Role: auth.RoleAdmin}
	return []route{
		{"GET /v1/me/revenue", user, a.myRevenue},
		{"POST /v1/me/payouts", user, a.payout},
		{"GET /v1/admin/revenue/rates", admin, a.rates},
		{"POST /v1/admin/revenue/rates", admin, a.setRate},
		{"GET /v1/admin/revenue/settlements", admin, a.settlements},
		{"POST /v1/admin/revenue/settlements", admin, a.settle},
		{"POST /v1/admin/revenue/transactions/{id}/reversal", admin, a.reverse},
	}
}

func (a *api) register(mux *http.ServeMux, m *auth.Middleware) {
	for _, r := range a.routes() {
		mux.Handle(r.pattern, m.Protect(r.rule, httpx.Handle(r.handle)))
	}
}

func caller(r *http.Request) uuid.UUID {
	p, _ := auth.From(r.Context())
	return p.UserID
}

// payoutsEnabled is the switch for paying out. Turning it on needs a payout
// process, which does not exist: there is no other code behind it.
const payoutsEnabled = false

func (a *api) payout(http.ResponseWriter, *http.Request) error {
	return httpx.Conflict("payouts_disabled", "payouts are not available")
}

type entry struct {
	ID            uuid.UUID `json:"id"`
	TransactionID uuid.UUID `json:"transaction_id"`
	Kind          string    `json:"kind"`
	Period        string    `json:"period"`
	Amount        int64     `json:"amount_micros"`
	Currency      string    `json:"currency"`
	CreatedAt     time.Time `json:"created_at"`
}

const page = 50

// myRevenue is what the ledger owes the caller, and how it came to that.
func (a *api) myRevenue(w http.ResponseWriter, r *http.Request) error {
	account := "user:" + caller(r).String()
	before := uuid.Max
	if c := r.URL.Query().Get("cursor"); c != "" {
		var err error
		if before, err = uuid.Parse(c); err != nil {
			return httpx.Invalid("invalid_cursor", "not a cursor of this list")
		}
	}
	var balance int64
	if err := a.pool.QueryRow(r.Context(), "SELECT coalesce(sum(amount_micros), 0)::bigint FROM ledger_entries WHERE account = $1",
		account).Scan(&balance); err != nil {
		return err
	}
	rows, _ := a.pool.Query(r.Context(), `SELECT e.id, t.id, t.kind, coalesce(to_char(s.period, 'YYYY-MM'), ''), e.amount_micros, e.currency, t.created_at
		FROM ledger_entries e JOIN ledger_transactions t ON t.id = e.transaction_id
		LEFT JOIN settlements s ON t.id IN (s.transaction_id, s.reversal_id)
		WHERE e.account = $1 AND e.id < $2 ORDER BY e.id DESC LIMIT $3`, account, before, page+1)
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[entry])
	if err != nil {
		return err
	}
	var next *uuid.UUID
	if len(items) > page {
		items = items[:page]
		next = &items[page-1].ID
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"balance_micros": balance, "currency": "USD", "payouts_enabled": payoutsEnabled, "items": items, "next_cursor": next,
	})
	return nil
}

// month reads "2027-07" as the first day of that month.
func month(period string) (time.Time, error) {
	t, err := time.Parse("2006-01", period)
	if err != nil {
		return t, httpx.Invalid("invalid_period", "a period is a month such as 2027-07")
	}
	return t, nil
}

// thisMonth is the period that is running.
func thisMonth() time.Time {
	now := time.Now().UTC()
	return time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
}

type querier interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

// rateFor is the rate in force when the period began.
func rateFor(ctx context.Context, q querier, period time.Time) (bps int64, err error) {
	err = q.QueryRow(ctx, "SELECT creator_bps FROM share_rates WHERE effective_from <= $1 ORDER BY effective_from DESC LIMIT 1",
		period).Scan(&bps)
	return bps, err
}

func (a *api) rates(w http.ResponseWriter, r *http.Request) error {
	type rate struct {
		Period string `json:"period"`
		Bps    int64  `json:"creator_bps"`
	}
	rows, _ := a.pool.Query(r.Context(), "SELECT to_char(effective_from, 'YYYY-MM'), creator_bps FROM share_rates ORDER BY effective_from DESC LIMIT 100")
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[rate])
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "next_cursor": nil})
	return nil
}

// setRate sets the rate from a coming month on. Running and past periods keep theirs.
func (a *api) setRate(w http.ResponseWriter, r *http.Request) error {
	in, ok := httpx.DecodeJSON[struct {
		Period string `json:"period"`
		Bps    *int64 `json:"creator_bps"`
	}](w, r)
	if !ok {
		return nil
	}
	from, err := month(in.Period)
	if err != nil {
		return err
	}
	if in.Bps == nil || *in.Bps < 0 || *in.Bps > whole {
		return httpx.Invalid("invalid_rate", "the rate is between 0 and 10000 basis points")
	}
	if !from.After(thisMonth()) {
		return httpx.Conflict("not_future", "a rate can only start with a coming month")
	}
	err = pgx.BeginFunc(r.Context(), a.pool, func(tx pgx.Tx) error {
		// Two changes at once would both log the same old rate.
		if _, err := tx.Exec(r.Context(), "LOCK TABLE share_rates IN EXCLUSIVE MODE"); err != nil {
			return err
		}
		old, err := rateFor(r.Context(), tx, from)
		if err != nil {
			return err
		}
		var id uuid.UUID
		if err := tx.QueryRow(r.Context(), `INSERT INTO share_rates (creator_bps, effective_from, created_by) VALUES ($1, $2, $3)
			ON CONFLICT (effective_from) DO UPDATE SET creator_bps = $1, created_by = $3 RETURNING id`, *in.Bps, from, caller(r)).Scan(&id); err != nil {
			return err
		}
		_, err = tx.Exec(r.Context(), "INSERT INTO audit_log (actor_id, action, target_id, detail) VALUES ($1, 'set_rate', $2, $3)",
			caller(r), id, map[string]int64{"old_creator_bps": old, "new_creator_bps": *in.Bps})
		return err
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func audit(ctx context.Context, tx pgx.Tx, actor uuid.UUID, action string, target uuid.UUID) error {
	_, err := tx.Exec(ctx, "INSERT INTO audit_log (actor_id, action, target_id) VALUES ($1, $2, $3)", actor, action, target)
	return err
}

func isNoRows(err error) bool { return errors.Is(err, pgx.ErrNoRows) }
