package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/UnknowUser0/modkitsu/platform/auth"
)

const curseKey = "$2a$10$not-a-real-key"

// outside plays the three engines behind GET /v1/content: answers by "METHOD /path", and what was asked.
type outside struct {
	keyless bool // no key of CurseForge
	answers map[string]string
	asked   []string
	bodies  []string
}

func contentAPI(t *testing.T, o *outside) *httptest.Server {
	t.Helper()
	var one = make(chan struct{}, 1)
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		one <- struct{}{}
		defer func() { <-one }()
		body, _ := io.ReadAll(r.Body)
		o.asked, o.bodies = append(o.asked, r.Method+" "+r.URL.String()), append(o.bodies, string(body))
		if curse := strings.HasPrefix(r.URL.Path, "/v1/"); curse != (r.Header.Get("x-api-key") == curseKey) {
			t.Errorf("%s: the key of CurseForge goes to CurseForge only", r.URL.Path)
		}
		answer, ok := o.answers[r.Method+" "+r.URL.Path]
		if !ok {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		_, _ = io.WriteString(w, answer)
	}))
	t.Cleanup(fake.Close)
	m := modrinth{client{base: fake.URL}}
	a := &api{ix: &indexer{meili: meili{client{base: fake.URL}}}, modrinth: m,
		sites: map[string]site{"modrinth": m, "curseforge": curseforge{client{base: fake.URL, key: curseKey, keyHeader: "x-api-key"}}}}
	if o.keyless {
		delete(a.sites, "curseforge")
	}
	mux := http.NewServeMux()
	a.registerContent(mux, &auth.Middleware{Name: "search"})
	api := httptest.NewServer(mux)
	t.Cleanup(api.Close)
	return api
}

func call(t *testing.T, api *httptest.Server, method, path, body string, status int, out any) string {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, api.URL+"/v1/content/"+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	raw, _ := io.ReadAll(res.Body)
	if res.StatusCode != status {
		t.Fatalf("%s %s = %d %s, want %d", method, path, res.StatusCode, raw, status)
	}
	if strings.Contains(string(raw), curseKey) {
		t.Errorf("%s tells the key", path)
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			t.Fatal(err)
		}
	}
	return string(raw)
}

type cards struct {
	Items []content
	More  bool
	Away  []string
}

func (c cards) names() []string {
	var out []string
	for _, i := range c.Items {
		name := i.Title
		for _, s := range i.Sources {
			name += " " + s.Source + ":" + s.ID
		}
		out = append(out, name)
	}
	return out
}

func TestContentOfThreeSites(t *testing.T) {
	o := &outside{answers: map[string]string{
		"POST /indexes/projects/search": `{"hits":[{"id":"u1","slug":"fox","title":"Fox","type":"mod"}],"estimatedTotalHits":1}`,
		"GET /v2/search": `{"total_hits":21,"hits":[
			{"gallery":["https://cdn.modrinth.com/a.webp"],"license":"MIT","project_id":"s1","slug":"sodium","title":"Sodium","author":"jellysquid3","project_type":"mod","downloads":5},
			{"project_id":"c1","slug":"chalk","title":"Chalk","author":"DaFuqs","project_type":"mod"},
			{"project_id":"f1","slug":"fox","title":"Fox!","author":"somebody","project_type":"mod"}]}`,
		"GET /v2/projects": `[{"id":"s1","source_url":"https://github.com/CaffeineMC/sodium"},{"id":"c1","source_url":"https://github.com/dafuqs/chalk"}]`,
		"GET /v1/mods/search": `{"pagination":{"totalCount":4},"data":[
			{"id":32,"gameId":432,"classId":6,"name":"Chalk","slug":"chalk","authors":[{"name":"mortuusars"}],"links":{"sourceUrl":"https://github.com/mortuusars/chalk"},"downloadCount":1.2e+08,"logo":null},
			{"id":39,"gameId":432,"classId":6,"name":"Sodium (Fabric)","slug":"sodium","authors":[{"name":"JellySquid"}],"links":{"websiteUrl":"https://www.curseforge.com/minecraft/mc-mods/sodium","sourceUrl":"https://github.com/caffeinemc/sodium"}},
			{"id":40,"gameId":432,"classId":6,"name":"Sodium (Forge)","authors":[],"links":{"sourceUrl":"https://github.com/caffeinemc/sodium"}}]}`,
	}}
	api := contentAPI(t, o)
	var got cards
	call(t, api, "GET", "search?q=a%26b&type=mod&game_version=1.21.1&loader=fabric&sort=downloads", "", 200, &got)
	// Most downloads first, whichever site has it.
	want := []string{"Chalk curseforge:32", // of other people than the one at Modrinth
		"Sodium modrinth:s1 curseforge:39", "Fox modkitsu:u1 modrinth:f1", "Chalk modrinth:c1", "Sodium (Forge) curseforge:40"}
	if !slices.Equal(got.names(), want) || !got.More || len(got.Away) != 0 {
		t.Errorf("got %q, more %v, away %v", got.names(), got.More, got.Away)
	}
	if got.Items[0].Downloads != 120_000_000 {
		t.Errorf("downloads = %d", got.Items[0].Downloads)
	}
	asked := strings.Join(o.asked, "\n")
	for _, part := range []string{"query=a%26b", "searchFilter=a%26b", "gameVersion=1.21.1", "modLoaderTypes=%5B4%5D", "gameId=432"} {
		if !strings.Contains(asked, part) {
			t.Errorf("nobody was asked for %s:\n%s", part, asked)
		}
	}

	// Filters are each site's own. Who chooses two categories wants both.
	o.asked, o.bodies = nil, nil
	call(t, api, "GET", "search?type=mod&category=world-generation&category=magic&loader=fabric&loader=quilt&source=", "", 200, &got)
	asked, _ = url.QueryUnescape(strings.Join(o.asked, "\n"))
	for _, part := range []string{`["categories:worldgen"],["categories:magic"]`, `["categories:fabric","categories:quilt"]`, "categoryIds=[406,419]", "modLoaderTypes=[4,5]"} {
		if !strings.Contains(asked, part) {
			t.Errorf("nobody was asked for %s:\n%s", part, asked)
		}
	}
	if bodies := strings.Join(o.bodies, ""); !strings.Contains(bodies, "world-generation") {
		t.Errorf("ModKitsu was asked %s", bodies)
	}
	// A category CurseForge does not have leaves it out, rather than showing what does not fit.
	call(t, api, "GET", "search?type=mod&category=economy&source=curseforge", "", 200, &got)
	if len(got.Items) != 0 || len(got.Away) != 0 {
		t.Errorf("economy at CurseForge: %q, away %v", got.names(), got.Away)
	}

	// The others go on without a site that refuses.
	delete(o.answers, "GET /v1/mods/search")
	call(t, api, "GET", "search?type=mod", "", 200, &got)
	if !slices.Equal(got.Away, []string{"curseforge"}) || len(got.Items) != 3 {
		t.Errorf("without CurseForge: %q, away %v", got.names(), got.Away)
	}
	o.asked = nil
	call(t, api, "GET", "search?type=modpack&source=modkitsu", "", 200, &got)
	if len(o.asked) != 1 {
		t.Errorf("asked %q for one source", o.asked)
	}

	// A site without a key is missed only by who asks for it.
	o.keyless = true
	api = contentAPI(t, o)
	call(t, api, "GET", "search?type=mod", "", 200, &got)
	if len(got.Away) != 0 {
		t.Errorf("without a key: away %v", got.Away)
	}
	call(t, api, "GET", "search?type=mod&source=curseforge", "", 200, &got)
	if !slices.Equal(got.Away, []string{"curseforge"}) {
		t.Errorf("asked for a site without a key: away %v", got.Away)
	}
	for _, bad := range []string{"type=world", "type=mod&page=0", "type=mod&source=x", "type=mod&game_version=1%22%5D", "type=mod&loader=A%22", "type=mod&sort=x", "type=mod&category=A%22"} {
		call(t, api, "GET", "search?"+bad, "", 422, nil)
	}
}

func TestContentOfEveryType(t *testing.T) {
	o := &outside{answers: map[string]string{
		"POST /indexes/projects/search": `{"hits":[],"estimatedTotalHits":0}`,
		"GET /v2/search": `{"total_hits":3,"hits":[
			{"project_id":"a1","slug":"all","title":"All","project_type":"mod","categories":["paper","fabric","datapack","utility"]},
			{"project_id":"p1","slug":"plug","title":"Plug","project_type":"mod","categories":["paper","velocity","utility"]},
			{"project_id":"d1","slug":"data","title":"Data","project_type":"mod","categories":["datapack"]}]}`,
		"GET /v2/projects": `[]`,
		"GET /v1/mods/search": `{"pagination":{"totalCount":2},"data":[
			{"id":5,"gameId":432,"classId":5,"name":"Bukkit thing"},{"id":17,"gameId":432,"classId":17,"name":"A world"}]}`,
	}}
	api := contentAPI(t, o)
	types := func(query string) (out []string) {
		o.asked = nil
		var got cards
		call(t, api, "GET", "search"+query, "", 200, &got)
		for _, i := range got.Items {
			out = append(out, i.Title+" "+i.Type)
		}
		return out
	}
	if got := types(""); !slices.Equal(got, []string{"All mod", "Bukkit thing plugin", "Plug plugin", "Data datapack"}) {
		t.Errorf("everything = %q", got)
	}
	asked, _ := url.QueryUnescape(strings.Join(o.asked, "\n"))
	if !strings.Contains(asked, `"project_type:plugin"`) || strings.Contains(asked, "classId") {
		t.Errorf("asked for everything with %s", asked)
	}
	if got := types("?type=plugin&loader=paper&source=modrinth"); got[0] != "All plugin" {
		t.Errorf("plugins = %q", got)
	}
	for kind, class := range map[string]string{"plugin": "5", "datapack": "6945"} {
		types("?type=" + kind)
		if asked := strings.Join(o.asked, "\n"); !strings.Contains(asked, "classId="+class) {
			t.Errorf("%s asked for %s", kind, asked)
		}
	}
}

func TestPeopleAreKnownByTheirNames(t *testing.T) {
	for _, pair := range [][2]string{{"thexaero", "Xaero96"}, {"jellysquid3", "JellySquid"}, {"DaFuqs", "dafuqsy"}} {
		if !same(marks("Map (Fabric)", []string{pair[0]}, ""), marks("Map", []string{pair[1]}, "")) {
			t.Errorf("%q are two people", pair)
		}
	}
	for _, pair := range [][2]string{{"mortuusars", "DaFuqs"}, {"cpw", "cpx"}, {"123", "124"}} {
		if same(marks("Map", []string{pair[0]}, ""), marks("Map", []string{pair[1]}, "")) {
			t.Errorf("%q are one person", pair)
		}
	}
}

func TestLaterResultsOnlyCompleteAPage(t *testing.T) {
	list := func(source string, first, count int) []content {
		out := make([]content, count)
		for i := range out {
			id := strconv.Itoa(first + i)
			out[i] = content{Title: id, Marks: []string{id}, Sources: []at{{source, id}}}
		}
		return out
	}
	got := merge("", "relevance", nil, list("modrinth", 0, 50), list("curseforge", 30, 50))
	both := slices.DeleteFunc(slices.Clone(got), func(c content) bool { return len(c.Sources) < 2 })
	if len(got) != 40 || len(both) != 20 {
		t.Errorf("%d results, %d of both, want 40 and 20", len(got), len(both))
	}
}

func TestNoSiteComesFirstByItself(t *testing.T) {
	one := func(source, title string, downloads int64, day int) content {
		return content{Title: title, Downloads: downloads, UpdatedAt: time.Unix(int64(day)*86400, 0), Marks: []string{source + title}, Sources: []at{{source, title}}}
	}
	lists := [][]content{
		{one("modkitsu", "Force Nether", 0, 3), one("modkitsu", "Tiny", 2, 1)},
		{one("modrinth", "Fabric API", 300, 2), one("modrinth", "Sodium", 200, 9)},
		{one("curseforge", "Nether Netherite", 30, 0)},
	}
	for _, c := range []struct {
		q, sort string
		want    []string
	}{
		// Each site gets a turn, and within a turn the one more people took comes first.
		{"", "relevance", []string{"Fabric API", "Nether Netherite", "Force Nether", "Sodium", "Tiny"}},
		{"", "downloads", []string{"Fabric API", "Sodium", "Nether Netherite", "Tiny", "Force Nether"}},
		{"", "updated", []string{"Sodium", "Force Nether", "Fabric API", "Tiny", "Nether Netherite"}},
		// What was asked for by name leads, wherever it is.
		{"sodium", "relevance", []string{"Sodium", "Fabric API", "Nether Netherite", "Force Nether", "Tiny"}},
		{"force nether", "relevance", []string{"Force Nether", "Fabric API", "Nether Netherite", "Sodium", "Tiny"}},
	} {
		var got []string
		for _, found := range merge(c.q, c.sort, lists...) {
			got = append(got, found.Title)
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%q by %s: %v, want %v", c.q, c.sort, got, c.want)
		}
	}
}

// What one site shows far down, or not at all, still belongs to the card: "Force Nether" was only of
// ModKitsu until somebody typed its name.
func TestCardsKnowEverySite(t *testing.T) {
	o := &outside{answers: map[string]string{
		"POST /indexes/projects/search": `{"hits":[{"id":"u1","slug":"force-nether","title":"Force Nether","type":"mod","downloads":3},{"id":"u2","slug":"ours","title":"Ours","type":"mod"}],"estimatedTotalHits":2}`,
		"GET /v2/search":                `{"total_hits":0,"hits":[]}`,
		"GET /v2/projects": `[{"id":"m1","slug":"force-nether","title":"Force Nether","project_type":"mod","downloads":40,"team":"t1","updated":"2026-12-01T00:00:00Z"},
			{"id":"m2","slug":"chalk","title":"Chalk","project_type":"mod","team":"t2","downloads":70}]`,
		"GET /v2/teams": `[[{"team_id":"t1","user":{"username":"kitsune"}}],[{"team_id":"t2","user":{"username":"DaFuqs"}}]]`,
		"GET /v1/mods/search": `{"pagination":{"totalCount":0},"data":[{"id":7,"gameId":432,"classId":6,"name":"Force Nether","slug":"force-nether","authors":[{"name":"Kitsune"}],"downloadCount":900},
			{"id":8,"gameId":432,"classId":6,"name":"Chalk","slug":"chalk","authors":[{"name":"mortuusars"}],"downloadCount":5}]}`,
	}}
	api := contentAPI(t, o)
	var got cards
	call(t, api, "GET", "search?type=mod&source=", "", 200, &got)
	want := []string{"Force Nether modkitsu:u1 modrinth:m1 curseforge:7", "Chalk curseforge:8", "Ours modkitsu:u2"}
	slices.Sort(want)
	names := got.names()
	if slices.Sort(names); !slices.Equal(names, want) {
		t.Errorf("got %q", names)
	}
	for _, c := range got.Items {
		if c.ID == "u1" && (c.Downloads != 900 || c.UpdatedAt.Year() != 2026) {
			t.Errorf("%d downloads, updated %s: want the most and the latest of all sites", c.Downloads, c.UpdatedAt)
		}
	}
	// Without the others it is still there.
	delete(o.answers, "GET /v2/projects")
	delete(o.answers, "GET /v1/mods/search")
	if call(t, api, "GET", "search?type=mod", "", 200, &got); len(got.Items) != 2 {
		t.Errorf("got %q", got.names())
	}
}

// The next page goes on where the one before ended, instead of beginning with each site's best again.
func TestSortedPagesGoOn(t *testing.T) {
	list := func(source string, from, count, step int) (out []content) {
		for i := range count {
			id := strconv.Itoa(i)
			out = append(out, content{Title: source + id, Downloads: int64(from - i*step), Marks: []string{source + id}, Sources: []at{{source, id}}, seat: i})
		}
		return out
	}
	many, few := list("modrinth", 1000, 60, 1), list("curseforge", 990, 60, 20)
	few[1].Marks = many[40].Marks // one project, of which Modrinth counts fewer
	var all []int64
	var after [2]int
	for range 3 {
		window := func(l []content, from int) []content {
			part := slices.Clone(l[min(from, len(l)):min(from+contentWindow, len(l))])
			for i := range part {
				part[i].seat = i
			}
			return part
		}
		a, b := window(many, after[0]), window(few, after[1])
		got, used := sorted("downloads", [][]content{a, b}, []bool{after[0]+contentWindow >= 60, after[1]+contentWindow >= 60})
		if len(got) != contentPage {
			t.Fatalf("%d results", len(got))
		}
		after[0], after[1] = after[0]+used[0], after[1]+used[1]
		for _, c := range got {
			all = append(all, c.Downloads)
		}
	}
	if !slices.IsSortedFunc(all, func(a, b int64) int { return int(b - a) }) {
		t.Errorf("not in order: %v", all)
	}

	o := &outside{answers: map[string]string{
		"POST /indexes/projects/search": `{"hits":[],"estimatedTotalHits":0}`, "GET /v2/projects": `[]`,
		"GET /v2/search": `{"total_hits":70,"hits":[{"project_id":"a","slug":"a","title":"A","project_type":"mod","downloads":9},{"project_id":"b","slug":"b","title":"B","project_type":"mod","downloads":8}]}`,
	}}
	api := contentAPI(t, o)
	var got struct {
		cards
		Next string
	}
	call(t, api, "GET", "search?type=mod&sort=downloads&after=0.10.0", "", 200, &got)
	if !strings.Contains(strings.Join(o.asked, " "), "offset=10") || got.Next != "0.60.0" || !got.More {
		t.Errorf("asked %v, next %q, more %v", o.asked, got.Next, got.More)
	}
	for _, bad := range []string{"after=1.2", "after=-1.0.0", "after=0.0.10001", "after=a.b.c"} {
		call(t, api, "GET", "search?type=mod&sort=downloads&"+bad, "", 422, nil)
	}
}

func TestContentOfCurseforge(t *testing.T) {
	file := func(id, kind, url, more string) string {
		return `{"id":` + id + `,"modId":39,"isAvailable":true,"fileStatus":4,"releaseType":` + kind + `,"displayName":"V` + id + `","fileName":"a.jar","downloadUrl":` + url +
			`,"fileDate":"2026-01-0` + id + `T00:00:00Z","fileLength":7,"hashes":[{"value":"AB","algo":1},{"value":"cd","algo":2}],
			"gameVersions":["Client","1.21.1","NeoForge","Java 21"],"dependencies":[{"modId":5,"relationType":3},{"modId":6,"relationType":4}]` + more + `}`
	}
	o := &outside{answers: map[string]string{
		"GET /v1/mods/39": `{"data":{"id":39,"gameId":432,"classId":6,"name":"Sodium","slug":"sodium","links":{"issuesUrl":"https://example.org/i"},"authors":[{"name":"Ann"}],
			"categories":[{"id":6814,"name":"Performance"},{"id":425,"name":"Miscellaneous"}],"screenshots":[{"title":"Hills","url":"https://media.forgecdn.net/a.png"}],"dateCreated":"2020-01-01T00:00:00Z","licenseType":"MIT License"}}`,
		"GET /v1/mods/39/description": `{"data":"<p>Fast</p>"}`,
		"GET /v1/mods/40":             `{"data":{"id":40,"gameId":1,"name":"Of another game"}}`,
		"GET /v1/mods/39/files": `{"pagination":{"totalCount":3},"data":[` + file("1", "1", `"https://edge.forgecdn.net/1"`, "") + "," +
			file("3", "2", "null", "") + "," + file("4", "1", "null", `,"isServerPack":true`) + `]}`,
		"POST /v1/mods/files":       `{"data":[` + file("1", "1", "null", "") + `]}`,
		"POST /v2/version_files":    `{}`,
		"POST /v1/fingerprints/432": `{"data":{"exactMatches":[{"id":39,"file":` + file("1", "1", "null", `,"fileFingerprint":4000000000`) + `}]}}`,
		"POST /v1/mods": `{"data":[{"id":39,"classId":6,"latestFilesIndexes":[
			{"gameVersion":"1.21.1","fileId":9,"releaseType":2,"modLoader":4},{"gameVersion":"1.21.1","fileId":1,"releaseType":1,"modLoader":4},
			{"gameVersion":"1.21.1","fileId":8,"releaseType":1,"modLoader":6},{"gameVersion":"1.20","fileId":7,"releaseType":1,"modLoader":4}]}]}`,
	}}
	api := contentAPI(t, o)
	var p content
	if call(t, api, "GET", "curseforge/projects/39", "", 200, &p); p.Body != "<p>Fast</p>" || p.Type != "mod" ||
		!slices.Equal(p.Categories, []string{"optimization"}) || !slices.Equal(p.Authors, []string{"Ann"}) || p.Links["issues"] == "" || p.License != "MIT License" ||
		len(p.Gallery) != 1 || p.Gallery[0].Title != "Hills" || p.PublishedAt == nil {
		t.Errorf("project = %+v", p)
	}
	call(t, api, "GET", "curseforge/projects/40", "", 404, nil)
	for _, bad := range []string{"..%2Fgames", "0", "39x", "39%3Fa"} {
		call(t, api, "GET", "curseforge/projects/"+bad, "", 404, nil)
	}
	// It is asked by its own sum, which comes with the hash that everything else uses.
	asked, other := strings.Repeat("a", 128), strings.Repeat("b", 128)
	var files struct{ Items []known }
	call(t, api, "POST", "lookup", `{"sha512s":["`+asked+`","`+other+`"],"fingerprints":{"`+asked+`":4000000000,"`+other+`":5}}`, 200, &files)
	if len(files.Items) != 1 || files.Items[0].Source != "curseforge" || files.Items[0].SHA512 != asked || files.Items[0].Project.ID != "39" || files.Items[0].Version.ID != "1" {
		t.Errorf("lookup = %+v", files.Items)
	}
	var list struct{ Items []contentVersion }
	call(t, api, "GET", "curseforge/projects/39/versions?game_version=1.21.1", "", 200, &list)
	if len(list.Items) != 2 || list.Items[0].ID != "3" || list.Items[0].Channel != "beta" || list.Items[0].Files[0].URL != "" {
		t.Fatalf("versions = %+v", list.Items)
	}
	v := list.Items[1]
	if !slices.Equal(v.GameVersions, []string{"1.21.1"}) || !slices.Equal(v.Loaders, []string{"neoforge"}) || v.Files[0].SHA1 != "ab" ||
		len(v.Dependencies) != 1 || v.Dependencies[0].Kind != "required" || v.Dependencies[0].ProjectID != "5" {
		t.Errorf("version = %+v", v)
	}
	var one contentVersion
	if call(t, api, "GET", "curseforge/versions/1", "", 200, &one); one.ProjectID != "39" {
		t.Errorf("version = %+v", one)
	}

	sum := strings.Repeat("a", 128)
	var found struct{ Items []newer }
	call(t, api, "POST", "updates", `{"game_version":"1.21.1","loaders":["quilt","fabric"],"items":[{"source":"curseforge","type":"mod","project_id":"39","sha512":"`+sum+`"}]}`, 200, &found)
	if len(found.Items) != 1 || found.Items[0].Source != "curseforge" || found.Items[0].Version.ID != "1" {
		t.Errorf("updates = %+v", found.Items)
	}
	if last := o.bodies[len(o.bodies)-1]; last != `{"fileIds":[1]}` {
		t.Errorf("asked for %s, want the finished one for Fabric", last)
	}
	call(t, api, "POST", "updates", `{"game_version":"1.21.1","items":[{"source":"curseforge","type":"mod","project_id":"../x","sha512":"`+sum+`"}]}`, 422, nil)
	call(t, api, "GET", "curseforge/projects/41", "", 502, nil)
}

func TestContentOfModrinth(t *testing.T) {
	sum := strings.Repeat("b", 128)
	version := `{"id":"v1","project_id":"p1","version_number":"1","version_type":"release","date_published":"2026-01-01T00:00:00Z","game_versions":["1.21.1"],
		"loaders":["fabric"],"dependencies":[{"project_id":"lib","dependency_type":"required"},{"file_name":"x.jar","dependency_type":"embedded"}],
		"files":[{"url":"https://cdn.modrinth.com/a.jar","filename":"a.jar","primary":true,"size":3,"hashes":{"sha512":"` + sum + `"}}]}`
	o := &outside{answers: map[string]string{
		"GET /v2/project/p1": `{"id":"p1","slug":"p","title":"P","project_type":"mod","team":"t1","body":"Long","followers":7,
			"categories":["worldgen","decoration"],"client_side":"required","server_side":"unsupported","license":{"id":"MIT","name":"MIT License"},"issues_url":"https://example.org/i",
			"published":"2020-01-01T00:00:00Z","game_versions":["1.21.1"],"loaders":["fabric"],"gallery":[{"url":"https://cdn.modrinth.com/a_350.webp","raw_url":"https://cdn.modrinth.com/a.webp","title":"Hills"}]}`,
		"GET /v2/projects":              `[{"id":"p1","slug":"p","title":"P","project_type":"mod","team":"t1","body":"Long"}]`,
		"GET /v2/teams":                 `[[{"team_id":"t1","user":{"username":"Ann"}}]]`,
		"GET /v2/project/p1/version":    "[" + version + "]",
		"POST /v2/version_files":        `{"` + sum + `":` + version + `}`,
		"POST /v2/version_files/update": `{"` + sum + `":` + version + `}`,
	}}
	api := contentAPI(t, o)
	var p content
	if call(t, api, "GET", "modrinth/projects/p1", "", 200, &p); p.Body != "Long" || !slices.Equal(p.Marks, []string{"p/ann", "modrinth/p"}) ||
		!slices.Equal(p.Categories, []string{"world-generation", "building"}) || !slices.Equal(p.Authors, []string{"Ann"}) || p.Followers != 7 || p.Links["issues"] == "" ||
		p.License != "MIT License" || p.Client != "required" || p.Server != "unsupported" || !slices.Equal(p.GameVersions, []string{"1.21.1"}) ||
		len(p.Gallery) != 1 || p.Gallery[0].URL != "https://cdn.modrinth.com/a.webp" {
		t.Errorf("project = %+v", p)
	}
	var list struct{ Items []contentVersion }
	call(t, api, "GET", "modrinth/projects/p1/versions", "", 200, &list)
	if len(list.Items) != 1 || len(list.Items[0].Dependencies) != 1 || list.Items[0].Files[0].SHA512 != sum {
		t.Errorf("versions = %+v", list.Items)
	}
	var files struct{ Items []known }
	call(t, api, "POST", "lookup", `{"sha512s":["`+sum+`"]}`, 200, &files)
	if len(files.Items) != 1 || files.Items[0].Project.Title != "P" || files.Items[0].Version.ID != "v1" {
		t.Errorf("lookup = %+v", files.Items)
	}
	call(t, api, "POST", "lookup", `{"sha512s":["x"]}`, 422, nil)
	var found struct{ Items []newer }
	call(t, api, "POST", "updates", `{"game_version":"1.21.1","loaders":["fabric"],"items":[{"source":"modrinth","type":"mod","project_id":"p1","sha512":"`+sum+`"}]}`, 200, &found)
	if len(found.Items) != 1 || found.Items[0].ProjectID != "p1" {
		t.Errorf("updates = %+v", found.Items)
	}
	call(t, api, "GET", "modrinth/projects/..%2Fuser", "", 404, nil)
	call(t, api, "GET", "elsewhere/projects/p1", "", 404, nil)
}
