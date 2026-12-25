package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/UnknowUser0/modkitsu/platform/event"
	"github.com/UnknowUser0/modkitsu/platform/httpx"
)

const (
	pingCreated = "ping.ping.created.v1"
	maxLength   = 200 // characters, for both the message and the idempotency key
)

type ping struct {
	ID          uuid.UUID  `json:"id"`
	Message     string     `json:"message"`
	CreatedAt   time.Time  `json:"created_at"`
	ProcessedAt *time.Time `json:"processed_at"`
}

type createdData struct {
	PingID uuid.UUID `json:"ping_id"`
}

var errConflict = errors.New("idempotency key reused with a different request")

const columns = "id, message, created_at, processed_at"

func routes(mux *http.ServeMux, pool *pgxpool.Pool) {
	mux.HandleFunc("POST /v1/pings", func(w http.ResponseWriter, r *http.Request) {
		in, ok := httpx.DecodeJSON[struct {
			Message string `json:"message"`
		}](w, r)
		if !ok {
			return
		}
		if in.Message == "" || utf8.RuneCountInString(in.Message) > maxLength || strings.ContainsRune(in.Message, 0) {
			httpx.WriteProblem(w, http.StatusUnprocessableEntity, "invalid_message",
				"message must be 1 to 200 characters without NUL")
			return
		}
		key := r.Header.Get("Idempotency-Key")
		if !utf8.ValidString(key) || utf8.RuneCountInString(key) > maxLength {
			httpx.WriteProblem(w, http.StatusUnprocessableEntity, "invalid_idempotency_key",
				"Idempotency-Key must be at most 200 characters of UTF-8")
			return
		}
		p, created, err := create(r.Context(), pool, key, in.Message)
		switch {
		case errors.Is(err, errConflict):
			httpx.WriteProblem(w, http.StatusConflict, "idempotency_conflict", err.Error())
		case err != nil:
			internalError(w, r, err)
		case created:
			httpx.WriteJSON(w, http.StatusCreated, p)
		default:
			httpx.WriteJSON(w, http.StatusOK, p)
		}
	})

	mux.HandleFunc("GET /v1/pings/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, err := uuid.Parse(r.PathValue("id"))
		if err != nil {
			notFound(w)
			return
		}
		rows, _ := pool.Query(r.Context(), "SELECT "+columns+" FROM pings WHERE id = $1", id)
		p, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[ping])
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			notFound(w)
		case err != nil:
			internalError(w, r, err)
		default:
			httpx.WriteJSON(w, http.StatusOK, p)
		}
	})
}

// create stores a ping and its event in one transaction. For a key that was
// already used it returns the stored ping, or errConflict if message differs.
func create(ctx context.Context, pool *pgxpool.Pool, key, message string) (p ping, created bool, err error) {
	id, err := uuid.NewV7()
	if err != nil {
		return p, false, fmt.Errorf("new ping id: %w", err)
	}
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		// A concurrent insert of the same key blocks here until the other commits.
		rows, _ := tx.Query(ctx, `INSERT INTO pings (id, message, idempotency_key)
			VALUES ($1, $2, NULLIF($3, '')) ON CONFLICT (idempotency_key) DO NOTHING
			RETURNING `+columns, id, message, key)
		p, err = pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[ping])
		if errors.Is(err, pgx.ErrNoRows) {
			rows, _ = tx.Query(ctx, "SELECT "+columns+" FROM pings WHERE idempotency_key = $1", key)
			if p, err = pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[ping]); err != nil {
				return fmt.Errorf("read existing ping: %w", err)
			}
			if p.Message != message {
				return errConflict
			}
			return nil
		}
		if err != nil {
			return fmt.Errorf("insert ping: %w", err)
		}
		created = true
		_, err = event.Enqueue(ctx, tx, pingCreated, createdData{p.ID})
		return err
	})
	return p, created, err
}

// markProcessed is the consumer of pingCreated.
func markProcessed(ctx context.Context, tx pgx.Tx, e event.Envelope) error {
	var d createdData
	if err := json.Unmarshal(e.Data, &d); err != nil {
		return fmt.Errorf("decode %s: %w", e.Type, err)
	}
	if _, err := tx.Exec(ctx, "UPDATE pings SET processed_at = now() WHERE id = $1", d.PingID); err != nil {
		return fmt.Errorf("mark processed: %w", err)
	}
	return nil
}

func notFound(w http.ResponseWriter) {
	httpx.WriteProblem(w, http.StatusNotFound, "not_found", "no such ping")
}

// internalError logs the cause and keeps it out of the response.
func internalError(w http.ResponseWriter, r *http.Request, err error) {
	slog.ErrorContext(r.Context(), "request failed", "error", err)
	httpx.WriteProblem(w, http.StatusInternalServerError, "internal_error", "something went wrong")
}
