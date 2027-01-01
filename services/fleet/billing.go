package main

// Plans that people pay for themselves. There is no automatic charge: an invoice is
// made, its owner pays it at PayPal, and that extends the plan. What PayPal's own API
// says about an order is all that counts; a browser or a webhook only says when to look.

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"path"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/UnknowUser0/modkitsu/platform/event"
	"github.com/UnknowUser0/modkitsu/platform/httpx"
)

const (
	noticeAhead = 7 * 24 * time.Hour // an invoice comes this long before the period ends
	grace       = 3 * 24 * time.Hour // a renewed plan goes on this long after it
	buyWithin   = 3 * 24 * time.Hour // a first invoice that nobody pays is dropped
)

type invoice struct {
	ID           uuid.UUID  `json:"id"`
	PlanID       uuid.UUID  `json:"plan_id"`
	Plan         string     `json:"plan"`
	Cents        int        `json:"cents"`
	PeriodMonths int        `json:"period_months"`
	Status       string     `json:"status"`
	DueAt        time.Time  `json:"due_at"`
	CreatedAt    time.Time  `json:"created_at"`
	PaidAt       *time.Time `json:"paid_at"`
}

const invoiceColumns = "i.id, i.plan_id, p.name, i.cents, i.period_months, i.status, i.due_at, i.created_at, i.paid_at"

var (
	errNoPayments = &httpx.Error{Status: http.StatusServiceUnavailable, Code: "payments_off", Detail: "paying is not set up here yet"}
	errPayPal     = &httpx.Error{Status: http.StatusBadGateway, Code: "paypal_unavailable", Detail: "PayPal did not answer; nothing was paid, so try again soon"}
)

func (a *api) offeredPlans(w http.ResponseWriter, r *http.Request) error {
	if err := a.open(r); err != nil {
		return err
	}
	rows, _ := a.pool.Query(r.Context(), "SELECT "+planColumns+" FROM plans p WHERE p.is_default OR p.active AND p.price_cents > 0 ORDER BY p.is_default DESC, p.price_cents, p.id LIMIT 50")
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[plan])
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "next_cursor": nil})
	return nil
}

func (a *api) myInvoices(w http.ResponseWriter, r *http.Request) error {
	if err := a.open(r); err != nil {
		return err
	}
	return adminList(a, "SELECT "+invoiceColumns+` FROM invoices i JOIN plans p ON p.id = i.plan_id
		WHERE i.id < $1 AND i.user_id = $3 AND i.status <> 'void' ORDER BY i.id DESC LIMIT $2`,
		func(i invoice) uuid.UUID { return i.ID }, caller(r).UserID)(w, r)
}

// forYear is the plan as it is sold by the year.
func (p plan) forYear() plan {
	p.PriceCents, p.SaleCents, p.PeriodMonths = p.YearPriceCents, p.SaleYearCents, 12
	return p
}

// makeInvoice replaces the open invoice of user, if any.
func makeInvoice(ctx context.Context, tx pgx.Tx, user uuid.UUID, p plan, due time.Time) (id uuid.UUID, err error) {
	if id, err = uuid.NewV7(); err != nil {
		return id, err
	}
	if _, err := tx.Exec(ctx, "UPDATE invoices SET status = 'void' WHERE user_id = $1 AND status = 'open'", user); err != nil {
		return id, err
	}
	_, err = tx.Exec(ctx, "INSERT INTO invoices (id, user_id, plan_id, cents, period_months, due_at) VALUES ($1, $2, $3, $4, $5, $6)",
		id, user, p.ID, p.SaleCents, p.PeriodMonths, due)
	return id, err
}

// subscribe makes the invoice of a plan. The plan begins when it is paid.
func (a *api) subscribe(w http.ResponseWriter, r *http.Request) error {
	if err := a.open(r); err != nil {
		return err
	}
	in, ok := httpx.DecodeJSON[struct {
		PlanID uuid.UUID `json:"plan_id"`
		Yearly bool      `json:"yearly"`
	}](w, r)
	if !ok {
		return nil
	}
	if a.paypal == nil {
		return errNoPayments
	}
	ctx, me := r.Context(), caller(r).UserID
	var out invoice
	err := pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		if err := lockOwner(ctx, tx, me); err != nil {
			return err
		}
		rows, _ := tx.Query(ctx, "SELECT "+planColumns+" FROM plans p WHERE p.id = $1 AND p.active AND p.price_cents > 0", in.PlanID)
		p, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[plan])
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.Invalid("invalid_plan", "no such plan to buy")
		}
		if err != nil {
			return err
		}
		if in.Yearly {
			if p.YearPriceCents == 0 {
				return httpx.Invalid("invalid_period", "this plan is not sold by the year")
			}
			p = p.forYear()
		}
		var forever, same bool
		var ends time.Time
		err = tx.QueryRow(ctx, "SELECT expires_at IS NULL, plan_id = $2, coalesce(expires_at, now()) FROM user_plans WHERE user_id = $1", me, p.ID).Scan(&forever, &same, &ends)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if forever {
			return httpx.Conflict("plan_without_end", "the plan you have never ends, so there is nothing to pay")
		}
		due := time.Now().Add(buyWithin)
		if same && ends.After(due) {
			due = ends
		}
		id, err := makeInvoice(ctx, tx, me, p, due)
		if err != nil {
			return err
		}
		rows, _ = tx.Query(ctx, "SELECT "+invoiceColumns+" FROM invoices i JOIN plans p ON p.id = i.plan_id WHERE i.id = $1", id)
		if out, err = pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[invoice]); err != nil {
			return err
		}
		return audit(ctx, tx, me, "plan.order", id, map[string]any{"plan_id": p.ID, "cents": p.SaleCents})
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, out)
	return nil
}

// unsubscribe stops the invoices. What is paid for stays until its end.
func (a *api) unsubscribe(w http.ResponseWriter, r *http.Request) error {
	if err := a.open(r); err != nil {
		return err
	}
	ctx, me := r.Context(), caller(r).UserID
	err := pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		if err := lockOwner(ctx, tx, me); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "UPDATE user_plans SET renews = false WHERE user_id = $1", me); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "UPDATE invoices SET status = 'void' WHERE user_id = $1 AND status = 'open'", me); err != nil {
			return err
		}
		return audit(ctx, tx, me, "plan.cancel", uuid.Nil, nil)
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// myInvoice reads an invoice of the path, if it is the caller's.
func (a *api) myInvoice(r *http.Request) (i invoice, order string, err error) {
	if err := a.open(r); err != nil {
		return i, "", err
	}
	if a.paypal == nil {
		return i, "", errNoPayments
	}
	id, err := pathID(r)
	if err != nil {
		return i, "", err
	}
	err = a.pool.QueryRow(r.Context(), "SELECT "+invoiceColumns+", coalesce(i.order_id, '') FROM invoices i JOIN plans p ON p.id = i.plan_id WHERE i.id = $1 AND i.user_id = $2",
		id, caller(r).UserID).Scan(&i.ID, &i.PlanID, &i.Plan, &i.Cents, &i.PeriodMonths, &i.Status, &i.DueAt, &i.CreatedAt, &i.PaidAt, &order)
	if errors.Is(err, pgx.ErrNoRows) {
		return i, "", httpx.ErrNotFound
	}
	return i, order, err
}

func (a *api) payInvoice(w http.ResponseWriter, r *http.Request) error {
	i, _, err := a.myInvoice(r)
	if err != nil {
		return err
	}
	if i.Status != "open" {
		return httpx.Conflict("not_open", "this invoice is not open any more")
	}
	ctx := r.Context()
	order, approve, err := a.paypal.order(ctx, i.ID, i.Cents, "ModKitsu, plan "+i.Plan, a.publicURL+"/settings/plan")
	if err != nil {
		slog.ErrorContext(ctx, "PayPal order", "invoice", i.ID, "error", err)
		return errPayPal
	}
	if _, err := a.pool.Exec(ctx, "UPDATE invoices SET order_id = $2 WHERE id = $1", i.ID, order); err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"url": approve})
	return nil
}

// confirmInvoice is asked for by someone who comes back from PayPal.
func (a *api) confirmInvoice(w http.ResponseWriter, r *http.Request) error {
	i, order, err := a.myInvoice(r)
	if err != nil {
		return err
	}
	if i.Status == "open" && order != "" {
		if err := a.collect(r.Context(), order); err != nil {
			slog.ErrorContext(r.Context(), "PayPal capture", "invoice", i.ID, "error", err)
			return errPayPal
		}
	}
	if i, _, err = a.myInvoice(r); err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, i)
	return nil
}

// collect looks at an order at PayPal, takes the money if its owner agreed, and
// settles the invoice once the money is there. Doing it again changes nothing.
func (a *api) collect(ctx context.Context, order string) error {
	o, err := a.paypal.read(ctx, order)
	if err != nil {
		return err
	}
	id := o.invoice()
	if o.Status == "APPROVED" {
		var open bool
		err := a.pool.QueryRow(ctx, "SELECT status = 'open' FROM invoices WHERE id = $1", id).Scan(&open)
		if errors.Is(err, pgx.ErrNoRows) || err == nil && !open {
			return nil // paid already, or replaced: this money is not taken
		}
		if err != nil {
			return err
		}
		if o, err = a.paypal.collect(ctx, order); err != nil {
			return err
		}
	}
	c, ok := o.capture()
	if !ok || c.Status != "COMPLETED" {
		return nil // not yet; the webhook says when
	}
	return a.settle(ctx, id, order, c)
}

var errWrongAmount = errors.New("the payment is not what the invoice says")

// settle writes down that an invoice was paid and gives what was bought.
func (a *api) settle(ctx context.Context, id uuid.UUID, order string, c paypalCapture) error {
	return pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		var user *uuid.UUID
		if err := tx.QueryRow(ctx, "SELECT user_id FROM invoices WHERE id = $1", id).Scan(&user); err != nil {
			return err
		}
		if user != nil {
			if err := lockOwner(ctx, tx, *user); err != nil {
				return err
			}
		}
		var plan uuid.UUID
		var cents, months int
		var status string
		if err := tx.QueryRow(ctx, "SELECT plan_id, cents, period_months, status FROM invoices WHERE id = $1 FOR UPDATE", id).Scan(&plan, &cents, &months, &status); err != nil {
			return err
		}
		if status == "paid" || status == "refunded" {
			return nil
		}
		if c.Amount != dollars(cents) {
			return errWrongAmount
		}
		if _, err := tx.Exec(ctx, "UPDATE invoices SET status = 'paid', paid_at = now(), order_id = $2, capture_id = $3 WHERE id = $1", id, order, c.ID); err != nil {
			return err
		}
		payment, err := uuid.NewV7()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "INSERT INTO plan_payments (id, user_id, plan_id, cents, invoice_id) VALUES ($1, $2, $3, $4, $5)", payment, user, plan, cents, id); err != nil {
			return err
		}
		if user != nil {
			if _, err := tx.Exec(ctx, `UPDATE invoices SET adds = coalesce((
					SELECT u.expires_at + make_interval(months => $4) - u.expires_at FROM user_plans u
					WHERE u.user_id = $2 AND u.plan_id = $3 AND u.expires_at + $5::interval > now()
				), now() + make_interval(months => $4) - now()) WHERE id = $1`, id, *user, plan, months, grace); err != nil {
				return err
			}
			// The same plan goes on from where it ends. Of another one, the days that were
			// paid for and not used are turned into days of the new plan, by their price.
			if _, err := tx.Exec(ctx, `INSERT INTO user_plans (user_id, plan_id, expires_at, renews)
				VALUES ($1, $2, now() + make_interval(months => $3), true)
				ON CONFLICT (user_id) DO UPDATE SET plan_id = excluded.plan_id, renews = true, told = 0, given_by = NULL, given_at = now(),
					expires_at = CASE WHEN user_plans.plan_id = excluded.plan_id AND user_plans.expires_at + $5::interval > now()
						THEN user_plans.expires_at + make_interval(months => $3)
						ELSE excluded.expires_at + greatest(user_plans.expires_at - now(), interval '0') * coalesce((
							SELECT (i.cents::float8 / i.period_months) / ($4::float8 / $3) FROM invoices i
							WHERE i.user_id = $1 AND i.plan_id = user_plans.plan_id AND i.status = 'paid' AND i.id <> $6
							ORDER BY i.paid_at DESC LIMIT 1), 0) END`,
				*user, plan, months, cents, grace, id); err != nil {
				return err
			}
		}
		return audit(ctx, tx, uuid.Nil, "plan.paid", id, map[string]any{"plan_id": plan, "cents": cents, "capture": c.ID})
	})
}

// giveBack ends what an invoice bought once all of its money went back.
func (a *api) giveBack(ctx context.Context, capture string) error {
	all, err := a.paypal.refunded(ctx, capture)
	if err != nil || !all {
		return err // of a part, an administrator decides
	}
	return pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		var id, plan uuid.UUID
		var user *uuid.UUID
		err := tx.QueryRow(ctx, "UPDATE invoices SET status = 'refunded' WHERE capture_id = $1 AND status = 'paid' RETURNING id, plan_id, user_id",
			capture).Scan(&id, &plan, &user)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "UPDATE plan_payments SET refunded_at = now() WHERE invoice_id = $1", id); err != nil {
			return err
		}
		if user != nil {
			if _, err := tx.Exec(ctx, `UPDATE user_plans SET renews = false,
					expires_at = expires_at - (SELECT adds FROM invoices WHERE id = $3)
				WHERE user_id = $1 AND plan_id = $2 AND expires_at IS NOT NULL`, *user, plan, id); err != nil {
				return err
			}
		}
		return audit(ctx, tx, uuid.Nil, "plan.refunded", id, map[string]any{"capture": capture})
	})
}

func (a *api) paypalWebhook(w http.ResponseWriter, r *http.Request) error {
	if a.paypal == nil {
		return httpx.ErrNotFound
	}
	ctx := r.Context()
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 256<<10))
	if err != nil {
		return httpx.Invalid("invalid_event", "too large")
	}
	var e struct {
		Type     string `json:"event_type"`
		Resource struct {
			ID            string `json:"id"`
			Supplementary struct {
				Related struct {
					OrderID string `json:"order_id"`
				} `json:"related_ids"`
			} `json:"supplementary_data"`
			Links []struct {
				Href string `json:"href"`
				Rel  string `json:"rel"`
			} `json:"links"`
		} `json:"resource"`
	}
	if json.Unmarshal(body, &e) != nil {
		return httpx.Invalid("invalid_event", "not an event of PayPal")
	}
	// An error makes PayPal send it again later.
	genuine, err := a.paypal.genuine(ctx, r.Header, body)
	if err != nil {
		slog.ErrorContext(ctx, "PayPal webhook", "error", err)
		return errPayPal
	}
	if !genuine {
		return &httpx.Error{Status: http.StatusForbidden, Code: "forbidden", Detail: "this was not signed by PayPal"}
	}
	switch e.Type {
	case "CHECKOUT.ORDER.APPROVED":
		err = a.collect(ctx, e.Resource.ID)
	case "PAYMENT.CAPTURE.COMPLETED":
		err = a.collect(ctx, e.Resource.Supplementary.Related.OrderID)
	case "PAYMENT.CAPTURE.REFUNDED", "PAYMENT.CAPTURE.REVERSED":
		for _, l := range e.Resource.Links {
			if l.Rel == "up" { // from the refund to what was captured
				err = a.giveBack(ctx, path.Base(l.Href))
			}
		}
	}
	if err != nil {
		slog.ErrorContext(ctx, "PayPal webhook", "type", e.Type, "error", err)
		return errPayPal
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// bill makes the invoices that are due and tells people about the end of their plan.
func (a *api) bill(ctx context.Context) error {
	if _, err := a.pool.Exec(ctx, "UPDATE invoices SET status = 'void' WHERE status = 'open' AND due_at < now() - $1::interval", grace); err != nil {
		return err
	}
	type due struct {
		User   uuid.UUID
		Ends   time.Time
		Renews bool
		plan
	}
	for _, step := range []struct {
		told  int
		alert string
		when  string // of expires_at
	}{
		{1, alertPlanDue, "u.expires_at < now() + $1::interval AND u.expires_at > now()"},
		{2, alertPlanOverdue, "u.renews AND u.expires_at < now() AND u.expires_at + $2::interval > now()"},
		{3, alertPlanEnded, "u.expires_at + CASE WHEN u.renews THEN $2::interval ELSE interval '0' END < now()"},
	} {
		// $1 and $2 are both named in each, so that they always have a type.
		rows, _ := a.pool.Query(ctx, `SELECT u.user_id, u.expires_at, u.renews, `+planColumns+` FROM user_plans u JOIN plans p ON p.id = u.plan_id
			WHERE u.told < $3 AND `+step.when+` AND $1::interval IS NOT NULL AND $2::interval IS NOT NULL ORDER BY u.expires_at LIMIT 500`, noticeAhead, grace, step.told)
		found, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (d due, err error) {
			return d, row.Scan(&d.User, &d.Ends, &d.Renews, &d.ID, &d.Name, &d.Description, &d.Limits, &d.Default, &d.Active, &d.PriceCents, &d.PeriodMonths,
				&d.YearPriceCents, &d.DiscountPercent, &d.DiscountUntil, &d.SaleCents, &d.SaleYearCents)
		})
		if err != nil {
			return err
		}
		for _, d := range found {
			err := pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
				if err := lockOwner(ctx, tx, d.User); err != nil {
					return err
				}
				// Not if it was paid, or changed, since it was read.
				tag, err := tx.Exec(ctx, "UPDATE user_plans SET told = $2 WHERE user_id = $1 AND told < $2 AND expires_at = $3", d.User, step.told, d.Ends)
				if err != nil || tag.RowsAffected() == 0 {
					return err
				}
				if step.told == 1 && d.Renews {
					if a.paypal != nil && d.Active && d.PriceCents > 0 {
						next := d.plan
						// Whoever paid a year goes on by the year, while the plan is sold so.
						var year bool
						if err := tx.QueryRow(ctx, `SELECT coalesce((SELECT period_months = 12 FROM invoices
							WHERE user_id = $1 AND plan_id = $2 AND status = 'paid' ORDER BY paid_at DESC LIMIT 1), false)`, d.User, d.ID).Scan(&year); err != nil {
							return err
						}
						if year && d.YearPriceCents > 0 {
							next = d.forYear()
						}
						_, err = makeInvoice(ctx, tx, d.User, next, d.Ends)
					} else {
						_, err = tx.Exec(ctx, "UPDATE user_plans SET renews = false WHERE user_id = $1", d.User)
					}
					if err != nil {
						return err
					}
				}
				_, err = event.Enqueue(ctx, tx, alertRaised, alert{Alert: step.alert, UserIDs: []uuid.UUID{d.User}})
				return err
			})
			if err != nil {
				return err
			}
		}
	}
	return nil
}
