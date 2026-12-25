package main

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	catalogv1 "github.com/UnknowUser0/modkitsu/api/proto/catalog/v1"
	"github.com/UnknowUser0/modkitsu/platform/event"
	"github.com/UnknowUser0/modkitsu/platform/httpx"
)

// The accounts besides "user:<id>".
const (
	platformAccount = "platform"
	// Where ad revenue comes from: what the platform has received, negated.
	adAccount = "ad_network"
)

const (
	maxNet       = 1_000_000_000_000_000 // a billion dollars, against typing errors
	usersPerNews = 1000                  // user ids in one settled event
)

type settlement struct {
	Period        string     `json:"period"`
	Net           int64      `json:"net_micros"`
	Bps           int64      `json:"creator_bps"`
	TransactionID uuid.UUID  `json:"transaction_id"`
	ReversalID    *uuid.UUID `json:"reversal_id"`
	CreatedAt     time.Time  `json:"created_at"`
}

const settlementColumns = "to_char(period, 'YYYY-MM'), net_micros, creator_bps, transaction_id, reversal_id, created_at"

func (a *api) settlements(w http.ResponseWriter, r *http.Request) error {
	// ponytail: the latest 100; a cursor when there are more than eight years of months.
	rows, _ := a.pool.Query(r.Context(), "SELECT "+settlementColumns+" FROM settlements ORDER BY period DESC, id DESC LIMIT 100")
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[settlement])
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "next_cursor": nil})
	return nil
}

// lockPeriod makes settling and reversing a period take turns.
func lockPeriod(ctx context.Context, tx pgx.Tx, period time.Time) error {
	_, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended('settle:' || $1, 0))", period.Format("2006-01"))
	return err
}

// settle books the net revenue of a finished month. Repeating the call, at the
// same time or later, books nothing more.
func (a *api) settle(w http.ResponseWriter, r *http.Request) error {
	in, ok := httpx.DecodeJSON[struct {
		Period string `json:"period"`
		Net    int64  `json:"net_micros"`
	}](w, r)
	if !ok {
		return nil
	}
	period, err := month(in.Period)
	if err != nil {
		return err
	}
	if in.Net <= 0 || in.Net > maxNet {
		return httpx.Invalid("invalid_amount", "the net revenue is a positive number of micros")
	}
	ctx := r.Context()
	status := http.StatusCreated
	var out settlement
	err = pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		// Holds off account deletions until the entries are in.
		if _, err := event.Erased(ctx, tx); err != nil {
			return err
		}
		if err := lockPeriod(ctx, tx, period); err != nil {
			return err
		}
		rows, _ := tx.Query(ctx, "SELECT "+settlementColumns+" FROM settlements WHERE period = $1 AND reversal_id IS NULL", period)
		standing, err := pgx.CollectRows(rows, pgx.RowToStructByPos[settlement])
		if err != nil {
			return err
		}
		if len(standing) > 0 {
			if standing[0].Net != in.Net {
				return httpx.Conflict("already_settled", "the period is settled with another amount; reverse that first")
			}
			status, out = http.StatusOK, standing[0]
			return nil
		}
		out, err = a.book(ctx, tx, period, in.Net)
		if err != nil {
			return err
		}
		return audit(ctx, tx, caller(r), "settle", out.TransactionID)
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, status, out)
	return nil
}

// book writes the ledger transaction of a period and announces it.
func (a *api) book(ctx context.Context, tx pgx.Tx, period time.Time, net int64) (out settlement, err error) {
	next := period.AddDate(0, 1, 0)
	if next.After(thisMonth()) {
		return out, httpx.Conflict("period_open", "the month is not over")
	}
	// Every day has to be closed, with all its parts.
	var closed int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM (SELECT 1 FROM day_parts WHERE day >= $1 AND day < $2
		GROUP BY day HAVING count(*) = max(parts)) d`, period, next).Scan(&closed); err != nil {
		return out, err
	}
	if days := next.AddDate(0, 0, -1).Day(); closed != days {
		return out, httpx.Conflict("days_open", fmt.Sprintf("analytics has closed %d of the %d days of the month", closed, days))
	}
	projects, ids, err := a.earners(ctx, tx, period, next)
	if err != nil {
		return out, err
	}
	if len(ids) == 0 {
		return out, httpx.Conflict("no_views", "nothing was viewed in this month")
	}
	bps, err := rateFor(ctx, tx, period)
	if err != nil {
		return out, err
	}
	users, platform := allocate(net, bps, projects)
	for _, id := range slices.Collect(maps.Keys(users)) {
		gone, err := event.Erased(ctx, tx, uuid.MustParse(id))
		if err != nil {
			return out, err
		}
		if gone {
			platform += users[id]
			delete(users, id)
		}
	}

	var n int
	if err := tx.QueryRow(ctx, "SELECT count(*) FROM settlements WHERE period = $1", period).Scan(&n); err != nil {
		return out, err
	}
	id := uuid.Must(uuid.NewV7())
	if _, err := tx.Exec(ctx, "INSERT INTO ledger_transactions (id, idempotency_key, kind) VALUES ($1, $2, 'ad_revenue')",
		id, fmt.Sprintf("settle:%s:%d", period.Format("2006-01"), n)); err != nil {
		return out, err
	}
	accounts, amounts := []string{adAccount, platformAccount}, []int64{-net, platform}
	var paid []string
	for _, user := range slices.Sorted(maps.Keys(users)) {
		if users[user] != 0 {
			accounts, amounts = append(accounts, "user:"+user), append(amounts, users[user])
			paid = append(paid, user)
		}
	}
	if _, err := tx.Exec(ctx, `INSERT INTO ledger_entries (id, transaction_id, account, amount_micros)
		SELECT uuidv7(), $1, a, m FROM unnest($2::text[], $3::bigint[]) AS u(a, m) WHERE m <> 0`, id, accounts, amounts); err != nil {
		return out, err
	}
	rows, _ := tx.Query(ctx, `INSERT INTO settlements (period, net_micros, creator_bps, transaction_id) VALUES ($1, $2, $3, $4)
		RETURNING `+settlementColumns, period, net, bps, id)
	if out, err = pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[settlement]); err != nil {
		return out, err
	}
	for chunk := range slices.Chunk(paid, usersPerNews) {
		if _, err := event.Enqueue(ctx, tx, periodSettled, map[string]any{"period": out.Period, "user_ids": chunk}); err != nil {
			return out, err
		}
	}
	return out, nil
}

// earners are the projects viewed in [from, to) with who shares in each, in a
// fixed order.
func (a *api) earners(ctx context.Context, tx pgx.Tx, from, to time.Time) (projects []projectShares, ids []string, err error) {
	rows, _ := tx.Query(ctx, `SELECT project_id::text, sum(views)::bigint FROM project_views WHERE day >= $1 AND day < $2
		GROUP BY project_id ORDER BY project_id`, from, to)
	var id string
	var views int64
	if _, err := pgx.ForEachRow(rows, []any{&id, &views}, func() error {
		ids, projects = append(ids, id), append(projects, projectShares{views: views})
		return nil
	}); err != nil {
		return nil, nil, err
	}
	at := make(map[string]int, len(ids))
	for i, id := range ids {
		at[id] = i
	}
	// Shares as they are now; catalog keeps no history of them.
	for chunk := range slices.Chunk(ids, 1000) {
		rctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		res, err := a.catalog.ListShares(rctx, &catalogv1.ListSharesRequest{ProjectIds: chunk})
		cancel()
		if err != nil {
			return nil, nil, fmt.Errorf("shares: %w", err)
		}
		for _, p := range res.Projects {
			i, ok := at[p.ProjectId]
			if !ok {
				continue
			}
			total := int64(0)
			for _, s := range p.Shares {
				if _, err := uuid.Parse(s.UserId); err != nil || s.ShareBps < 0 {
					return nil, nil, fmt.Errorf("shares of %s: bad member", p.ProjectId)
				}
				total += int64(s.ShareBps)
				projects[i].members = append(projects[i].members, member{s.UserId, int64(s.ShareBps)})
			}
			if total > whole {
				return nil, nil, fmt.Errorf("shares of %s add up to %d", p.ProjectId, total)
			}
		}
	}
	return projects, ids, nil
}

// reverse books the opposite of a settlement. The entries stay as they were.
func (a *api) reverse(w http.ResponseWriter, r *http.Request) error {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		return httpx.ErrNotFound
	}
	ctx := r.Context()
	status := http.StatusCreated
	var reversal uuid.UUID
	err = pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		var kind string
		if err := tx.QueryRow(ctx, "SELECT kind FROM ledger_transactions WHERE id = $1", id).Scan(&kind); isNoRows(err) {
			return httpx.ErrNotFound
		} else if err != nil {
			return err
		}
		if kind != "ad_revenue" {
			return httpx.Conflict("not_reversible", "only a settlement can be reversed")
		}
		var period time.Time
		if err := tx.QueryRow(ctx, "SELECT period FROM settlements WHERE transaction_id = $1", id).Scan(&period); err != nil {
			return err
		}
		if err := lockPeriod(ctx, tx, period); err != nil {
			return err
		}
		var done *uuid.UUID
		if err := tx.QueryRow(ctx, "SELECT reversal_id FROM settlements WHERE transaction_id = $1", id).Scan(&done); err != nil {
			return err
		}
		if done != nil {
			status, reversal = http.StatusOK, *done
			return nil
		}
		reversal = uuid.Must(uuid.NewV7())
		for _, q := range []string{
			"INSERT INTO ledger_transactions (id, idempotency_key, kind) VALUES ($2, 'reversal:' || $1::text, 'reversal')",
			`INSERT INTO ledger_entries (id, transaction_id, account, currency, amount_micros)
				SELECT uuidv7(), $2, account, currency, -amount_micros FROM ledger_entries WHERE transaction_id = $1`,
			"UPDATE settlements SET reversal_id = $2 WHERE transaction_id = $1",
		} {
			if _, err := tx.Exec(ctx, q, id, reversal); err != nil {
				return err
			}
		}
		return audit(ctx, tx, caller(r), "reverse", id)
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, status, map[string]any{"transaction_id": reversal})
	return nil
}
