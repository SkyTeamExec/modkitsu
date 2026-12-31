// What the launcher offers: projects of ModKitsu, Modrinth and CurseForge, each only once.
package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"maps"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/UnknowUser0/modkitsu/platform/auth"
	"github.com/UnknowUser0/modkitsu/platform/httpx"
)

const (
	contentPage = 20
	// So far each site is searched for what another one has on this page. CurseForge gives no more at once.
	contentWindow = 50
	// What is still missing then is asked for by its name in addresses, as long as this. CurseForge answers
	// for one project at a time and does not let its answers be kept, so that is for so many of a page.
	completeBudget = 2 * time.Second
	curseLookups   = 20
	// CurseForge goes no further.
	maxAfter       = 10_000
	maxContentPage = 50
	// A site that takes longer is left out of the results.
	contentBudget = 5 * time.Second
	maxUpdates    = 1000
	// Requests a minute from one address. Each is several to sites that count ours together.
	perContentIP = 300
)

// The order in which a site speaks for a project that several have.
var contentSources = []string{"modkitsu", "modrinth", "curseforge"}

// at is where a project is.
type at struct {
	Source string `json:"source"`
	ID     string `json:"id"`
}

type content struct {
	ID        string    `json:"id"`
	Slug      string    `json:"slug"`
	Type      string    `json:"type"`
	Title     string    `json:"title"`
	Summary   string    `json:"summary"`
	Icon      string    `json:"icon"` // an address, or a hash of ours
	Downloads int64     `json:"downloads"`
	UpdatedAt time.Time `json:"updated_at"`
	Page      string    `json:"page,omitempty"` // where people read about it
	Body      string    `json:"body_md,omitempty"`
	// Who made it, and ours of the categories it has.
	Authors    []string `json:"authors"`
	Categories []string `json:"categories"`
	Followers  int64    `json:"followers"`
	Loaders    []string `json:"loaders"`
	// Only of a single project, and only what its site says.
	GameVersions []string          `json:"game_versions,omitempty"`
	PublishedAt  *time.Time        `json:"published_at,omitempty"`
	License      string            `json:"license,omitempty"`
	LicenseURL   string            `json:"license_url,omitempty"`
	Client       string            `json:"client_side,omitempty"`
	Server       string            `json:"server_side,omitempty"`
	Links        map[string]string `json:"links,omitempty"` // source, issues, wiki, discord, donate
	Gallery      []picture         `json:"gallery,omitempty"`
	// Two projects are the same if they share one of these; see marks.
	Marks   []string `json:"marks"`
	Sources []at     `json:"sources"`
	// Which one it was in what its site answered; some of an answer are left out.
	seat int
}

// The names are those of catalog's versions, so that the launcher reads one form.
type contentVersion struct {
	ID           string              `json:"id"`
	ProjectID    string              `json:"project_id"`
	Number       string              `json:"version_number"`
	Channel      string              `json:"channel"`
	Status       string              `json:"status"`
	PublishedAt  time.Time           `json:"published_at"`
	Changelog    string              `json:"changelog_md"`
	GameVersions []string            `json:"game_versions"`
	Loaders      []string            `json:"loaders"`
	Dependencies []contentDependency `json:"dependencies"`
	Files        []contentFile       `json:"files"`
}

type picture struct {
	URL         string `json:"url"`
	Title       string `json:"title"`
	Description string `json:"description"`
}

// links are the addresses that are there.
func links(pairs ...string) map[string]string {
	out := map[string]string{}
	for i := 0; i < len(pairs); i += 2 {
		if u, err := url.Parse(pairs[i+1]); err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Host != "" {
			out[pairs[i]] = pairs[i+1]
		}
	}
	return out
}

type contentDependency struct {
	ProjectID string  `json:"project_id"`
	VersionID *string `json:"version_id"`
	Kind      string  `json:"kind"`
}

type contentFile struct {
	// Empty if its author does not let others hand it out.
	URL      string `json:"url"`
	Filename string `json:"filename"`
	Size     int64  `json:"size_bytes"`
	SHA512   string `json:"sha512,omitempty"`
	SHA1     string `json:"sha1,omitempty"`
	Primary  bool   `json:"is_primary"`
}

// wish is a search as every site understands it.
type wish struct {
	q, kind, game, sort string   // without a kind, all of them
	loaders, categories []string // any of the loaders, all of the categories
	offset              int
}

// held is a file in somebody's instance.
type held struct {
	Source    string `json:"source"`
	Type      string `json:"type"`
	ProjectID string `json:"project_id"`
	SHA512    string `json:"sha512"`
}

type newer struct {
	Source    string         `json:"source"`
	ProjectID string         `json:"project_id"`
	Version   contentVersion `json:"version"`
}

// site is a source outside of ModKitsu.
type site interface {
	search(ctx context.Context, w wish) ([]content, int, error)
	project(ctx context.Context, id string) (content, error)
	// versions are newest first; game may be empty.
	versions(ctx context.Context, id, game string) ([]contentVersion, error)
	version(ctx context.Context, id string) (contentVersion, error)
	updates(ctx context.Context, items []held, game string, loaders []string) ([]newer, error)
	validID(id string) bool
}

var afterPattern = regexp.MustCompile(`^\d{1,5}\.\d{1,5}\.\d{1,5}$`)

var aside = regexp.MustCompile(`\([^)]*\)|\[[^\]]*\]`)

func plain(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, s)
}

// person is a name as far as people keep it: they are thexaero here and Xaero96 there.
func person(name string) string {
	name = plain(name)
	short := strings.TrimPrefix(strings.TrimRightFunc(name, unicode.IsDigit), "the")
	if r := []rune(short); len(r) >= 4 {
		return string(r[:min(len(r), 5)])
	}
	return name
}

// marks tell whether projects of two sites are one: they have the same name, but for what stands in
// brackets, and an author in common or their code belongs to the same account. The name alone does not
// do: of 131 pairs with one name, about 20 were works of different people (December 2026).
func marks(title string, authors []string, code string) []string {
	title = plain(aside.ReplaceAllString(title, ""))
	out := []string{}
	if title == "" {
		return out
	}
	if u, err := url.Parse(code); err == nil && u.Host != "" {
		if owner, _, ok := strings.Cut(strings.Trim(u.Path, "/"), "/"); ok {
			authors = append(slices.Clone(authors), owner)
		}
	}
	for _, name := range authors {
		if name = person(name); name != "" && !slices.Contains(out, title+"/"+name) {
			out = append(out, title+"/"+name)
		}
	}
	return out
}

// atModrinth is the mark of a slug: a slug taken at Modrinth is only free here for its owner
// (freeAtModrinth in catalog), so the same one means the same project.
func atModrinth(slug string) string { return "modrinth/" + slug }

func same(a, b []string) bool {
	return slices.ContainsFunc(a, func(m string) bool { return slices.Contains(b, m) })
}

// match is how much a title is what was asked for: the less, the more.
func match(q, title string) int {
	q, title = strings.ToLower(q), strings.ToLower(title)
	switch {
	case q == "" || title == q:
		return 0
	case strings.HasPrefix(title, q):
		return 1
	case !slices.ContainsFunc(strings.Fields(q), func(word string) bool { return !strings.Contains(title, word) }):
		return 2
	}
	return 3
}

func rank(a at) int { return slices.Index(contentSources, a.Source) }

func (c content) lacks(source string) bool {
	return !slices.ContainsFunc(c.Sources, func(a at) bool { return a.Source == source })
}

// take adds what another site has of the same project. The first of its sites speaks for it, but
// the most downloads and the latest change count, whichever site says so.
func (c *content) take(other content) {
	sources, all := append(slices.Clone(c.Sources), other.Sources...), append(slices.Clone(c.Marks), other.Marks...)
	downloads, updated := max(c.Downloads, other.Downloads), c.UpdatedAt
	if other.UpdatedAt.After(updated) {
		updated = other.UpdatedAt
	}
	if rank(other.Sources[0]) < rank(c.Sources[0]) {
		*c = other
	}
	slices.SortFunc(sources, func(a, b at) int { return rank(a) - rank(b) })
	slices.Sort(all)
	c.Sources, c.Marks, c.Downloads, c.UpdatedAt = sources, slices.Compact(all), downloads, updated
}

// sorted takes a page from the lists, each of which is in order already, so that the whole is in
// order. used is how far it got in each; where a list ends but its site has more, the page ends too.
func sorted(order string, lists [][]content, ended []bool) (out []content, used []int) {
	out, used = []content{}, make([]int, len(lists))
	gone := make([]map[int]bool, len(lists))
	at := make([]int, len(lists))
	for i := range gone {
		gone[i] = map[int]bool{}
	}
	before := func(a, b content) bool {
		if order == "updated" {
			return a.UpdatedAt.After(b.UpdatedAt)
		}
		return a.Downloads > b.Downloads
	}
	for len(out) < contentPage {
		best := -1
		for i, l := range lists {
			for at[i] < len(l) && gone[i][at[i]] {
				at[i]++
			}
			if at[i] == len(l) {
				if !ended[i] {
					best = -1
					break
				}
				continue
			}
			if best < 0 || before(l[at[i]], lists[best][at[best]]) {
				best = i
			}
		}
		if best < 0 {
			break
		}
		c := lists[best][at[best]]
		gone[best][at[best]] = true
		for i, l := range lists {
			for j := range l {
				if !gone[i][j] && c.lacks(l[j].Sources[0].Source) && same(c.Marks, l[j].Marks) {
					c.take(l[j])
					gone[i][j] = true
				}
			}
		}
		out = append(out, c)
	}
	for i, l := range lists {
		for at[i] < len(l) && gone[i][at[i]] {
			at[i]++
		}
		used[i] = contentWindow
		if at[i] < len(l) {
			used[i] = l[at[i]].seat
		}
	}
	return out, used
}

// complete asks the sites for what they have of the projects on a page and did not say, since it is
// far down in their own order. What does not answer in time is left out.
func (a *api) complete(ctx context.Context, items []content, away []string) []content {
	ctx, cancel := context.WithTimeout(ctx, completeBudget)
	defer cancel()
	// add gives what was found to the card it belongs to, unless one on the page has it already. That
	// may show that two cards are one, such as ours and the one of CurseForge.
	add := func(found content) {
		theirs := found.Sources[0]
		if slices.ContainsFunc(items, func(c content) bool { return slices.Contains(c.Sources, theirs) }) {
			return
		}
		for i := range items {
			if !items[i].lacks(theirs.Source) || !same(items[i].Marks, found.Marks) {
				continue
			}
			items[i].take(found)
			for j := len(items) - 1; j > i; j-- {
				other := items[j]
				if same(items[i].Marks, other.Marks) && !slices.ContainsFunc(other.Sources, func(a at) bool { return !items[i].lacks(a.Source) }) {
					items[i].take(other)
					items = slices.Delete(items, j, j+1)
				}
			}
			return
		}
	}
	slugs := func(lacking string) (out []string) {
		for _, c := range items {
			if c.lacks(lacking) && c.Slug != "" && modrinthID.MatchString(c.Slug) {
				out = append(out, c.Slug)
			}
		}
		return out
	}
	if m, ok := a.sites["modrinth"].(modrinth); ok && !slices.Contains(away, "modrinth") {
		if ask := slugs("modrinth"); len(ask) > 0 {
			about, err := m.about(ctx, ask)
			if err != nil {
				slog.WarnContext(ctx, "cards not completed", "source", "modrinth", "error", err)
			} else if len(about) > 0 {
				for _, c := range m.contents(ctx, about) {
					add(c)
				}
			}
		}
	}
	var ours []content
	var theirs [curseLookups][]content
	var wg sync.WaitGroup
	if ask := slugs("modkitsu"); len(ask) > 0 {
		wg.Go(func() {
			found, _, err := a.ix.meili.search(ctx, "", meiliFilter([]condition{{field: "slug", values: ask}}), nil, 0, len(ask))
			if err != nil {
				slog.WarnContext(ctx, "cards not completed", "source", "modkitsu", "error", err)
			}
			ours = asContent(found)
		})
	}
	if c, ok := a.sites["curseforge"].(curseforge); ok && !slices.Contains(away, "curseforge") {
		ask := []string{}
		for _, own := range []bool{true, false} { // ours first
			for _, i := range items {
				// Only by its slug nobody knows whose it is there.
				if i.lacks("modkitsu") != own && !i.lacks("modrinth") && i.lacks("curseforge") && i.Slug != "" {
					ask = append(ask, i.Slug)
				}
			}
		}
		for i, slug := range ask[:min(len(ask), curseLookups)] {
			wg.Go(func() {
				found, err := c.named(ctx, slug)
				if err != nil {
					slog.WarnContext(ctx, "cards not completed", "source", "curseforge", "error", err)
				}
				theirs[i] = found
			})
		}
	}
	wg.Wait()
	for _, found := range append(theirs[:], ours) {
		for _, c := range found {
			add(c)
		}
	}
	return items
}

// merge puts what the sites found into one list in which none comes first by itself: by date or
// downloads if that is asked for, and else what is named as asked, then each site in turn, the one
// taken by more people first. What a site has twice under one name, such as a project for each
// loader, stays apart. What comes after a page only completes it.
func merge(q, order string, lists ...[]content) []content {
	out := []content{}
	turns := []int{} // in which the first site of each had it
	longest := 0
	for _, l := range lists {
		longest = max(longest, len(l))
	}
	for i := range longest {
	next:
		for _, l := range lists {
			if i >= len(l) {
				continue
			}
			c := l[i]
			for j := range out {
				have := &out[j]
				if !have.lacks(c.Sources[0].Source) || !same(have.Marks, c.Marks) {
					continue
				}
				have.take(c)
				continue next
			}
			if i < contentPage {
				out = append(out, c)
				turns = append(turns, i)
			}
		}
	}
	by := make([]int, len(out))
	for i := range by {
		by[i] = i
	}
	slices.SortStableFunc(by, func(x, y int) int {
		more := cmp.Compare(out[y].Downloads, out[x].Downloads)
		switch order {
		case "downloads":
			return more
		case "updated":
			return out[y].UpdatedAt.Compare(out[x].UpdatedAt)
		}
		return cmp.Or(cmp.Compare(match(q, out[x].Title), match(q, out[y].Title)), cmp.Compare(turns[x], turns[y]), more)
	})
	sorted := make([]content, len(out))
	for i, j := range by {
		sorted[i] = out[j]
	}
	return sorted
}

func (a *api) registerContent(mux *http.ServeMux, m *auth.Middleware) {
	route := func(pattern string, h func(http.ResponseWriter, *http.Request) error) {
		mux.Handle(pattern, m.Public(perContentIP, httpx.Handle(h)))
	}
	route("GET /v1/content/search", a.searchContent)
	route("GET /v1/content/skins", a.publicSkins)
	route("GET /v1/content/{source}/projects/{id}", a.contentProject)
	route("GET /v1/content/{source}/projects/{id}/versions", a.contentVersions)
	route("GET /v1/content/{source}/versions/{id}", a.contentVersion)
	route("POST /v1/content/updates", a.contentUpdates)
	route("POST /v1/content/lookup", a.contentLookup)
}

// own searches ModKitsu.
func (a *api) own(ctx context.Context, w wish) ([]content, int, error) {
	c := chosen{loaders: w.loaders}
	if w.kind != "" {
		c.types = []string{w.kind}
	}
	for _, id := range w.categories {
		c.categories = append(c.categories, []string{id})
	}
	if w.game != "" {
		c.games = []string{w.game}
	}
	var found []document
	var total int
	var err error
	if w.sort == "relevance" && w.q != "" {
		found, _, err = a.hybrid(ctx, w.q, c.conditions(), false)
		total = len(found)
		found = found[min(w.offset, total):min(w.offset+contentWindow, total)]
	} else {
		order := sorts[w.sort]
		if order == nil {
			order = sorts["downloads"]
		}
		found, total, err = a.ix.meili.search(ctx, w.q, meiliFilter(c.conditions()), order, w.offset, contentWindow)
	}
	return asContent(found), total, err
}

func asContent(found []document) []content {
	out := make([]content, len(found))
	for i, d := range found {
		out[i] = content{ID: d.ID, Slug: d.Slug, Type: d.Type, Title: d.Title, Summary: d.Summary, Icon: d.Icon, Downloads: d.Downloads,
			UpdatedAt: time.Unix(d.UpdatedAt, 0).UTC(), Authors: []string{}, Categories: append([]string{}, d.Categories...), Loaders: append([]string{}, d.Loaders...), Marks: []string{atModrinth(d.Slug)}, Sources: []at{{"modkitsu", d.ID}}, seat: i}
	}
	return out
}

func (a *api) searchContent(w http.ResponseWriter, r *http.Request) error {
	params := r.URL.Query()
	ask := wish{q: strings.TrimSpace(params.Get("q")), kind: params.Get("type"), game: params.Get("game_version"),
		sort: cmp.Or(params.Get("sort"), "relevance"), loaders: params["loader"], categories: params["category"]}
	page, ok := number(params.Get("page"), 1, 1, maxContentPage)
	source := params.Get("source")
	// How far each site was read, for a list in order. Without it each page has some of each site.
	after, going := make([]int, len(contentSources)), params.Has("after") && ask.sort != "relevance"
	if part := params.Get("after"); part != "" {
		ok = ok && afterPattern.MatchString(part)
		for i, n := range strings.Split(part, ".") {
			if ok {
				after[i], _ = strconv.Atoi(n)
				ok = after[i] <= maxAfter
			}
		}
	}
	switch {
	case !utf8.ValidString(ask.q) || utf8.RuneCountInString(ask.q) > maxQuery:
		return httpx.Invalid("invalid_query", "q must be at most 200 characters")
	case ask.kind != "" && !slices.Contains(types, ask.kind):
		return httpx.Invalid("invalid_type", "type must be mod, plugin, modpack, resourcepack, datapack or shader")
	case ask.game != "" && !gamePattern.MatchString(ask.game):
		return httpx.Invalid("invalid_game_version", "not a game version")
	case len(ask.loaders) > 5 || slices.ContainsFunc(ask.loaders, func(l string) bool { return !loaderPattern.MatchString(l) }):
		return httpx.Invalid("invalid_loader", "not a loader, or more than 5")
	case len(ask.categories) > 5 || slices.ContainsFunc(ask.categories, func(c string) bool { return !loaderPattern.MatchString(c) }):
		return httpx.Invalid("invalid_category", "not a category, or more than 5")
	case ask.sort != "relevance" && sorts[ask.sort] == nil:
		return httpx.Invalid("invalid_sort", "sort must be relevance, downloads or updated")
	case !ok:
		return httpx.Invalid("invalid_page", "page must be 1 to 50, and after what the page before said is next")
	case source != "" && !slices.Contains(contentSources, source):
		return httpx.Invalid("invalid_source", "source must be modkitsu, modrinth or curseforge")
	}
	ctx, cancel := context.WithTimeout(r.Context(), contentBudget)
	defer cancel()
	type answer struct {
		items []content
		total int
		err   error
	}
	answers := make([]answer, len(contentSources))
	var wg sync.WaitGroup
	for i, name := range contentSources {
		if source != "" && source != name {
			continue
		}
		wg.Go(func() {
			search := a.own
			if s := a.sites[name]; s != nil {
				search = s.search
			} else if name != "modkitsu" {
				// Not set up: only who asks for it by name is told.
				if source != "" {
					answers[i].err = errors.New("not set up")
				}
				return
			}
			ask := ask
			ask.offset = (page - 1) * contentPage
			if going {
				ask.offset = after[i]
			}
			found, total, err := search(ctx, ask)
			if err != nil {
				slog.WarnContext(ctx, "content left out", "source", name, "error", err)
			}
			answers[i] = answer{found, total, err}
		})
	}
	wg.Wait()
	away, more := []string{}, false
	lists, ended := make([][]content, len(answers)), make([]bool, len(answers))
	for i, got := range answers {
		ended[i] = got.err != nil || got.total <= after[i]+contentWindow
		if got.err != nil {
			away = append(away, contentSources[i])
			continue
		}
		lists[i] = got.items
		more = more || (page < maxContentPage && len(got.items) > 0 && got.total > page*contentPage)
	}
	var items []content
	next := ""
	if going {
		var used []int
		items, used = sorted(ask.sort, lists, ended)
		more = false
		parts := make([]string, len(used))
		for i, n := range used {
			if answers[i].err != nil {
				n = 0
			}
			n = min(after[i]+n, answers[i].total)
			more = more || n < min(answers[i].total, maxAfter)
			parts[i] = strconv.Itoa(max(n, after[i]))
		}
		if more {
			next = strings.Join(parts, ".")
		}
	} else {
		items = merge(ask.q, ask.sort, lists...)
	}
	if source == "" {
		items = a.complete(r.Context(), items, away)
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "more": more, "next": next, "away": away})
	return nil
}

// told turns what a site said into what we say.
func told(r *http.Request, source string, err error) error {
	if hasStatus(err, http.StatusNotFound) {
		return httpx.ErrNotFound
	}
	slog.WarnContext(r.Context(), "content unavailable", "source", source, "error", err)
	return &httpx.Error{Status: http.StatusBadGateway, Code: "source_unavailable", Detail: "this site does not answer right now"}
}

func (a *api) named(r *http.Request) (string, string, site, error) {
	name, id := r.PathValue("source"), r.PathValue("id")
	s := a.sites[name]
	if s == nil || !s.validID(id) {
		return "", "", nil, httpx.ErrNotFound
	}
	return name, id, s, nil
}

func (a *api) contentProject(w http.ResponseWriter, r *http.Request) error {
	name, id, s, err := a.named(r)
	if err != nil {
		return err
	}
	p, err := s.project(r.Context(), id)
	if err != nil {
		return told(r, name, err)
	}
	httpx.WriteJSON(w, http.StatusOK, p)
	return nil
}

func (a *api) contentVersions(w http.ResponseWriter, r *http.Request) error {
	name, id, s, err := a.named(r)
	if err != nil {
		return err
	}
	game := r.URL.Query().Get("game_version")
	if game != "" && !gamePattern.MatchString(game) {
		return httpx.Invalid("invalid_game_version", "not a game version")
	}
	all, err := s.versions(r.Context(), id, game)
	if err != nil {
		return told(r, name, err)
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": append([]contentVersion{}, all...)})
	return nil
}

func (a *api) contentVersion(w http.ResponseWriter, r *http.Request) error {
	name, id, s, err := a.named(r)
	if err != nil {
		return err
	}
	v, err := s.version(r.Context(), id)
	if err != nil {
		return told(r, name, err)
	}
	httpx.WriteJSON(w, http.StatusOK, v)
	return nil
}

func (a *api) contentUpdates(w http.ResponseWriter, r *http.Request) error {
	in, ok := httpx.DecodeJSON[struct {
		Game    string   `json:"game_version"`
		Loaders []string `json:"loaders"`
		Items   []held   `json:"items"`
	}](w, r)
	if !ok {
		return nil
	}
	if !gamePattern.MatchString(in.Game) || len(in.Loaders) > 5 || len(in.Items) > maxUpdates {
		return httpx.Invalid("invalid_items", "game_version, at most 5 loaders and at most 1000 items")
	}
	of := map[string][]held{}
	for _, h := range in.Items {
		s := a.sites[h.Source]
		if s == nil {
			continue // not set up here; its files stay as they are
		}
		if !s.validID(h.ProjectID) || !sha512Pattern.MatchString(h.SHA512) || !slices.Contains(types, h.Type) {
			return httpx.Invalid("invalid_items", "an item needs source, type, project_id and sha512")
		}
		of[h.Source] = append(of[h.Source], h)
	}
	out := []newer{}
	for name, items := range of {
		found, err := a.sites[name].updates(r.Context(), items, in.Game, in.Loaders)
		if err != nil {
			return told(r, name, err)
		}
		for i := range found {
			found[i].Source = name
		}
		out = append(out, found...)
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": out})
	return nil
}

var sha512Pattern = regexp.MustCompile(`^[0-9a-f]{128}$`)

// contentLookup says what files are. CurseForge knows files by a sum of its own, a fingerprint.
// shortcut: the launcher sends none, so files from there that somebody adds to an instance by hand
// stay nameless; have it send them as the agent does if people ask.
func (a *api) contentLookup(w http.ResponseWriter, r *http.Request) error {
	in, ok := httpx.DecodeJSON[struct {
		SHA512s      []string          `json:"sha512s"`
		Fingerprints map[string]uint32 `json:"fingerprints"` // by SHA-512
	}](w, r)
	if !ok {
		return nil
	}
	maps.DeleteFunc(in.Fingerprints, func(sum string, _ uint32) bool { return !slices.Contains(in.SHA512s, sum) })
	if n := len(in.SHA512s); n < 1 || n > 100 || slices.ContainsFunc(in.SHA512s, func(s string) bool { return !sha512Pattern.MatchString(s) }) {
		return httpx.Invalid("invalid_hashes", "1 to 100 SHA-512 hashes in lower case hex")
	}
	found, err := a.modrinth.lookup(r.Context(), in.SHA512s)
	if err != nil {
		return told(r, "modrinth", err)
	}
	for i := range found {
		found[i].Source = "modrinth"
		delete(in.Fingerprints, found[i].SHA512)
	}
	if c, ok := a.sites["curseforge"].(curseforge); ok && len(in.Fingerprints) > 0 {
		more, err := c.lookup(r.Context(), in.Fingerprints)
		if err != nil {
			return told(r, "curseforge", err)
		}
		found = append(found, more...)
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": append([]known{}, found...)})
	return nil
}

func asList(values []string) string {
	raw, _ := json.Marshal(values) // strings always can
	return string(raw)
}
