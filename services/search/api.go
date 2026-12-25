package main

import (
	"cmp"
	"context"
	"log/slog"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/UnknowUser0/modkitsu/platform/auth"
	"github.com/UnknowUser0/modkitsu/platform/httpx"
)

const (
	// Qdrant and the embedder get this long, then keyword results go out alone.
	semanticBudget = 150 * time.Millisecond
	similarBudget  = time.Second
	// ponytail: ranked search fuses the best of each engine, so it ends after at
	// most twice this many results; fetch deeper if people page that far.
	window    = 100
	rrfK      = 60
	maxOffset = 1000 // Meilisearch's maxTotalHits
	maxQuery  = 200  // characters

	keywordCursor = "k" // starts the cursor of pages ranked by keyword only
)

// The patterns catalog accepts for versions, which also keep filter values inert.
var (
	gamePattern   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,31}$`)
	loaderPattern = regexp.MustCompile(`^[a-z0-9-]{1,32}$`)
	types         = []string{"mod", "plugin", "modpack", "resourcepack", "datapack"}
	sides         = []string{"client", "server", "both"}
	sorts         = map[string][]string{"downloads": {"downloads:desc", "updated_at:desc"}, "updated": {"updated_at:desc", "downloads:desc"}}
)

type api struct{ ix *indexer }

type item struct {
	ID           string    `json:"id"`
	Slug         string    `json:"slug"`
	Type         string    `json:"type"`
	Title        string    `json:"title"`
	Summary      string    `json:"summary"`
	Icon         string    `json:"icon"`
	Downloads    int64     `json:"downloads"`
	UpdatedAt    time.Time `json:"updated_at"`
	GameVersions []string  `json:"game_versions"`
	Loaders      []string  `json:"loaders"`
	Sides        []string  `json:"sides"`
}

func (a *api) register(mux *http.ServeMux, m *auth.Middleware) {
	mux.Handle("GET /v1/search", m.Public(0, httpx.Handle(a.search)))
	mux.Handle("GET /v1/projects/{id}/similar", m.Public(0, httpx.Handle(a.similar)))
}

func write(w http.ResponseWriter, documents []document, next string) {
	items := make([]item, len(documents))
	// The API promises lists, but a public project whose versions were all
	// rejected later is indexed without any, which would come out as null.
	list := func(values []string) []string { return append([]string{}, values...) }
	for i, d := range documents {
		items[i] = item{d.ID, d.Slug, d.Type, d.Title, d.Summary, d.Icon, d.Downloads, time.Unix(d.UpdatedAt, 0).UTC(),
			list(d.GameVersions), list(d.Loaders), list(d.Sides)}
	}
	var cursor *string
	if next != "" {
		cursor = &next
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "next_cursor": cursor})
}

func unavailable(r *http.Request, code string, err error) error {
	slog.ErrorContext(r.Context(), code, "error", err)
	return &httpx.Error{Status: http.StatusServiceUnavailable, Code: code, Detail: "search is unavailable right now"}
}

func number(value string, def, least, most int) (int, bool) {
	if value == "" {
		return def, true
	}
	n, err := strconv.Atoi(value)
	return n, err == nil && n >= least && n <= most
}

func filters(get func(string) string) ([]condition, error) {
	kind, game, loader, side := get("type"), get("game_version"), get("loader"), get("side")
	switch {
	case kind != "" && !slices.Contains(types, kind):
		return nil, httpx.Invalid("invalid_type", "type must be mod, plugin, modpack, resourcepack or datapack")
	case game != "" && !gamePattern.MatchString(game):
		return nil, httpx.Invalid("invalid_game_version", "not a game version")
	case loader != "" && !loaderPattern.MatchString(loader):
		return nil, httpx.Invalid("invalid_loader", "not a loader")
	case side != "" && !slices.Contains(sides, side):
		return nil, httpx.Invalid("invalid_side", "side must be client, server or both")
	}
	var out []condition
	add := func(field, value string) {
		if value != "" {
			out = append(out, condition{field, value})
		}
	}
	add("type", kind)
	add("sides", side)
	// Together they must hold for one version.
	if game != "" && loader != "" {
		add("compat", game+"|"+loader)
	} else {
		add("game_versions", game)
		add("loaders", loader)
	}
	return out, nil
}

func (a *api) search(w http.ResponseWriter, r *http.Request) error {
	params := r.URL.Query()
	q, order := params.Get("q"), cmp.Or(params.Get("sort"), "relevance")
	conditions, err := filters(params.Get)
	if err != nil {
		return err
	}
	limit, limitOK := number(params.Get("limit"), 20, 1, 100)
	// Once a page came without meaning, the following ones must too: the fused
	// and the keyword ranking differ, so mixing them repeats and skips results.
	cursor, keywordOnly := strings.CutPrefix(params.Get("cursor"), keywordCursor)
	offset, offsetOK := number(cursor, 0, 0, maxOffset)
	switch {
	case !utf8.ValidString(q) || utf8.RuneCountInString(q) > maxQuery:
		return httpx.Invalid("invalid_query", "q must be at most 200 characters")
	case order != "relevance" && sorts[order] == nil:
		return httpx.Invalid("invalid_sort", "sort must be relevance, downloads or updated")
	case !limitOK:
		return httpx.Invalid("invalid_limit", "limit must be 1 to 100")
	case !offsetOK:
		return httpx.Invalid("invalid_cursor", "cursor is not one this list returned")
	}

	var found []document
	if order == "relevance" && q != "" {
		if found, keywordOnly, err = a.hybrid(r.Context(), q, conditions, keywordOnly); err == nil {
			found = found[min(offset, len(found)):]
		}
	} else {
		// An asked for order, and browsing, rank keyword matches only: the nearest
		// vectors are not all matches, and sorting would lift the least related.
		if order == "relevance" {
			order = "downloads"
		}
		found, err = a.ix.meili.search(r.Context(), q, meiliFilter(conditions), sorts[order], offset, limit+1)
	}
	if err != nil {
		return unavailable(r, "search_unavailable", err)
	}
	next := ""
	if len(found) > limit {
		found = found[:limit]
		if offset+limit <= maxOffset {
			next = strconv.Itoa(offset + limit)
			if keywordOnly {
				next = keywordCursor + next
			}
		}
	}
	write(w, found, next)
	return nil
}

// hybrid asks both engines at once and fuses their rankings (Reciprocal Rank
// Fusion). Only Meilisearch decides what exists: an id that only Qdrant returned
// counts if Meilisearch has it under the same filters. It also reports whether
// the ranking is by keyword only: asked for, or because meaning was unavailable.
// ponytail: if meaning fails after a fused page, the next page can repeat or skip
// results once; keep the fused ids of a search in Redis if that matters.
func (a *api) hybrid(ctx context.Context, q string, conditions []condition, keywordOnly bool) ([]document, bool, error) {
	type answer struct {
		ids    []string
		failed bool
	}
	semantic := make(chan answer, 1)
	go func() {
		if keywordOnly {
			semantic <- answer{failed: true}
			return
		}
		ctx, cancel := context.WithTimeout(ctx, semanticBudget)
		defer cancel()
		ids, err := a.nearText(ctx, q, conditions)
		// 404: nothing has been indexed yet.
		if err != nil && !hasStatus(err, http.StatusNotFound) {
			slog.WarnContext(ctx, "semantic search skipped", "error", err)
		}
		semantic <- answer{ids, err != nil}
	}()
	keyword, err := a.ix.meili.search(ctx, q, meiliFilter(conditions), nil, 0, window)
	near := <-semantic
	if err != nil {
		return nil, false, err
	}
	byID := map[string]document{}
	score := map[string]float64{}
	for rank, d := range keyword {
		byID[d.ID] = d
		score[d.ID] += 1 / float64(rrfK+rank+1)
	}
	var missing []string
	for rank, id := range near.ids {
		score[id] += 1 / float64(rrfK+rank+1)
		if _, ok := byID[id]; !ok {
			missing = append(missing, id)
		}
	}
	more, err := a.ix.meili.byID(ctx, missing, conditions)
	if err != nil {
		return nil, false, err
	}
	for _, d := range more {
		byID[d.ID] = d
	}
	ids := slices.SortedFunc(maps.Keys(byID), func(x, y string) int {
		return cmp.Or(cmp.Compare(score[y], score[x]), cmp.Compare(x, y))
	})
	out := make([]document, len(ids))
	for i, id := range ids {
		out[i] = byID[id]
	}
	return out, near.failed, nil
}

func (a *api) nearText(ctx context.Context, q string, conditions []condition) ([]string, error) {
	vector, err := a.ix.embedder.embed(ctx, "query: "+q)
	if err != nil {
		return nil, err
	}
	return a.ix.qdrant.nearest(ctx, vector, conditions, window)
}

func (a *api) similar(w http.ResponseWriter, r *http.Request) error {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		return httpx.ErrNotFound
	}
	limit, ok := number(r.URL.Query().Get("limit"), 10, 1, 20)
	if !ok {
		return httpx.Invalid("invalid_limit", "limit must be 1 to 20")
	}
	exists, err := a.ix.meili.exists(r.Context(), id.String())
	if err != nil {
		return unavailable(r, "search_unavailable", err)
	}
	if !exists {
		return httpx.ErrNotFound
	}
	ctx, cancel := context.WithTimeout(r.Context(), similarBudget)
	defer cancel()
	near, err := a.ix.qdrant.nearest(ctx, id.String(), nil, limit)
	// 404: the project has no vector yet.
	if err != nil && !hasStatus(err, http.StatusNotFound) {
		return unavailable(r, "similar_unavailable", err)
	}
	found, err := a.ix.meili.byID(r.Context(), near, nil)
	if err != nil {
		return unavailable(r, "search_unavailable", err)
	}
	write(w, found, "")
	return nil
}
