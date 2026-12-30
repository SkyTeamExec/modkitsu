package main

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"net/url"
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
	maxChosen = 100  // values of one filter; far more than there are to choose from
	maxLists  = 10   // of categories, one for each heading they stand under

	keywordCursor = "k" // starts the cursor of pages ranked by keyword only
	sortedCursor  = "s" // starts the cursor of a list in a chosen order
)

// The patterns catalog accepts for versions, which also keep filter values inert.
var (
	gamePattern   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,31}$`)
	loaderPattern = regexp.MustCompile(`^[a-z0-9-]{1,32}$`)
	types         = []string{"mod", "plugin", "modpack", "resourcepack", "datapack", "shader"}
	sides         = []string{"client", "server", "both"}
	sorts         = map[string][]string{"downloads": {"downloads:desc", "updated_at:desc"}, "updated": {"updated_at:desc", "downloads:desc"}}
)

type api struct {
	ix       *indexer
	modrinth modrinth
	sites    map[string]site // outside of ModKitsu, by source
	gallery  *gallery        // public skins
}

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
	Categories   []string  `json:"categories"`
}

func (a *api) register(mux *http.ServeMux, m *auth.Middleware) {
	mux.Handle("GET /v1/search", m.Public(0, httpx.Handle(a.search)))
	mux.Handle("GET /v1/projects/{id}/similar", m.Public(0, httpx.Handle(a.similar)))
	a.registerContent(mux, m)
}

func write(w http.ResponseWriter, documents []document, next string, total int, counts *facets) {
	items := make([]item, len(documents))
	// The API promises lists, but a public project whose versions were all
	// rejected later is indexed without any, which would come out as null.
	list := func(values []string) []string { return append([]string{}, values...) }
	for i, d := range documents {
		items[i] = item{d.ID, d.Slug, d.Type, d.Title, d.Summary, d.Icon, d.Downloads, time.Unix(d.UpdatedAt, 0).UTC(),
			list(d.GameVersions), list(d.Loaders), list(d.Sides), list(d.Categories)}
	}
	var cursor *string
	if next != "" {
		cursor = &next
	}
	out := map[string]any{"items": items, "next_cursor": cursor}
	if total >= 0 {
		out["total"] = total
	}
	if counts != nil {
		out["facets"] = counts
	}
	httpx.WriteJSON(w, http.StatusOK, out)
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

// chosen is what a search is narrowed to. A project fits with any value of one
// list, and must fit all of the lists.
type chosen struct {
	types, games, loaders, sides, dependsOn []string
	categories                              [][]string
	notLoaders, notCategories               []string
}

// choose reads the filters. A parameter given more than once asks for any of its
// values, except categories: each of those is a list by itself.
func choose(params url.Values) (c chosen, err error) {
	oneOf := func(allowed []string) func(string) bool {
		return func(v string) bool { return slices.Contains(allowed, v) }
	}
	isID := func(v string) bool { return uuid.Validate(v) == nil && len(v) == 36 }
	read := func(name string, given []string, valid func(string) bool, detail string) []string {
		values := slices.DeleteFunc(slices.Clone(given), func(v string) bool { return v == "" })
		slices.Sort(values)
		values = slices.Compact(values)
		if len(values) > maxChosen || slices.ContainsFunc(values, func(v string) bool { return !valid(v) }) {
			if err == nil {
				err = httpx.Invalid("invalid_"+name, detail)
			}
		}
		return values
	}
	c.types = read("type", params["type"], oneOf(types), "type must be mod, plugin, modpack, resourcepack, datapack or shader")
	c.games = read("game_version", params["game_version"], gamePattern.MatchString, "not a game version, or more than 100")
	c.loaders = read("loader", params["loader"], loaderPattern.MatchString, "not a loader, or more than 100")
	c.sides = read("side", params["side"], oneOf(sides), "side must be client, server or both")
	c.dependsOn = read("depends_on", params["depends_on"], isID, "depends_on must be the id of a project")
	c.notLoaders = read("not_loader", params["not_loader"], loaderPattern.MatchString, "not a loader, or more than 100")
	c.notCategories = read("not_category", params["not_category"], loaderPattern.MatchString, "not a category, or more than 100")
	const detail = "not a category, more than 100, or more than 10 lists"
	lists := [][]string{params["category"]}
	for _, list := range params["categories"] {
		lists = append(lists, strings.Split(list, ","))
	}
	if len(lists) > maxLists+1 {
		return c, httpx.Invalid("invalid_categories", detail)
	}
	for i, list := range lists {
		list = read([]string{"category", "categories"}[min(i, 1)], list, loaderPattern.MatchString, detail)
		if i == 0 || len(list) > 0 {
			c.categories = append(c.categories, list)
		}
	}
	return c, err
}

// conditions are what both engines filter by.
func (c chosen) conditions() []condition {
	var out []condition
	add := func(not bool, field string, values ...string) {
		if len(values) > 0 {
			out = append(out, condition{field, values, not})
		}
	}
	add(false, "type", c.types...)
	for _, list := range c.categories {
		add(false, "categories", list...)
	}
	add(false, "sides", c.sides...)
	add(false, "depends_on", c.dependsOn...)
	add(true, "loaders", c.notLoaders...)
	add(true, "categories", c.notCategories...)
	if len(c.games) == 0 || len(c.loaders) == 0 {
		add(false, "game_versions", c.games...)
		add(false, "loaders", c.loaders...)
		return out
	}
	// Together they must hold for one version.
	var pairs []string
	for _, game := range c.games {
		for _, loader := range c.loaders {
			pairs = append(pairs, game+"|"+loader)
		}
	}
	add(false, "compat", pairs...)
	return out
}

// facets says how many results each value of a filter would leave. For that a
// list ignores itself: with Fabric chosen, Forge still says what it would add.
type facets struct {
	Loader      map[string]int `json:"loader"`
	GameVersion map[string]int `json:"game_version"`
	Side        map[string]int `json:"side"`
	// First for categories outside of the asked lists, then for each "categories" list.
	Category []map[string]int `json:"category"`
}

// shortcut: with a game version and a loader chosen, these count projects that have both but maybe
// not in one version; count the pairs in "compat" if that misleads people.
func (a *api) facets(ctx context.Context, q string, c chosen) (*facets, error) {
	noLoaders, noGames, noSides := c, c, c
	noLoaders.loaders, noGames.games, noSides.sides = nil, nil, nil
	asked := []count{{noLoaders.conditions(), "loaders"}, {noGames.conditions(), "game_versions"},
		{noSides.conditions(), "sides"}, {c.conditions(), "categories"}}
	for i := range c.categories[1:] {
		without := c
		without.categories = slices.Delete(slices.Clone(c.categories), i+1, i+2)
		asked = append(asked, count{without.conditions(), "categories"})
	}
	counts, err := a.ix.meili.count(ctx, q, asked)
	if err != nil {
		return nil, err
	}
	return &facets{counts[0], counts[1], counts[2], counts[3:]}, nil
}

func (a *api) search(w http.ResponseWriter, r *http.Request) error {
	params := r.URL.Query()
	q, order := params.Get("q"), cmp.Or(params.Get("sort"), "relevance")
	wish, err := choose(params)
	if err != nil {
		return err
	}
	conditions := wish.conditions()
	limit, limitOK := number(params.Get("limit"), 20, 1, 100)
	// Once a page came without meaning, the following ones must too: the fused
	// and the keyword ranking differ, so mixing them repeats and skips results.
	cursor, keywordOnly := strings.CutPrefix(params.Get("cursor"), keywordCursor)
	var after position
	var offset int
	var offsetOK bool
	if rest, ok := strings.CutPrefix(cursor, sortedCursor); ok {
		after, offset, offsetOK = parsePosition(rest)
	} else {
		offset, offsetOK = number(cursor, 0, 0, maxOffset)
	}
	pageNumber, pageOK := number(params.Get("page"), 0, 1, maxOffset)
	if pageNumber > 0 && limitOK {
		offset = (pageNumber - 1) * limit
		pageOK = pageOK && params.Get("cursor") == "" && offset <= maxOffset
	}
	switch {
	case !utf8.ValidString(q) || utf8.RuneCountInString(q) > maxQuery:
		return httpx.Invalid("invalid_query", "q must be at most 200 characters")
	case order != "relevance" && sorts[order] == nil:
		return httpx.Invalid("invalid_sort", "sort must be relevance, downloads or updated")
	case !limitOK:
		return httpx.Invalid("invalid_limit", "limit must be 1 to 100")
	case !pageOK:
		return httpx.Invalid("invalid_page", "page must be a number from 1, within the first 1000 results and without cursor")
	case !offsetOK:
		return httpx.Invalid("invalid_cursor", "cursor is not one this list returned")
	}

	var found []document
	var total int
	ranked := order == "relevance" && q != ""
	if ranked {
		if found, keywordOnly, err = a.hybrid(r.Context(), q, conditions, keywordOnly); err == nil {
			total = len(found)
			found = found[min(offset, len(found)):]
		}
	} else {
		// An asked for order, and browsing, rank keyword matches only: the nearest
		// vectors are not all matches, and sorting would lift the least related.
		if order == "relevance" {
			order = "downloads"
		}
		filter := meiliFilter(conditions)
		if after.set {
			filter = after.filter(order, filter)
		}
		found, total, err = a.ix.meili.search(r.Context(), q, filter, sorts[order], offset, limit+1)
	}
	if err != nil {
		return unavailable(r, "search_unavailable", err)
	}
	next := ""
	if len(found) > limit {
		found = found[:limit]
		if !ranked {
			if next = after.next(order, offset, found); next != "" {
				next = sortedCursor + next
			}
		} else if offset+limit <= maxOffset {
			next = strconv.Itoa(offset + limit)
			if keywordOnly {
				next = keywordCursor + next
			}
		}
	}
	if after.set {
		total = -1 // what was counted are the results from there on
	}
	var counts *facets
	// A ranking also has results that no filter counts, so numbers would contradict it.
	if params.Get("facets") == "true" && !ranked {
		if counts, err = a.facets(r.Context(), q, wish); err != nil {
			slog.WarnContext(r.Context(), "facets left out", "error", err)
		}
	}
	write(w, found, next, total, counts)
	return nil
}

// position is where a page of a sorted list ended: the sort values of its last
// result. The next page starts there and skips the results with those values
// that were already given, so what is published meanwhile, which sorts before,
// repeats nothing. It also keeps deep pages as cheap as the first.
type position struct {
	first, second int64
	set           bool
}

func keys(order string, d document) position {
	if order == "updated" {
		return position{d.UpdatedAt, d.Downloads, true}
	}
	return position{d.Downloads, d.UpdatedAt, true}
}

// filter narrows a Meilisearch filter to what sorts at or after p.
func (p position) filter(order, filter string) string {
	fields := sorts[order]
	first, _, _ := strings.Cut(fields[0], ":")
	second, _, _ := strings.Cut(fields[1], ":")
	from := fmt.Sprintf("(%[1]s < %[3]d OR (%[1]s = %[3]d AND %[2]s <= %[4]d))", first, second, p.first, p.second)
	if filter == "" {
		return from
	}
	return filter + " AND " + from
}

// next is the cursor after page, which was asked for at p skipping skip results.
// It is empty when more results share their sort values than one search can skip.
func (p position) next(order string, skip int, page []document) string {
	last := keys(order, page[len(page)-1])
	same := 0
	for i := len(page) - 1; i >= 0 && keys(order, page[i]) == last; i-- {
		same++
	}
	if last == p {
		same += skip
	}
	if same > maxOffset {
		return ""
	}
	return fmt.Sprintf("%d.%d.%d", last.first, last.second, same)
}

func parsePosition(cursor string) (p position, skip int, ok bool) {
	parts := strings.Split(cursor, ".")
	if len(parts) != 3 {
		return p, 0, false
	}
	first, err1 := strconv.ParseInt(parts[0], 10, 64)
	second, err2 := strconv.ParseInt(parts[1], 10, 64)
	skip, ok = number(parts[2], -1, 0, maxOffset)
	return position{first, second, true}, skip, ok && skip >= 0 && err1 == nil && err2 == nil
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
	keyword, _, err := a.ix.meili.search(ctx, q, meiliFilter(conditions), nil, 0, window)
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
	write(w, found, "", -1, nil)
	return nil
}
