package main

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1" // the HMAC of TOTP (RFC 6238) as authenticator apps implement it
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/UnknowUser0/modkitsu/platform/httpx"
)

const (
	totpPeriod      = 30
	totpDigits      = 6
	maxTOTPAttempts = 10 // per totpWindow
	maxTOTPFailures = 30 // per failureWindow
	totpWindow      = 5 * time.Minute
	failureWindow   = 24 * time.Hour
)

var (
	errBadCode    = errors.New("wrong or already used code")
	errTooMany    = errors.New("too many attempts, try again later")
	errNoSuchMFA  = errors.New("no two-factor enrolment in this state")
	base32Secret  = base32.StdEncoding.WithPadding(base32.NoPadding)
	purposeOfTOTP = func(id uuid.UUID) string { return "totp:" + id.String() }
)

// hotp is RFC 4226; TOTP uses the time step as the counter.
func hotp(secret []byte, counter int64, digits int) string {
	mac := hmac.New(sha1.New, secret)
	_ = binary.Write(mac, binary.BigEndian, counter) // hash writes cannot fail
	sum := mac.Sum(nil)
	n := binary.BigEndian.Uint32(sum[sum[len(sum)-1]&0xf:]) & 0x7fffffff
	mod := uint32(1)
	for range digits {
		mod *= 10
	}
	return fmt.Sprintf("%0*d", digits, n%mod)
}

// matchTOTP allows one step of clock drift either way and returns the step used.
func matchTOTP(secret []byte, code string, now time.Time) (int64, bool) {
	current := now.Unix() / totpPeriod
	for step := current - 1; step <= current+1; step++ {
		if subtle.ConstantTimeCompare([]byte(hotp(secret, step, totpDigits)), []byte(code)) == 1 {
			return step, true
		}
	}
	return 0, false
}

// useCode checks and consumes a code. The guess is counted in the database
// first, so both limits hold under concurrency and without Redis, and nothing is
// verified when they cannot be counted. A correct code takes its guess back.
func (a *api) useCode(ctx context.Context, userID uuid.UUID, code string, confirmed bool) error {
	var attempts, failures int
	var sealed []byte
	// The right-hand sides see the old row. A guess refused by the short window
	// is not verified, so it is not a failure either.
	err := a.pool.QueryRow(ctx, `UPDATE mfa_credentials SET
			attempts = CASE WHEN window_start < now() - $3::interval THEN 1 ELSE attempts + 1 END,
			window_start = CASE WHEN window_start < now() - $3::interval THEN now() ELSE window_start END,
			failures = CASE WHEN failed_since < now() - $4::interval THEN 0 ELSE failures END
				+ CASE WHEN window_start < now() - $3::interval OR attempts < $5 THEN 1 ELSE 0 END,
			failed_since = CASE WHEN failures = 0 OR failed_since < now() - $4::interval THEN now() ELSE failed_since END
		WHERE user_id = $1 AND (confirmed_at IS NOT NULL) = $2 RETURNING attempts, failures, totp_secret`,
		userID, confirmed, totpWindow, failureWindow, maxTOTPAttempts).Scan(&attempts, &failures, &sealed)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return errNoSuchMFA
	case err != nil:
		return fmt.Errorf("count attempt: %w", err)
	case attempts > maxTOTPAttempts || failures > maxTOTPFailures:
		return errTooMany
	}
	secret, err := a.open(sealed, purposeOfTOTP(userID))
	if err != nil {
		return fmt.Errorf("decrypt totp secret: %w", err)
	}
	if step, ok := matchTOTP(secret, code, time.Now()); ok {
		// Atomic, so two requests cannot both spend the same code.
		tag, err := a.pool.Exec(ctx, `UPDATE mfa_credentials
			SET last_used_step = $2, attempts = 0, failures = greatest(failures - 1, 0)
			WHERE user_id = $1 AND (last_used_step IS NULL OR last_used_step < $2)`, userID, step)
		if err != nil {
			return fmt.Errorf("record code: %w", err)
		}
		if tag.RowsAffected() == 1 {
			return nil
		}
	}
	// Each guess got its own number, so the lockout is recorded once.
	if failures == maxTOTPFailures {
		if err := pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
			return audit(ctx, tx, &userID, "mfa.locked", &userID, nil)
		}); err != nil {
			return err
		}
	}
	return errBadCode
}

// readCode decodes the body and spends the code; on failure it has answered.
func (a *api) readCode(w http.ResponseWriter, r *http.Request, confirmed bool, missing string) bool {
	in, ok := httpx.DecodeJSON[struct {
		Code string `json:"code"`
	}](w, r)
	if !ok {
		return false
	}
	switch err := a.useCode(r.Context(), caller(r).UserID, in.Code, confirmed); {
	case errors.Is(err, errNoSuchMFA):
		httpx.WriteProblem(w, http.StatusConflict, missing, err.Error())
	case errors.Is(err, errTooMany):
		httpx.WriteProblem(w, http.StatusTooManyRequests, "too_many_attempts", err.Error())
	case errors.Is(err, errBadCode):
		httpx.WriteProblem(w, http.StatusUnprocessableEntity, "invalid_code", err.Error())
	case err != nil:
		internalError(w, r, err)
	default:
		return true
	}
	return false
}

func (a *api) enrollTOTP(w http.ResponseWriter, r *http.Request) {
	p := caller(r)
	secret := make([]byte, 20)
	_, _ = rand.Read(secret) // documented never to fail
	sealed, err := a.seal(secret, purposeOfTOTP(p.UserID))
	if err != nil {
		internalError(w, r, err)
		return
	}
	tag, err := a.pool.Exec(r.Context(), `INSERT INTO mfa_credentials (user_id, totp_secret) VALUES ($1, $2)
		ON CONFLICT (user_id) DO UPDATE SET totp_secret = excluded.totp_secret, last_used_step = NULL
		WHERE mfa_credentials.confirmed_at IS NULL`, p.UserID, sealed)
	if err != nil {
		internalError(w, r, err)
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.WriteProblem(w, http.StatusConflict, "mfa_already_enabled", "disable two-factor before enrolling again")
		return
	}
	text := base32Secret.EncodeToString(secret)
	uri := url.URL{Scheme: "otpauth", Host: "totp", Path: "/ModKitsu:" + p.Username,
		RawQuery: url.Values{"secret": {text}, "issuer": {"ModKitsu"}}.Encode()}
	httpx.WriteJSON(w, http.StatusCreated, map[string]string{"secret": text, "otpauth_url": uri.String()})
}

// confirmTOTP turns two-factor on and signs every other session out.
func (a *api) confirmTOTP(w http.ResponseWriter, r *http.Request) {
	if !a.readCode(w, r, false, "mfa_not_pending") {
		return
	}
	id := caller(r).UserID
	var csrf string
	err := pgx.BeginFunc(r.Context(), a.pool, func(tx pgx.Tx) (err error) {
		if _, err = tx.Exec(r.Context(), "UPDATE mfa_credentials SET confirmed_at = now() WHERE user_id = $1", id); err != nil {
			return err
		}
		if csrf, err = elevate(r.Context(), tx, w, r); err != nil {
			return err
		}
		// csrf is unique to the session just elevated; drop all others.
		if _, err = tx.Exec(r.Context(), "DELETE FROM sessions WHERE user_id = $1 AND csrf_token <> $2", id, csrf); err != nil {
			return err
		}
		return audit(r.Context(), tx, &id, "mfa.enabled", &id, nil)
	})
	a.elevated(w, r, csrf, err)
}

func (a *api) verifyMFA(w http.ResponseWriter, r *http.Request) {
	if !a.readCode(w, r, true, "mfa_not_enabled") {
		return
	}
	var csrf string
	err := pgx.BeginFunc(r.Context(), a.pool, func(tx pgx.Tx) (err error) {
		csrf, err = elevate(r.Context(), tx, w, r)
		return err
	})
	a.elevated(w, r, csrf, err)
}

func (a *api) elevated(w http.ResponseWriter, r *http.Request, csrf string, err error) {
	if err != nil {
		w.Header().Del("Set-Cookie") // the rotation was rolled back
		internalError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"csrf_token": csrf})
}

// disableTOTP asks for a code so that a stolen session cannot remove the factor.
func (a *api) disableTOTP(w http.ResponseWriter, r *http.Request) {
	if !a.readCode(w, r, true, "mfa_not_enabled") {
		return
	}
	id := caller(r).UserID
	err := pgx.BeginFunc(r.Context(), a.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(r.Context(), "DELETE FROM mfa_credentials WHERE user_id = $1", id)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		if _, err := tx.Exec(r.Context(), "UPDATE sessions SET mfa_passed = false WHERE user_id = $1", id); err != nil {
			return err
		}
		return audit(r.Context(), tx, &id, "mfa.disabled", &id, nil)
	})
	if err != nil {
		internalError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
