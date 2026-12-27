package main

import (
	"context"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	catalogv1 "github.com/UnknowUser0/modkitsu/api/proto/catalog/v1"
	"github.com/UnknowUser0/modkitsu/platform/testkit"
	"github.com/UnknowUser0/modkitsu/platform/testkit/svctest"
)

// fakeCatalog serves the public projects a test puts in it.
type fakeCatalog struct {
	catalogv1.UnimplementedCatalogServiceServer
	mu   sync.Mutex
	docs map[string]*catalogv1.SearchDocument
}

func (f *fakeCatalog) GetSearchDocument(_ context.Context, r *catalogv1.GetSearchDocumentRequest) (*catalogv1.SearchDocument, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if d := f.docs[r.GetProjectId()]; d != nil {
		return d, nil
	}
	return nil, status.Error(codes.NotFound, "no")
}

func (f *fakeCatalog) ListPublicProjects(_ context.Context, r *catalogv1.ListPublicProjectsRequest) (*catalogv1.ListPublicProjectsResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var ids []string
	for id := range f.docs {
		if id > r.GetAfter() {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return &catalogv1.ListPublicProjectsResponse{Ids: ids[:min(len(ids), int(r.GetLimit()))]}, nil
}

// meanings stands in for the model: words of one group point the same way.
var meanings = [][]string{
	{"cave", "caves", "cavern", "underground"},
	{"scary", "scarier", "horror", "darkness", "creepy"},
	{"farm", "crops", "harvest", "food"},
}

func vector(text string) []float32 {
	v := make([]float32, dimensions)
	for _, w := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return r < 'a' || r > 'z' }) {
		if w == "query" || w == "passage" {
			continue
		}
		h := fnv.New32a()
		_, _ = h.Write([]byte(w))
		i, weight := len(meanings)+int(h.Sum32()%(dimensions-uint32(len(meanings)))), float32(0.1)
		for g, words := range meanings {
			if slices.Contains(words, w) {
				i, weight = g, 1
			}
		}
		v[i] += weight
	}
	v[dimensions-1] += 0.01 // never the zero vector
	return v
}

type app struct {
	svctest.Running
	catalog                *fakeCatalog
	commands               func(t *testing.T, name string)
	stopQdrant, stopMeili  func()
	meiliURL, qdrantURL    string
	qdrantSlow, embedCalls *atomic.Int64
	// If set, sees each request to Qdrant and reports whether it answered it.
	qdrantFault *atomic.Pointer[func(w http.ResponseWriter, r *http.Request, next http.Handler) bool]
	reindex     func() error
	prefixes    *sync.Map
	sent        *atomic.Int64 // events published
}

func start(t *testing.T) app {
	t.Helper()
	a := app{catalog: &fakeCatalog{docs: map[string]*catalogv1.SearchDocument{}},
		qdrantSlow: &atomic.Int64{}, embedCalls: &atomic.Int64{}, prefixes: &sync.Map{}, sent: &atomic.Int64{},
		qdrantFault: &atomic.Pointer[func(http.ResponseWriter, *http.Request, http.Handler) bool]{}}
	redisURL, _ := testkit.Redis(t)
	meiliURL, stopMeili := testkit.Meilisearch(t)
	qdrantURL, stopQdrant := testkit.Qdrant(t)
	a.meiliURL, a.qdrantURL, a.stopMeili, a.stopQdrant = meiliURL, qdrantURL, stopMeili, stopQdrant

	embed := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Inputs []string `json:"inputs"`
		}
		if r.Header.Get("Authorization") != "Bearer embed-key" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.URL.Path != "/embed" || json.NewDecoder(r.Body).Decode(&in) != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		a.embedCalls.Add(1)
		out := make([][]float32, len(in.Inputs))
		for i, s := range in.Inputs {
			prefix, _, _ := strings.Cut(s, " ")
			a.prefixes.Store(prefix, true)
			out[i] = vector(s)
		}
		_ = json.NewEncoder(w).Encode(out)
	}))
	t.Cleanup(embed.Close)
	// A proxy in front of Qdrant can make it slow.
	target, err := url.Parse(qdrantURL)
	if err != nil {
		t.Fatal(err)
	}
	proxy := httputil.NewSingleHostReverseProxy(target)
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(time.Duration(a.qdrantSlow.Load())):
		case <-r.Context().Done():
			return
		}
		if f := a.qdrantFault.Load(); f != nil && (*f)(w, r, proxy) {
			return
		}
		proxy.ServeHTTP(w, r)
	}))
	t.Cleanup(slow.Close)

	def, err := newService(settings{
		RedisURL: redisURL, PerIP: 100000,
		CatalogAddr: svctest.GRPC(t, func(g *grpc.Server) { catalogv1.RegisterCatalogServiceServer(g, a.catalog) }),
		MeiliURL:    meiliURL, MeiliKey: testkit.MeilisearchKey, QdrantURL: slow.URL, EmbedURL: embed.URL, EmbedKey: "embed-key",
	})
	if err != nil {
		t.Fatal(err)
	}
	a.Running = svctest.Service(t, def)
	a.commands = func(t *testing.T, name string) {
		t.Helper()
		if err := def.Commands[name](context.Background(), a.App, nil); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	a.reindex = func() error { return def.Commands["reindex"](context.Background(), a.App, nil) }
	return a
}

// put stores a public project in catalog and announces it.
func (a app) put(t *testing.T, d *catalogv1.SearchDocument) string {
	t.Helper()
	if d.Id == "" {
		d.Id = uuid.NewString()
	}
	if d.Type == "" {
		d.Type = "mod"
	}
	if d.Slug == "" {
		d.Slug = "p-" + d.Id
	}
	a.catalog.mu.Lock()
	a.catalog.docs[d.Id] = d
	a.catalog.mu.Unlock()
	a.announce(t, projectChanged, time.Now(), d.Id)
	return d.Id
}

func (a app) announce(t *testing.T, subject string, at time.Time, id string) {
	t.Helper()
	a.sent.Add(1)
	a.PublishAt(t, subject, at, map[string]string{"project_id": id})
}

// remove makes catalog stop showing a project, as hiding or unlisting does.
func (a app) remove(id string) {
	a.catalog.mu.Lock()
	delete(a.catalog.docs, id)
	a.catalog.mu.Unlock()
}

// search returns the titles of a search, which must succeed.
func (a app) search(t *testing.T, query string) []string {
	t.Helper()
	return titles(svctest.Want(t, nil, "GET", a.URL+"/v1/search?"+query, "", 200, ""))
}

func titles(r svctest.Response) []string {
	out := []string{}
	items, _ := r.Body["items"].([]any)
	for _, i := range items {
		out = append(out, i.(map[string]any)["title"].(string))
	}
	return out
}

// consumed waits until every published event was handled.
func (a app) consumed(t *testing.T) {
	t.Helper()
	svctest.Eventually(t, "events", func() bool {
		return a.Str(t, "SELECT count(*)::text FROM processed_events") == fmt.Sprint(a.sent.Load())
	})
}

// settled waits until every announced change is in both indexes.
func (a app) settled(t *testing.T) {
	t.Helper()
	a.consumed(t)
	svctest.Eventually(t, "indexing", func() bool {
		return a.Str(t, "SELECT count(*)::text FROM pending") == "0"
	})
}

func (a app) indexed(t *testing.T, query string, want ...string) {
	t.Helper()
	var got []string
	for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		got = a.search(t, query)
		if slices.Equal(got, want) {
			return
		}
	}
	t.Fatalf("search %q = %v, want %v", query, got, want)
}

// library is a project that another needs.
const library = "0190d3a0-0000-7000-8000-000000000001"

// corpus adds the projects most tests search.
func corpus(t *testing.T, a app) (cave, farm, horror string) {
	t.Helper()
	cave = a.put(t, &catalogv1.SearchDocument{Title: "Cavern Overhaul", Summary: "Bigger underground biomes", Downloads: 10, UpdatedAtUnix: 300,
		GameVersions: []string{"1.20.1", "1.21.4"}, Loaders: []string{"fabric", "forge"}, Sides: []string{"both", "client", "server"},
		Compat: []string{"1.20.1|forge", "1.21.4|fabric"}, Categories: []string{"adventure", "mobs"}, DependsOn: []string{library}})
	farm = a.put(t, &catalogv1.SearchDocument{Title: "Harvest Helper", Summary: "Replant crops", Downloads: 30, UpdatedAtUnix: 100,
		Type: "plugin", GameVersions: []string{"1.21.4"}, Loaders: []string{"paper"}, Sides: []string{"server"}, Compat: []string{"1.21.4|paper"}, Categories: []string{"food"}})
	horror = a.put(t, &catalogv1.SearchDocument{Title: "Darkness Falls", Summary: "Creepy horror ambience", Downloads: 20, UpdatedAtUnix: 200,
		GameVersions: []string{"1.21.4"}, Loaders: []string{"fabric"}, Sides: []string{"client"}, Compat: []string{"1.21.4|fabric"}})
	a.settled(t)
	return cave, farm, horror
}

func TestSearch(t *testing.T) {
	a := start(t)
	if got := a.search(t, "q=anything"); len(got) != 0 { // before anything is indexed
		t.Fatalf("empty index = %v", got)
	}
	cave, farm, horror := corpus(t, a)

	t.Run("typo", func(t *testing.T) {
		if got := a.search(t, "q=Harvset"); len(got) == 0 || got[0] != "Harvest Helper" {
			t.Fatalf("typo = %v", got)
		}
	})
	t.Run("meaning", func(t *testing.T) {
		got := a.search(t, "q="+url.QueryEscape("make caves scarier"))
		if len(got) < 2 || !slices.Contains(got[:2], "Cavern Overhaul") || !slices.Contains(got[:2], "Darkness Falls") {
			t.Fatalf("meaning = %v", got)
		}
		for _, p := range []string{"query:", "passage:"} {
			if _, ok := a.prefixes.Load(p); !ok {
				t.Errorf("nothing was embedded with %q", p)
			}
		}
	})
	t.Run("filters in both engines", func(t *testing.T) {
		for query, want := range map[string][]string{
			"type=plugin":                                {"Harvest Helper"},
			"loader=fabric&sort=downloads":               {"Darkness Falls", "Cavern Overhaul"},
			"game_version=1.20.1":                        {"Cavern Overhaul"},
			"game_version=1.21.4&loader=forge":           {}, // no one version has both
			"side=server&sort=downloads":                 {"Harvest Helper", "Cavern Overhaul"},
			"side=client&loader=paper":                   {},
			"category=mobs":                              {"Cavern Overhaul"},
			"category=mobs&category=food&sort=downloads": {"Harvest Helper", "Cavern Overhaul"},
			"category=food&loader=fabric":                {},
			// Any of the values of one filter, and all of the filters.
			"game_version=1.20.1&game_version=1.21.4&sort=downloads": {"Harvest Helper", "Darkness Falls", "Cavern Overhaul"},
			"loader=paper&loader=forge&sort=downloads":               {"Harvest Helper", "Cavern Overhaul"},
			"game_version=1.20.1&game_version=1.21.4&loader=forge":   {"Cavern Overhaul"},
			"side=client&side=server&loader=paper":                   {"Harvest Helper"},
			"game_version=1.20.1&game_version=&loader=":              {"Cavern Overhaul"},
			// Each "categories" is a list of its own, and a project must fit all of them.
			"categories=mobs,food&sort=downloads":       {"Harvest Helper", "Cavern Overhaul"},
			"categories=mobs,food&categories=adventure": {"Cavern Overhaul"},
			"categories=mobs&categories=food":           {},
			"category=food&categories=mobs":             {},
			"not_loader=paper&sort=downloads":           {"Darkness Falls", "Cavern Overhaul"},
			"not_loader=paper&not_loader=forge":         {"Darkness Falls"},
			"not_category=mobs&sort=downloads":          {"Harvest Helper", "Darkness Falls"},
			"not_category=mobs&loader=fabric":           {"Darkness Falls"},
			"depends_on=" + library:                     {"Cavern Overhaul"},
			"sort=downloads":                            {"Harvest Helper", "Darkness Falls", "Cavern Overhaul"},
			"sort=updated":                              {"Cavern Overhaul", "Darkness Falls", "Harvest Helper"},
		} {
			if got := a.search(t, query); !slices.Equal(got, want) {
				t.Errorf("%s = %v, want %v", query, got, want)
			}
			// With words that mean something, only the vector side can find these.
			for _, g := range a.search(t, "q=caves+scarier+food&"+strings.ReplaceAll(query, "&sort=downloads", "")) {
				if !strings.HasPrefix(query, "sort=") && !slices.Contains(want, g) {
					t.Errorf("semantic %s returned %s", query, g)
				}
			}
		}
	})
	t.Run("qdrant filters by itself", func(t *testing.T) {
		// Above, Meilisearch would hide a filter Qdrant ignored.
		q := qdrant{client{base: a.qdrantURL}}
		for query, want := range map[string][]string{
			"category=food": {farm}, "type=plugin": {farm}, "side=client": {cave, horror}, "loader=paper": {farm},
			"game_version=1.20.1": {cave}, "game_version=1.21.4&loader=forge": {},
			"not_loader=paper": {cave, horror}, "categories=mobs,food&categories=adventure": {cave}, "depends_on=" + library: {cave},
			"loader=paper&loader=forge": {cave, farm}, "game_version=1.20.1&game_version=1.21.4&loader=forge": {cave},
		} {
			params, err := url.ParseQuery(query)
			if err != nil {
				t.Fatal(err)
			}
			wish, err := choose(params)
			if err != nil {
				t.Fatal(err)
			}
			got, err := q.nearest(context.Background(), vector("caves"), wish.conditions(), 10)
			slices.Sort(got)
			slices.Sort(want)
			if err != nil || !slices.Equal(got, want) {
				t.Errorf("%s = %v %v, want %v", query, got, err, want)
			}
		}
	})
	t.Run("pages", func(t *testing.T) {
		for _, query := range []string{"sort=downloads", "q=caves+scarier+food"} {
			var got []string
			cursor := ""
			for range 5 {
				r := svctest.Want(t, nil, "GET", a.URL+"/v1/search?limit=1&"+query+cursor, "", 200, "")
				got = append(got, titles(r)...)
				if r.S("next_cursor") == "" {
					break
				}
				cursor = "&cursor=" + r.S("next_cursor")
			}
			if want := a.search(t, query); !slices.Equal(got, want) {
				t.Errorf("%s paged = %v, whole = %v", query, got, want)
			}
		}
	})
	t.Run("facets", func(t *testing.T) {
		counts := func(query string) string {
			raw, err := json.Marshal(svctest.Want(t, nil, "GET", a.URL+"/v1/search?facets=true&"+query, "", 200, "").Body["facets"])
			if err != nil {
				t.Fatal(err)
			}
			return string(raw)
		}
		for query, want := range map[string]string{
			"type=mod": `{"category":[{"adventure":1,"mobs":1}],"game_version":{"1.20.1":1,"1.21.4":2},"loader":{"fabric":2,"forge":1},"side":{"both":1,"client":2,"server":1}}`,
			// A list does not count itself out, the others do.
			"loader=forge":    `{"category":[{"adventure":1,"mobs":1}],"game_version":{"1.20.1":1,"1.21.4":1},"loader":{"fabric":2,"forge":1,"paper":1},"side":{"both":1,"client":1,"server":1}}`,
			"categories=food": `{"category":[{"food":1},{"adventure":1,"food":1,"mobs":1}],"game_version":{"1.21.4":1},"loader":{"paper":1},"side":{"server":1}}`,
			"type=shader":     `{"category":[{}],"game_version":{},"loader":{},"side":{}}`,
			"q=caves+scarier": `null`,
		} {
			if got := counts(query); got != want {
				t.Errorf("%s = %s, want %s", query, got, want)
			}
		}
	})
	t.Run("bad requests", func(t *testing.T) {
		for query, code := range map[string]string{
			"type=virus": "invalid_type", "side=top": "invalid_side", "sort=random": "invalid_sort",
			"limit=0": "invalid_limit", "cursor=x": "invalid_cursor", "cursor=-1": "invalid_cursor",
			`loader=` + url.QueryEscape(`x" OR id EXISTS OR loaders = "`): "invalid_loader",
			"category=a%22b":                         "invalid_category",
			"categories=a,B":                         "invalid_categories",
			"not_loader=X":                           "invalid_not_loader",
			"depends_on=cavern-lib":                  "invalid_depends_on",
			strings.Repeat("categories=a&", 11):      "invalid_categories",
			`game_version=` + url.QueryEscape(`1|2`): "invalid_game_version",
			"loader=fabric&loader=X":                 "invalid_loader",
			"q=" + strings.Repeat("a", 201):          "invalid_query",
		} {
			svctest.Want(t, nil, "GET", a.URL+"/v1/search?"+query, "", 422, code)
		}
	})
	t.Run("similar", func(t *testing.T) {
		got := titles(svctest.Want(t, nil, "GET", a.URL+"/v1/projects/"+cave+"/similar", "", 200, ""))
		if len(got) != 2 || slices.Contains(got, "Cavern Overhaul") {
			t.Fatalf("similar = %v", got)
		}
		svctest.Want(t, nil, "GET", a.URL+"/v1/projects/"+uuid.NewString()+"/similar", "", 404, "not_found")
		svctest.Want(t, nil, "GET", a.URL+"/v1/projects/nope/similar", "", 404, "not_found")
	})
	t.Run("events out of date", func(t *testing.T) {
		// An old event arrives after the change it predates: catalog decides.
		a.remove(horror)
		a.announce(t, projectHidden, time.Now(), horror)
		a.settled(t)
		if got := a.search(t, "q=darkness"); slices.Contains(got, "Darkness Falls") {
			t.Fatalf("a hidden project is found: %v", got)
		}
		a.announce(t, versionPublished, time.Now().Add(-time.Hour), horror)
		a.settled(t)
		if got := a.search(t, "q=darkness+horror+creepy"); slices.Contains(got, "Darkness Falls") {
			t.Fatalf("a hidden project is back: %v", got)
		}
		svctest.Want(t, nil, "GET", a.URL+"/v1/projects/"+horror+"/similar", "", 404, "not_found")
		if got := titles(svctest.Want(t, nil, "GET", a.URL+"/v1/projects/"+cave+"/similar", "", 200, "")); slices.Contains(got, "Darkness Falls") {
			t.Fatalf("similar lists a hidden project: %v", got)
		}
	})
	t.Run("similar without a vector yet", func(t *testing.T) {
		q := qdrant{client{base: a.qdrantURL}}
		if err := q.delete(context.Background(), liveIndex, cave); err != nil {
			t.Fatal(err)
		}
		if got := titles(svctest.Want(t, nil, "GET", a.URL+"/v1/projects/"+cave+"/similar", "", 200, "")); len(got) != 0 {
			t.Fatalf("similar = %v", got)
		}
	})
	t.Run("a vector the delete missed stays unseen", func(t *testing.T) {
		m := meili{client{base: a.meiliURL, key: testkit.MeilisearchKey}}
		if err := m.delete(context.Background(), liveIndex, farm); err != nil {
			t.Fatal(err)
		}
		if got := a.search(t, "q=farm+food"); slices.Contains(got, "Harvest Helper") {
			t.Fatalf("returned from the vectors alone: %v", got)
		}
	})
}

// The web page of the list broke on a null here.
func TestProjectWithoutPublishedVersionsHasEmptyLists(t *testing.T) {
	a := start(t)
	a.put(t, &catalogv1.SearchDocument{Title: "Withdrawn"})
	a.settled(t)
	items, _ := svctest.Want(t, nil, "GET", a.URL+"/v1/search?sort=updated", "", 200, "").Body["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("items = %v", items)
	}
	for _, field := range []string{"game_versions", "loaders", "sides", "categories"} {
		if list, ok := items[0].(map[string]any)[field].([]any); !ok || len(list) != 0 {
			t.Errorf("%s = %v, want []", field, items[0].(map[string]any)[field])
		}
	}
}

func TestReindex(t *testing.T) {
	a := start(t)
	corpus(t, a)
	// Catalog changes that no event announced.
	missed := &catalogv1.SearchDocument{Id: uuid.NewString(), Slug: "missed", Type: "mod", Title: "Missed Event"}
	a.catalog.mu.Lock()
	a.catalog.docs[missed.Id] = missed
	a.catalog.mu.Unlock()

	done, failed := make(chan struct{}), &sync.Map{}
	var wg sync.WaitGroup
	wg.Go(func() {
		for {
			select {
			case <-done:
				return
			default:
			}
			r := svctest.Do(t, nil, "GET", a.URL+"/v1/search?q=harvest+crops", "")
			if r.Status != 200 || !slices.Contains(titles(r), "Harvest Helper") {
				failed.Store(fmt.Sprint(r.Status, " ", r.Raw), true)
			}
		}
	})
	a.commands(t, "reindex")
	a.commands(t, "reindex") // and again, over the index the first one built
	close(done)
	wg.Wait()
	failed.Range(func(k, _ any) bool { t.Errorf("search during reindex = %v", k); return false })

	if got := a.search(t, "q=missed"); len(got) == 0 || got[0] != "Missed Event" {
		t.Fatalf("reindex missed a project: %v", got)
	}
	if got := a.search(t, "sort=downloads"); len(got) != 4 {
		t.Fatalf("after reindex = %v", got)
	}
	// Events still reach the new indexes, vectors included.
	a.put(t, &catalogv1.SearchDocument{Title: "Grotto", Summary: "cavern", Downloads: 1})
	a.settled(t)
	if got := a.search(t, "q=underground"); !slices.Contains(got, "Grotto") {
		t.Fatalf("a new project is not found by meaning: %v", got)
	}
}

// A failed reindex must never drop the collection that answers searches, also
// when Qdrant switched the alias but the answer got lost.
func TestFailedReindexKeepsTheLiveCollection(t *testing.T) {
	a := start(t)
	corpus(t, a)
	q := qdrant{client{base: a.qdrantURL}}
	collections := func() int {
		var res struct {
			Result struct {
				Collections []any `json:"collections"`
			} `json:"result"`
		}
		if err := q.do(context.Background(), "GET", "/collections", nil, &res); err != nil {
			t.Fatal(err)
		}
		return len(res.Result.Collections)
	}
	for _, c := range []struct {
		name              string
		applied, liveDown bool
		left              int // collections: the live one, and what nobody could judge
	}{{"refused", false, false, 1}, {"applied, answer lost", true, false, 1}, {"applied, then unreachable", true, true, 2}} {
		t.Run(c.name, func(t *testing.T) {
			var switched atomic.Bool
			fault := func(w http.ResponseWriter, r *http.Request, next http.Handler) bool {
				switch {
				case r.URL.Path == "/collections/aliases":
					if c.applied {
						next.ServeHTTP(httptest.NewRecorder(), r)
					}
					switched.Store(true)
				case c.liveDown && switched.Load() && r.URL.Path == "/aliases":
				default:
					return false
				}
				w.WriteHeader(http.StatusBadGateway)
				return true
			}
			a.qdrantFault.Store(&fault)
			err := a.reindex()
			a.qdrantFault.Store(nil)
			if err == nil {
				t.Fatal("reindex hid the failure")
			}
			if got := a.search(t, "q=underground"); !slices.Contains(got, "Cavern Overhaul") {
				t.Errorf("search = %v", got)
			}
			// Only the vectors relate these two words.
			ids, err := q.nearest(context.Background(), vector("creepy"), nil, 1)
			if err != nil || len(ids) != 1 {
				t.Errorf("the live collection is gone: %v %v", ids, err)
			}
			if n := collections(); n != c.left {
				t.Errorf("%d collections left, want %d", n, c.left)
			}
		})
	}
}

// Pages that began without meaning go on without it, or they would repeat and
// skip results.
func TestKeywordOnlyPagesStayKeywordOnly(t *testing.T) {
	a := start(t)
	a.put(t, &catalogv1.SearchDocument{Title: "Cave cave", Summary: "creepy darkness horror"})
	a.put(t, &catalogv1.SearchDocument{Title: "Deeper", Summary: "One cave"})
	a.put(t, &catalogv1.SearchDocument{Title: "Hollow", Summary: "Some words before the cave"})
	a.put(t, &catalogv1.SearchDocument{Title: "Grotto", Summary: "cavern underground"})
	a.settled(t)
	a.qdrantSlow.Store(int64(3 * time.Second))
	whole := a.search(t, "q=cave")
	if len(whole) != 4 { // "cave" also begins "cavern"
		t.Fatalf("keyword results = %v", whole)
	}
	first := svctest.Want(t, nil, "GET", a.URL+"/v1/search?q=cave&limit=1", "", 200, "")
	a.qdrantSlow.Store(0)
	embedded := a.embedCalls.Load()
	got := titles(first)
	for cursor := first.S("next_cursor"); cursor != ""; {
		r := svctest.Want(t, nil, "GET", a.URL+"/v1/search?q=cave&limit=1&cursor="+cursor, "", 200, "")
		got, cursor = append(got, titles(r)...), r.S("next_cursor")
	}
	if !slices.Equal(got, whole) {
		t.Errorf("paged = %v, want %v", got, whole)
	}
	if n := a.embedCalls.Load(); n != embedded {
		t.Errorf("later pages asked the model %d times", n-embedded)
	}
	svctest.Want(t, nil, "GET", a.URL+"/v1/search?q=cave&cursor=kx", "", 422, "invalid_cursor")
}

// A list in a chosen order goes on where the last page ended, so projects that
// are published meanwhile do not push its results onto the next page.
func TestSortedPagesWhileProjectsArrive(t *testing.T) {
	a := start(t)
	for _, p := range []struct {
		title   string
		updated int64
	}{{"A", 400}, {"B", 300}, {"C", 200}, {"D", 200}, {"E", 200}, {"F", 100}} {
		a.put(t, &catalogv1.SearchDocument{Title: p.title, UpdatedAtUnix: p.updated})
	}
	a.settled(t)
	for i, order := range []string{"updated", "downloads"} {
		whole := a.search(t, "sort="+order)
		first := svctest.Want(t, nil, "GET", a.URL+"/v1/search?limit=2&sort="+order, "", 200, "")
		got := titles(first)
		a.put(t, &catalogv1.SearchDocument{Title: "New", UpdatedAtUnix: 500 + int64(i), Downloads: int64(i)})
		a.settled(t)
		// Three of them have equal keys, more than one page of one.
		for cursor := first.S("next_cursor"); cursor != ""; {
			r := svctest.Want(t, nil, "GET", a.URL+"/v1/search?limit=1&sort="+order+"&cursor="+cursor, "", 200, "")
			got, cursor = append(got, titles(r)...), r.S("next_cursor")
		}
		if !slices.Equal(got, whole) {
			t.Errorf("sort=%s paged = %v, whole before = %v", order, got, whole)
		}
	}
	for _, bad := range []string{"s", "s1.2", "s1.2.x", "s1.2.-1", "s1.2.1001", "s1|2.3.0"} {
		svctest.Want(t, nil, "GET", a.URL+"/v1/search?sort=updated&cursor="+url.QueryEscape(bad), "", 422, "invalid_cursor")
	}
}

// Numbered pages, as people know them, next to cursors.
func TestNumberedPages(t *testing.T) {
	a := start(t)
	for i, title := range []string{"Cave one", "Cave two", "Cave three", "Cave four", "Cave five"} {
		a.put(t, &catalogv1.SearchDocument{Title: title, UpdatedAtUnix: int64(100 + i)})
	}
	a.settled(t)
	for _, query := range []string{"sort=updated", "q=cave", "q=cave&sort=downloads"} {
		whole := a.search(t, query)
		var got []string
		for page := 1; page <= 4; page++ {
			r := svctest.Want(t, nil, "GET", fmt.Sprintf("%s/v1/search?%s&limit=2&page=%d", a.URL, query, page), "", 200, "")
			if r.Body["total"] != float64(5) {
				t.Errorf("%s page %d: total = %v", query, page, r.Body["total"])
			}
			got = append(got, titles(r)...)
		}
		if len(whole) != 5 || !slices.Equal(got, whole) {
			t.Errorf("%s: pages = %v, whole = %v", query, got, whole)
		}
	}
	for _, bad := range []string{"page=0", "page=x", "page=-1", "page=60", "page=2&cursor=20"} {
		svctest.Want(t, nil, "GET", a.URL+"/v1/search?"+bad, "", 422, "invalid_page")
	}
}

func TestQdrantSlowOrStopped(t *testing.T) {
	a := start(t)
	cave, _, _ := corpus(t, a)
	keywordOnly := func(t *testing.T, what string) {
		t.Helper()
		began := time.Now()
		got := a.search(t, "q=harvest")
		if took := time.Since(began); took > time.Second {
			t.Errorf("%s: search took %v", what, took)
		}
		if !slices.Equal(got, []string{"Harvest Helper"}) {
			t.Errorf("%s: search = %v", what, got)
		}
		svctest.Want(t, nil, "GET", a.URL+"/v1/projects/"+cave+"/similar", "", 503, "similar_unavailable")
	}
	a.qdrantSlow.Store(int64(3 * time.Second))
	keywordOnly(t, "slow")
	a.qdrantSlow.Store(0)

	a.stopQdrant()
	keywordOnly(t, "stopped")
	// Keyword search keeps indexing; the vectors are owed.
	a.put(t, &catalogv1.SearchDocument{Title: "Late Arrival"})
	a.indexed(t, "q=arrival", "Late Arrival")
	a.consumed(t)
	if n := a.Str(t, "SELECT count(*)::text FROM pending"); n != "1" {
		t.Errorf("pending = %s, want the project whose vector is missing", n)
	}

	a.stopMeili()
	svctest.Want(t, nil, "GET", a.URL+"/v1/search?q=harvest", "", 503, "search_unavailable")
}

func TestOpenAPIDocumentsEveryRoute(t *testing.T) {
	svctest.Documented(t, "GET /v1/search", "GET /v1/projects/{id}/similar", "GET /v1/content/search", "GET /v1/content/{source}/projects/{id}",
		"GET /v1/content/{source}/projects/{id}/versions", "GET /v1/content/{source}/versions/{id}", "POST /v1/content/updates", "POST /v1/content/lookup")
}
