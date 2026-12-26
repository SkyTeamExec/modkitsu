// Indexing. Events only mark a project as out of date; one worker then copies
// what catalog says now. So event order never matters, and nothing is lost while
// an engine is down.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	catalogv1 "github.com/UnknowUser0/modkitsu/api/proto/catalog/v1"
	"github.com/UnknowUser0/modkitsu/platform/event"
)

const (
	syncTimeout  = 20 * time.Second
	reindexBatch = 16
	// The model reads 512 tokens; more text than this is cut off anyway.
	maxPassage = 4000
)

type indexer struct {
	catalog  catalogv1.CatalogServiceClient
	meili    meili
	qdrant   qdrant
	embedder embedder
	ready    atomic.Bool // the live indexes were seen to exist
}

func markStale(ctx context.Context, tx pgx.Tx, e event.Envelope) error {
	var d struct {
		ProjectID string `json:"project_id"`
	}
	if err := json.Unmarshal(e.Data, &d); err != nil {
		return fmt.Errorf("decode %s: %w", e.Type, err)
	}
	_, err := tx.Exec(ctx, `INSERT INTO pending (project_id) VALUES ($1) ON CONFLICT (project_id)
		DO UPDATE SET seq = nextval('pending_seq'), attempts = 0, next_attempt_at = now()`, d.ProjectID)
	return err
}

// locked runs fn while nothing else writes to the indexes.
// ponytail: one writer for all projects; lock per project if the backlog grows.
func locked(ctx context.Context, pool *pgxpool.Pool, fn func(tx pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended('search-index', 0))"); err != nil {
			return err
		}
		return fn(tx)
	})
}

// ensure creates the live indexes of a new installation.
func (ix *indexer) ensure(ctx context.Context) error {
	if ix.ready.Load() {
		return nil
	}
	if err := ix.meili.create(ctx, liveIndex); err != nil {
		return err
	}
	// Keyword indexing goes on while Qdrant is down, so it is checked last.
	name, err := ix.qdrant.live(ctx)
	if err != nil {
		return err
	}
	if name == "" {
		if err := ix.qdrant.create(ctx, liveIndex+"_0"); err != nil {
			return err
		}
		if err := ix.qdrant.alias(ctx, liveIndex+"_0", false); err != nil {
			return err
		}
	}
	ix.ready.Store(true)
	return nil
}

// sync copies one project from catalog into each of the named indexes, or
// removes it from them if catalog no longer shows it.
func (ix *indexer) sync(ctx context.Context, id string, indexes []string) error {
	ctx, cancel := context.WithTimeout(ctx, syncTimeout)
	defer cancel()
	s, err := ix.catalog.GetSearchDocument(ctx, &catalogv1.GetSearchDocumentRequest{ProjectId: id})
	if status.Code(err) == codes.NotFound {
		// Meilisearch first: a project it lacks is never returned.
		for _, index := range indexes {
			if err := ix.meili.delete(ctx, index, id); err != nil {
				return err
			}
		}
		for _, index := range indexes {
			if err := ix.qdrant.delete(ctx, index, id); err != nil {
				return err
			}
		}
		return nil
	} else if err != nil {
		return fmt.Errorf("catalog: %w", err)
	}
	d := document{ID: id, Slug: s.Slug, Type: s.Type, Title: s.Title, Summary: s.Summary, Body: s.BodyMd, Icon: s.Icon,
		Downloads: s.Downloads, UpdatedAt: s.UpdatedAtUnix, GameVersions: s.GameVersions, Loaders: s.Loaders, Sides: s.Sides, Categories: s.Categories, Compat: s.Compat, DependsOn: s.DependsOn}
	for _, index := range indexes {
		if err := ix.meili.put(ctx, index, d); err != nil {
			return err
		}
	}
	passage := "passage: " + d.Title + ". " + d.Summary + " " + d.Body
	for len(passage) > maxPassage {
		_, size := utf8.DecodeLastRuneInString(passage)
		passage = passage[:len(passage)-size]
	}
	vector, err := ix.embedder.embed(ctx, passage)
	if err != nil {
		return err
	}
	for _, index := range indexes {
		if err := ix.qdrant.put(ctx, index, d, vector); err != nil {
			return err
		}
	}
	return nil
}

// targets are the live indexes and those a reindex is building.
func targets(ctx context.Context, tx pgx.Tx) ([]string, error) {
	var building *string
	if err := tx.QueryRow(ctx, "SELECT building FROM index_state").Scan(&building); err != nil {
		return nil, err
	}
	if building == nil {
		return []string{liveIndex}, nil
	}
	return []string{liveIndex, *building}, nil
}

// step syncs one pending project. It reports whether there was one that worked.
func (ix *indexer) step(ctx context.Context, pool *pgxpool.Pool) (worked bool, err error) {
	err = locked(ctx, pool, func(tx pgx.Tx) error {
		var id string
		var seq int64
		// New changes first, so that projects that keep failing do not delay them.
		err := tx.QueryRow(ctx, `SELECT project_id, seq FROM pending WHERE next_attempt_at <= now()
			ORDER BY attempts, next_attempt_at LIMIT 1`).Scan(&id, &seq)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		} else if err != nil {
			return err
		}
		indexes, err := targets(ctx, tx)
		if err != nil {
			return err
		}
		if err = ix.ensure(ctx); err == nil {
			err = ix.sync(ctx, id, indexes)
		} else {
			// Without Qdrant there is no alias yet; keyword search must still fill.
			err = errors.Join(err, ix.sync(ctx, id, indexes))
		}
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			slog.WarnContext(ctx, "index project", "project_id", id, "error", err)
			_, err = tx.Exec(ctx, `UPDATE pending SET attempts = attempts + 1,
				next_attempt_at = now() + make_interval(secs => least(attempts + 1, 30)) WHERE project_id = $1 AND seq = $2`, id, seq)
			return err
		}
		worked = true
		// A newer event keeps the row.
		_, err = tx.Exec(ctx, "DELETE FROM pending WHERE project_id = $1 AND seq = $2", id, seq)
		return err
	})
	return worked, err
}

// run works off the pending projects until ctx ends.
func (ix *indexer) run(ctx context.Context, pool *pgxpool.Pool) {
	// Settings that a new release added must reach the live index even if nothing
	// changes: search filters on them.
	var tried time.Time
	configured := false
	for ctx.Err() == nil {
		if !configured && time.Since(tried) > 10*time.Second {
			tried = time.Now()
			err := locked(ctx, pool, func(pgx.Tx) error { return ix.ensure(ctx) })
			if configured = err == nil; !configured && ctx.Err() == nil {
				slog.WarnContext(ctx, "prepare indexes", "error", err)
			}
		}
		worked, err := ix.step(ctx, pool)
		if err != nil && ctx.Err() == nil {
			slog.WarnContext(ctx, "index worker", "error", err)
		}
		if worked {
			continue
		}
		select {
		case <-ctx.Done():
		case <-time.After(200 * time.Millisecond):
		}
	}
}

// reindex builds new indexes from catalog and swaps them in, so search keeps
// answering from the old ones meanwhile. Changes made during the build reach
// both, through the pending queue.
func (ix *indexer) reindex(ctx context.Context, pool *pgxpool.Pool, _ []string) error {
	// A session lock: only one reindex at a time.
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()
	var alone bool
	if err := conn.QueryRow(ctx, "SELECT pg_try_advisory_lock(hashtextextended('search-reindex', 0))").Scan(&alone); err != nil {
		return err
	}
	if !alone {
		return errors.New("a reindex is already running")
	}
	defer func() {
		_, _ = conn.Exec(context.WithoutCancel(ctx), "SELECT pg_advisory_unlock(hashtextextended('search-reindex', 0))")
	}()

	name := liveIndex + "_" + strconv.FormatInt(time.Now().UnixNano(), 10)
	err = locked(ctx, pool, func(tx pgx.Tx) error {
		ix.ready.Store(false) // swapping needs both indexes to exist
		if err := ix.ensure(ctx); err != nil {
			return err
		}
		if err := ix.meili.create(ctx, name); err != nil {
			return err
		}
		if err := ix.qdrant.create(ctx, name); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, "UPDATE index_state SET building = $1", name)
		return err
	})
	if err != nil {
		return err
	}

	var old string
	count := 0
	err = func() error {
		for after := ""; ; {
			res, err := ix.catalog.ListPublicProjects(ctx, &catalogv1.ListPublicProjectsRequest{After: after, Limit: reindexBatch})
			if err != nil {
				return fmt.Errorf("catalog: %w", err)
			}
			ids := res.GetIds()
			if len(ids) == 0 {
				break
			}
			if err := locked(ctx, pool, func(pgx.Tx) error {
				for _, id := range ids {
					if err := ix.sync(ctx, id, []string{name}); err != nil {
						return err
					}
				}
				return nil
			}); err != nil {
				return err
			}
			after, count = ids[len(ids)-1], count+len(ids)
		}
		return locked(ctx, pool, func(tx pgx.Tx) error {
			if old, err = ix.qdrant.live(ctx); err != nil {
				return err
			}
			if err := ix.meili.task(ctx, "POST", "/swap-indexes", []any{map[string]any{"indexes": []string{liveIndex, name}}}); err != nil {
				return err
			}
			if err := ix.qdrant.alias(ctx, name, true); err != nil {
				return err
			}
			_, err := tx.Exec(ctx, "UPDATE index_state SET building = NULL")
			return err
		})
	}()

	cleanup := context.WithoutCancel(ctx)
	if err != nil {
		if _, uerr := pool.Exec(cleanup, "UPDATE index_state SET building = NULL"); uerr != nil {
			return errors.Join(err, uerr) // the worker still writes there: keep it
		}
		// Qdrant may have switched the alias before the call failed, so ask it
		// what is live. Without an answer, leftovers are better than a loss.
		if live, lerr := ix.qdrant.live(cleanup); lerr != nil {
			slog.WarnContext(cleanup, "collections kept: the live one is unknown", "built", name, "error", lerr)
			old = ""
		} else if live != name {
			old = name
		}
	}
	// The Meilisearch index of this name holds what is no longer live.
	if derr := ix.meili.task(cleanup, "DELETE", "/indexes/"+name, nil); derr != nil {
		slog.WarnContext(cleanup, "drop old index", "index", name, "error", derr)
	}
	if old != "" {
		if derr := ix.qdrant.drop(cleanup, old); derr != nil {
			slog.WarnContext(cleanup, "drop old collection", "collection", old, "error", derr)
		}
	}
	if err == nil {
		slog.Info("reindexed", "projects", count)
	}
	return err
}
