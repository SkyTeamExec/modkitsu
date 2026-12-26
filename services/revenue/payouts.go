package main

import (
	"context"
	"net/http"
	"net/mail"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/UnknowUser0/modkitsu/platform/auth"
	"github.com/UnknowUser0/modkitsu/platform/event"
	"github.com/UnknowUser0/modkitsu/platform/httpx"
)

// payoutAccount is what was taken from the creators to be sent to them.
const payoutAccount = "payouts"

// A settled month can be spent 60 days after it ended: until then the ad network may
// still take something back, and the settlement can be reversed.
// It reads the period of the settlement s.
const releaseDate = "(s.period + interval '1 month' + interval '59 days')::date"

type payoutMethod struct {
	ID      string `json:"id"`
	Enabled bool   `json:"enabled"`
	FeeBps  int64  `json:"fee_bps"`
	MinFee  int64  `json:"min_fee_micros"`
	Minimum int64  `json:"minimum_micros"`
}

const methodColumns = "id, enabled, fee_bps, min_fee_micros, minimum_micros"

const cent = 10_000 // micros

// fee is rounded up so that whole cents are left: nobody can send less than one.
func (m payoutMethod) fee(amount int64) int64 {
	fee, rest := mulDiv(amount, m.FeeBps, whole)
	if rest > 0 {
		fee++
	}
	left := amount - max(fee, m.MinFee)
	return amount - left/cent*cent
}

type payout struct {
	ID        uuid.UUID  `json:"id"`
	Method    string     `json:"method"`
	Amount    int64      `json:"amount_micros"`
	Fee       int64      `json:"fee_micros"`
	Hint      string     `json:"destination_hint"`
	Country   string     `json:"country"`
	Status    string     `json:"status"`
	Note      string     `json:"note"`
	CreatedAt time.Time  `json:"created_at"`
	DecidedAt *time.Time `json:"decided_at"`
}

const payoutColumns = "id, method, amount_micros, fee_micros, hint, country, status, note, created_at, decided_at"

func methods(ctx context.Context, q querier, enabledOnly bool) ([]payoutMethod, error) {
	rows, _ := q.Query(ctx, "SELECT "+methodColumns+" FROM payout_methods WHERE enabled OR NOT $1 ORDER BY position", enabledOnly)
	return pgx.CollectRows(rows, pgx.RowToStructByPos[payoutMethod])
}

type due struct {
	Date   string `json:"date"`
	Amount int64  `json:"amount_micros"`
}

// owed divides what the ledger owes an account into what can be spent now and what follows on which day.
func owed(ctx context.Context, q querier, account string) (available int64, later []due, err error) {
	rows, _ := q.Query(ctx, `SELECT coalesce(to_char(d, 'YYYY-MM-DD'), ''), sum(amount_micros)::bigint FROM (
			SELECT CASE WHEN `+releaseDate+` > (now() AT TIME ZONE 'UTC')::date THEN `+releaseDate+` END AS d, e.amount_micros
			FROM ledger_entries e LEFT JOIN settlements s ON e.transaction_id IN (s.transaction_id, s.reversal_id)
			WHERE e.account = $1) x
		GROUP BY d HAVING sum(amount_micros) <> 0 ORDER BY d`, account)
	all, err := pgx.CollectRows(rows, pgx.RowToStructByPos[due])
	later = []due{}
	for _, d := range all {
		if d.Date == "" {
			available = d.Amount
		} else {
			later = append(later, d)
		}
	}
	return available, later, err
}

var (
	wallet  = regexp.MustCompile(`^0x[0-9a-fA-F]{40}$`)
	country = regexp.MustCompile(`^[A-Z]{2}$`)
)

// destination checks where a payout goes, and returns what may be shown of it later.
func destination(method, to, in string) (hint string, err error) {
	bad := func(detail string) (string, error) { return "", httpx.Invalid("invalid_destination", detail) }
	if method == "gift_card" && !country.MatchString(in) {
		return "", httpx.Invalid("invalid_country", "a gift card needs the country it is for")
	}
	switch method {
	case "paypal", "gift_card":
		a, err := mail.ParseAddress(to)
		if err != nil || a.Address != to || len(to) > 254 || !strings.Contains(to[strings.LastIndex(to, "@"):], ".") {
			return bad("this is not an email address")
		}
		first, _ := utf8.DecodeRuneInString(to)
		return string(first) + "…" + to[strings.LastIndex(to, "@"):], nil
	case "usdc":
		// shortcut: the checksum of mixed-case addresses is not checked, add it with golang.org/x/crypto/sha3 if people mistype
		if !wallet.MatchString(to) {
			return bad("this is not a Polygon address: 0x and 40 more characters")
		}
		return to[:6] + "…" + to[len(to)-4:], nil
	default: // charity
		if n := utf8.RuneCountInString(to); n < 3 || n > 200 {
			return bad("name the charity, in 3 to 200 characters")
		}
		return to, nil
	}
}

// post books a ledger transaction.
func post(ctx context.Context, tx pgx.Tx, key, kind string, accounts []string, amounts []int64) (uuid.UUID, error) {
	id := uuid.Must(uuid.NewV7())
	if _, err := tx.Exec(ctx, "INSERT INTO ledger_transactions (id, idempotency_key, kind) VALUES ($1, $2, $3)", id, key, kind); err != nil {
		return id, err
	}
	_, err := tx.Exec(ctx, `INSERT INTO ledger_entries (id, transaction_id, account, amount_micros)
		SELECT uuidv7(), $1, a, m FROM unnest($2::text[], $3::bigint[]) AS u(a, m) WHERE m <> 0`, id, accounts, amounts)
	return id, err
}

// requestPayout takes money out of the caller's balance, to be sent by an administrator.
func (a *api) requestPayout(w http.ResponseWriter, r *http.Request) error {
	if enabled, err := methods(r.Context(), a.pool, true); err != nil {
		return err
	} else if len(enabled) == 0 {
		return httpx.Conflict("payouts_disabled", "payouts are not available")
	}
	in, ok := httpx.DecodeJSON[struct {
		ID          uuid.UUID `json:"id"`
		Method      string    `json:"method"`
		Amount      int64     `json:"amount_micros"`
		Destination string    `json:"destination"`
		Country     string    `json:"country"`
	}](w, r)
	if !ok {
		return nil
	}
	if p, _ := auth.From(r.Context()); !p.MFA {
		return &httpx.Error{Status: http.StatusForbidden, Code: "two_factor_needed", Detail: "turn on two-factor authentication before you withdraw"}
	}
	if in.ID == uuid.Nil {
		return httpx.Invalid("invalid_id", "a withdrawal needs an ID of its own")
	}
	in.Destination = strings.TrimSpace(in.Destination)
	ctx, me := r.Context(), caller(r)
	status := http.StatusCreated
	var out payout
	err := pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		if gone, err := event.Erased(ctx, tx, me); err != nil {
			return err
		} else if gone {
			return httpx.ErrForbidden
		}
		// Two at once would both see the same balance.
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended('payout:' || $1, 0))", me.String()); err != nil {
			return err
		}
		var owner uuid.UUID
		err := tx.QueryRow(ctx, "SELECT user_id FROM payouts WHERE id = $1", in.ID).Scan(&owner)
		if err == nil && owner == me {
			status = http.StatusOK
			rows, _ := tx.Query(ctx, "SELECT "+payoutColumns+" FROM payouts WHERE id = $1", in.ID)
			out, err = pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[payout])
			return err
		} else if err == nil {
			return httpx.Conflict("id_taken", "choose another ID")
		} else if !isNoRows(err) {
			return err
		}
		rows, _ := tx.Query(ctx, "SELECT "+methodColumns+" FROM payout_methods WHERE id = $1 AND enabled FOR SHARE", in.Method)
		method, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[payoutMethod])
		if isNoRows(err) {
			return httpx.Conflict("method_unavailable", "this way to withdraw is not available")
		} else if err != nil {
			return err
		}
		if in.Amount < method.Minimum || in.Amount > maxNet {
			return httpx.Invalid("below_minimum", "the amount is below the minimum of this method")
		}
		hint, err := destination(in.Method, in.Destination, in.Country)
		if err != nil {
			return err
		}
		if in.Method != "gift_card" {
			in.Country = ""
		}
		fee := method.fee(in.Amount)
		if fee >= in.Amount {
			return httpx.Invalid("below_minimum", "nothing would be left after the fee")
		}
		available, _, err := owed(ctx, tx, "user:"+me.String())
		if err != nil {
			return err
		}
		if in.Amount > available {
			return httpx.Conflict("not_enough", "this is more than your available balance")
		}
		booked, err := post(ctx, tx, "payout:"+in.ID.String(), "payout",
			[]string{"user:" + me.String(), payoutAccount, platformAccount}, []int64{-in.Amount, in.Amount - fee, fee})
		if err != nil {
			return err
		}
		rows, _ = tx.Query(ctx, `INSERT INTO payouts (id, user_id, method, amount_micros, fee_micros, destination, hint, country, transaction_id)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9) RETURNING `+payoutColumns,
			in.ID, me, in.Method, in.Amount, fee, in.Destination, hint, in.Country, booked)
		if out, err = pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[payout]); err != nil {
			return err
		}
		return audit(ctx, tx, me, "request_payout", in.ID)
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, status, out)
	return nil
}

// finish ends an open payout. Unless it was paid, the money goes back.
func finish(ctx context.Context, tx pgx.Tx, id uuid.UUID, only *uuid.UUID, status, note string) (user uuid.UUID, amount int64, err error) {
	// Holds off the deletion of the account, which comes here too.
	if _, err := event.Erased(ctx, tx); err != nil {
		return user, 0, err
	}
	var now string
	var booked uuid.UUID
	err = tx.QueryRow(ctx, "SELECT user_id, amount_micros, status, transaction_id FROM payouts WHERE id = $1 AND ($2::uuid IS NULL OR user_id = $2) FOR UPDATE",
		id, only).Scan(&user, &amount, &now, &booked)
	if isNoRows(err) {
		return user, 0, httpx.ErrNotFound
	} else if err != nil {
		return user, 0, err
	}
	if now != "requested" {
		return user, 0, httpx.Conflict("already_decided", "this withdrawal is already "+now)
	}
	var reversal *uuid.UUID
	if status != "paid" {
		back := uuid.Must(uuid.NewV7())
		reversal = &back
		if err := opposite(ctx, tx, booked, back); err != nil {
			return user, 0, err
		}
	}
	_, err = tx.Exec(ctx, "UPDATE payouts SET status = $2, note = $3, reversal_id = $4, destination = NULL, decided_at = now() WHERE id = $1",
		id, status, note, reversal)
	return user, amount, err
}

func (a *api) cancelPayout(w http.ResponseWriter, r *http.Request) error {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		return httpx.ErrNotFound
	}
	me := caller(r)
	err = pgx.BeginFunc(r.Context(), a.pool, func(tx pgx.Tx) error {
		if _, _, err := finish(r.Context(), tx, id, &me, "cancelled", ""); err != nil {
			return err
		}
		return audit(r.Context(), tx, me, "cancel_payout", id)
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (a *api) payouts(w http.ResponseWriter, r *http.Request) error {
	type row struct {
		payout
		UserID      uuid.UUID `json:"user_id"`
		Destination *string   `json:"destination"`
	}
	open := r.URL.Query().Get("status") != "decided"
	// shortcut: the oldest 100 that wait or the latest 100 decided, a cursor when there are more
	order := "created_at, id"
	if !open {
		order = "decided_at DESC, id DESC"
	}
	rows, _ := a.pool.Query(r.Context(), "SELECT "+payoutColumns+", user_id, destination FROM payouts WHERE (status = 'requested') = $1 ORDER BY "+order+" LIMIT 100", open)
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[row])
	if err != nil {
		return err
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "next_cursor": nil})
	return nil
}

// decidePayout records that an administrator has sent the money, or will not.
func (a *api) decidePayout(w http.ResponseWriter, r *http.Request) error {
	in, ok := httpx.DecodeJSON[struct {
		Decision string `json:"decision"`
		Note     string `json:"note"`
	}](w, r)
	if !ok {
		return nil
	}
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		return httpx.ErrNotFound
	}
	if in.Decision != "paid" && in.Decision != "rejected" {
		return httpx.Invalid("invalid_decision", "a withdrawal is paid or rejected")
	}
	in.Note = strings.TrimSpace(in.Note)
	if n := utf8.RuneCountInString(in.Note); n < 1 || n > 500 {
		return httpx.Invalid("invalid_note", "write the reference of the payment, or why it is not sent, in at most 500 characters")
	}
	ctx := r.Context()
	err = pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		user, amount, err := finish(ctx, tx, id, nil, in.Decision, in.Note)
		if err != nil {
			return err
		}
		if _, err := event.Enqueue(ctx, tx, payoutDecided, map[string]any{
			"payout_id": id, "user_id": user, "decision": in.Decision, "amount_micros": amount,
		}); err != nil {
			return err
		}
		return audit(ctx, tx, caller(r), in.Decision+"_payout", id)
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (a *api) payoutMethods(w http.ResponseWriter, r *http.Request) error {
	items, err := methods(r.Context(), a.pool, false)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "next_cursor": nil})
	return nil
}

func (a *api) setPayoutMethod(w http.ResponseWriter, r *http.Request) error {
	in, ok := httpx.DecodeJSON[struct {
		Enabled bool  `json:"enabled"`
		FeeBps  int64 `json:"fee_bps"`
		MinFee  int64 `json:"min_fee_micros"`
		Minimum int64 `json:"minimum_micros"`
	}](w, r)
	if !ok {
		return nil
	}
	if in.FeeBps < 0 || in.FeeBps > whole/2 || in.MinFee < 0 || in.Minimum <= in.MinFee || in.Minimum > maxNet {
		return httpx.Invalid("invalid_method", "the fee is at most 50 percent, and the minimum is above the lowest fee")
	}
	id, ctx := r.PathValue("id"), r.Context()
	err := pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, "UPDATE payout_methods SET enabled = $2, fee_bps = $3, min_fee_micros = $4, minimum_micros = $5 WHERE id = $1",
			id, in.Enabled, in.FeeBps, in.MinFee, in.Minimum)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return httpx.ErrNotFound
		}
		_, err = tx.Exec(ctx, "INSERT INTO audit_log (actor_id, action, target_id, detail) VALUES ($1, 'set_payout_method', $2, $3)",
			caller(r), uuid.Nil, map[string]any{"method": id, "enabled": in.Enabled, "fee_bps": in.FeeBps, "min_fee_micros": in.MinFee, "minimum_micros": in.Minimum})
		return err
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
