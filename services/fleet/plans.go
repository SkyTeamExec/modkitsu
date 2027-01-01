package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	identityv1 "github.com/UnknowUser0/modkitsu/api/proto/identity/v1"
	"github.com/UnknowUser0/modkitsu/platform/auth"
	"github.com/UnknowUser0/modkitsu/platform/event"
	"github.com/UnknowUser0/modkitsu/platform/httpx"
)

// limits is what a plan allows. A missing number is unlimited. Every number an
// admin can set is named here, so that a typing mistake is refused.
type limits struct {
	Nodes        *int `json:"nodes,omitempty"`
	Servers      *int `json:"servers,omitempty"`
	RelayPlayers *int `json:"relay_players,omitempty"`
}

func (l limits) valid() bool {
	for _, n := range []*int{l.Nodes, l.Servers, l.RelayPlayers} {
		if n != nil && (*n < 0 || *n > 1_000_000_000) {
			return false
		}
	}
	return true
}

// Nobody needs this many by hand, on any plan; it only holds back a script.
const (
	mostListings = 100
	mostMembers  = 200
)

func atMost(most, have int, what string) error {
	if have >= most {
		return httpx.Conflict("too_many", "there can be no more "+what)
	}
	return nil
}

type plan struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Limits      limits    `json:"limits"`
	Default     bool      `json:"is_default"`
	Active      bool      `json:"active"`
	// PriceCents is in US dollars, for PeriodMonths.
	PriceCents   int `json:"price_cents"`
	PeriodMonths int `json:"period_months"`
	// YearPriceCents is for twelve months; 0: not sold by the year.
	YearPriceCents  int        `json:"year_price_cents"`
	DiscountPercent int        `json:"discount_percent"`
	DiscountUntil   *time.Time `json:"discount_until"`
	// What is paid today: the prices with the discount that holds.
	SaleCents     int `json:"sale_cents"`
	SaleYearCents int `json:"sale_year_cents"`
}

// kept is what of a price is left today; as bigint, because a hundred times a price does not fit an int.
const kept = "(100 - CASE WHEN p.discount_until IS NULL OR p.discount_until > now() THEN p.discount_percent ELSE 0 END)::bigint"

const planColumns = "p.id, p.name, p.description, p.limits, p.is_default, p.active, p.price_cents, p.period_months, " +
	"p.year_price_cents, p.discount_percent, p.discount_until, " +
	"((p.price_cents * " + kept + " + 50) / 100)::int, ((p.year_price_cents * " + kept + " + 50) / 100)::int"

type queryer interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// planOf is the plan in force for user: the one given or paid, else the default. One
// that renews goes on for a few days while its invoice is open.
func planOf(ctx context.Context, q queryer, user uuid.UUID) (plan, error) {
	rows, _ := q.Query(ctx, `SELECT `+planColumns+` FROM plans p
		LEFT JOIN user_plans u ON u.plan_id = p.id AND u.user_id = $1 AND (u.expires_at IS NULL OR u.expires_at + CASE WHEN u.renews THEN $2::interval ELSE interval '0' END > now())
		WHERE u.user_id IS NOT NULL OR p.is_default
		ORDER BY u.user_id NULLS LAST LIMIT 1`, user, grace)
	return pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[plan])
}

// planFor is planOf as it is enforced: an administrator's plan has no limits. If
// identity does not answer, the limits of the plan hold.
func (a *api) planFor(ctx context.Context, q queryer, user uuid.UUID) (plan, error) {
	p, err := planOf(ctx, q, user)
	if err != nil {
		return p, err
	}
	ask, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	who, err := a.identity.GetRole(ask, &identityv1.GetRoleRequest{UserId: user.String()})
	if err != nil {
		slog.WarnContext(ctx, "role of an owner", "error", err)
	} else if auth.Role(who.Role).AtLeast(auth.RoleAdmin) {
		p.Limits = limits{}
	}
	return p, nil
}

// lockOwner makes the limit checks of one owner take turns until tx ends, so two
// requests at once cannot both take the last place. It also refuses the deleted.
func lockOwner(ctx context.Context, tx pgx.Tx, owner uuid.UUID) error {
	gone, err := event.Erased(ctx, tx, owner)
	if err != nil {
		return err
	}
	if gone {
		return &httpx.Error{Status: http.StatusUnauthorized, Code: "unauthenticated", Detail: "this account is deleted"}
	}
	_, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1, 0))", "owner:"+owner.String())
	return err
}

// within refuses one more of something when owner already holds the limit.
func within(limit *int, have int, what string) error {
	if limit != nil && have >= *limit {
		return httpx.Conflict("plan_limit", "your plan does not allow more "+what)
	}
	return nil
}

func (a *api) myPlan(w http.ResponseWriter, r *http.Request) error {
	if err := a.open(r); err != nil {
		return err
	}
	ctx, user := r.Context(), caller(r).UserID
	p, err := a.planFor(ctx, a.pool, user)
	if err != nil {
		return err
	}
	var listings, nodes, servers int
	if err := a.pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM listings WHERE owner_id = $1),
		(SELECT count(*) FROM nodes WHERE owner_id = $1 AND revoked_at IS NULL),
		(SELECT count(*) FROM servers WHERE owner_id = $1)`, user).Scan(&listings, &nodes, &servers); err != nil {
		return err
	}
	out := struct {
		plan
		Usage     map[string]int `json:"usage"`
		ExpiresAt *time.Time     `json:"expires_at"`
		Renews    bool           `json:"renews"`
		Payments  bool           `json:"payments"` // whether plans can be paid for here
	}{plan: p, Usage: map[string]int{"listings": listings, "nodes": nodes, "servers": servers}, Payments: a.paypal != nil}
	err = a.pool.QueryRow(ctx, "SELECT expires_at, renews FROM user_plans WHERE user_id = $1 AND plan_id = $2", user, p.ID).Scan(&out.ExpiresAt, &out.Renews)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, out)
	return nil
}

func (a *api) listPlans(w http.ResponseWriter, r *http.Request) error {
	// Admins make plans by hand: a page of them is all there will be.
	rows, _ := a.pool.Query(r.Context(), "SELECT "+planColumns+" FROM plans p ORDER BY p.is_default DESC, p.created_at LIMIT 200")
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[plan])
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "next_cursor": nil})
	return nil
}

type planInput struct {
	Name        *string `json:"name"`
	Description *string `json:"description"`
	Limits      *limits `json:"limits"`
	Active      *bool   `json:"active"`

	PriceCents     *int `json:"price_cents"`
	PeriodMonths   *int `json:"period_months"`
	YearPriceCents *int `json:"year_price_cents"`
	// DiscountUntil counts only along with DiscountPercent; without it the discount has no end.
	DiscountPercent *int       `json:"discount_percent"`
	DiscountUntil   *time.Time `json:"discount_until"`
}

func (in *planInput) check() error {
	if in.Name != nil {
		*in.Name = strings.TrimSpace(*in.Name)
		if !text(*in.Name, 1, 40) {
			return httpx.Invalid("invalid_name", "name must be 1 to 40 characters")
		}
	}
	if in.Description != nil && !text(*in.Description, 0, 500) {
		return httpx.Invalid("invalid_description", "description must be at most 500 characters")
	}
	if in.Limits != nil && !in.Limits.valid() {
		return httpx.Invalid("invalid_limits", "a limit must be from 0 to 1000000000")
	}
	if in.PriceCents != nil && (*in.PriceCents < 0 || *in.PriceCents > maxCents) {
		return httpx.Invalid("invalid_price", "price_cents must be from 0 to 100000000")
	}
	if in.PeriodMonths != nil && (*in.PeriodMonths < 1 || *in.PeriodMonths > 120) {
		return httpx.Invalid("invalid_period", "period_months must be from 1 to 120")
	}
	if in.YearPriceCents != nil && (*in.YearPriceCents < 0 || *in.YearPriceCents > maxCents) {
		return httpx.Invalid("invalid_price", "year_price_cents must be from 0 to 100000000")
	}
	if in.DiscountPercent != nil && (*in.DiscountPercent < 0 || *in.DiscountPercent > 90) {
		return httpx.Invalid("invalid_discount", "discount_percent must be from 0 to 90")
	}
	return nil
}

const maxCents = 100_000_000

func text(s string, lowest, highest int) bool {
	n := utf8.RuneCountInString(s)
	return utf8.ValidString(s) && !strings.ContainsRune(s, 0) && n >= lowest && n <= highest
}

func nameTaken(err error) error {
	if e, ok := errors.AsType[*pgconn.PgError](err); ok && e.Code == "23505" {
		return httpx.Conflict("name_taken", "a plan with this name exists")
	}
	return err
}

func (a *api) createPlan(w http.ResponseWriter, r *http.Request) error {
	in, ok := httpx.DecodeJSON[planInput](w, r)
	if !ok {
		return nil
	}
	if in.Name == nil {
		return httpx.Invalid("invalid_name", "name must be 1 to 40 characters")
	}
	if err := in.check(); err != nil {
		return err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	p := plan{ID: id, Name: *in.Name, Active: in.Active == nil || *in.Active, PeriodMonths: 1}
	if in.PriceCents != nil {
		p.PriceCents = *in.PriceCents
	}
	if in.PeriodMonths != nil {
		p.PeriodMonths = *in.PeriodMonths
	}
	if in.Description != nil {
		p.Description = *in.Description
	}
	if in.Limits != nil {
		p.Limits = *in.Limits
	}
	if in.YearPriceCents != nil {
		p.YearPriceCents = *in.YearPriceCents
	}
	if in.DiscountPercent != nil {
		p.DiscountPercent, p.DiscountUntil = *in.DiscountPercent, in.DiscountUntil
	}
	ctx := r.Context()
	err = pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		rows, _ := tx.Query(ctx, `INSERT INTO plans AS p (id, name, description, limits, active, price_cents, period_months, year_price_cents, discount_percent, discount_until)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10) RETURNING `+planColumns,
			p.ID, p.Name, p.Description, p.Limits, p.Active, p.PriceCents, p.PeriodMonths, p.YearPriceCents, p.DiscountPercent, p.DiscountUntil)
		if p, err = pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[plan]); err != nil {
			return nameTaken(err)
		}
		return audit(ctx, tx, caller(r).UserID, "plan.create", p.ID, p)
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, p)
	return nil
}

func (a *api) patchPlan(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	in, ok := httpx.DecodeJSON[planInput](w, r)
	if !ok {
		return nil
	}
	if err := in.check(); err != nil {
		return err
	}
	ctx := r.Context()
	var p plan
	err = pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		// limits replaces the whole set; the default plan cannot be switched off.
		rows, _ := tx.Query(ctx, `UPDATE plans p SET name = coalesce($2, name), description = coalesce($3, description),
			limits = coalesce($4, limits), active = coalesce($5, active) OR is_default,
			price_cents = coalesce($6, price_cents), period_months = coalesce($7, period_months), year_price_cents = coalesce($8, year_price_cents),
			discount_percent = coalesce($9::int, discount_percent), discount_until = CASE WHEN $9::int IS NULL THEN discount_until ELSE $10 END WHERE id = $1 RETURNING `+planColumns,
			id, in.Name, in.Description, in.Limits, in.Active, in.PriceCents, in.PeriodMonths, in.YearPriceCents, in.DiscountPercent, in.DiscountUntil)
		if p, err = pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[plan]); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return httpx.ErrNotFound
			}
			return nameTaken(err)
		}
		return audit(ctx, tx, caller(r).UserID, "plan.update", id, p)
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, p)
	return nil
}

func (a *api) givePlan(w http.ResponseWriter, r *http.Request) error {
	user, err := pathID(r)
	if err != nil {
		return err
	}
	in, ok := httpx.DecodeJSON[struct {
		PlanID    uuid.UUID  `json:"plan_id"`
		ExpiresAt *time.Time `json:"expires_at"`
		// PaidCents is what was received for it, if anything.
		PaidCents int `json:"paid_cents"`
	}](w, r)
	if !ok {
		return nil
	}
	if in.PaidCents < 0 || in.PaidCents > maxCents {
		return httpx.Invalid("invalid_payment", "paid_cents must be from 0 to 100000000")
	}
	ctx := r.Context()
	err = pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		if err := lockOwner(ctx, tx, user); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `INSERT INTO user_plans (user_id, plan_id, expires_at, given_by)
			SELECT $1, id, $3, $4 FROM plans WHERE id = $2 AND active
			ON CONFLICT (user_id) DO UPDATE SET plan_id = excluded.plan_id, expires_at = excluded.expires_at,
				given_by = excluded.given_by, given_at = now(), told = 0, renews = user_plans.renews AND excluded.expires_at IS NOT NULL
					AND user_plans.plan_id = excluded.plan_id`, user, in.PlanID, in.ExpiresAt, caller(r).UserID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return httpx.Invalid("invalid_plan", "no such active plan")
		}
		// An invoice made before this is about something else now.
		if _, err := tx.Exec(ctx, "UPDATE invoices SET status = 'void' WHERE user_id = $1 AND status = 'open'", user); err != nil {
			return err
		}
		if in.PaidCents > 0 {
			id, err := uuid.NewV7()
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, "INSERT INTO plan_payments (id, user_id, plan_id, cents) VALUES ($1, $2, $3, $4)", id, user, in.PlanID, in.PaidCents); err != nil {
				return err
			}
		}
		// The account is not named: the log outlives it.
		return audit(ctx, tx, caller(r).UserID, "plan.give", in.PlanID, map[string]any{"expires_at": in.ExpiresAt, "paid_cents": in.PaidCents})
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
