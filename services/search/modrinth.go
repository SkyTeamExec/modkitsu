package main

import (
	"cmp"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"time"
)

// modrinth reads the public API of Modrinth.
// shortcut: it allows 300 requests a minute for all of our users together, and a search is up to four; keep
// answers in Redis for a minute, or ask for a higher limit, once "content left out" shows status 429.
type modrinth struct{ client }

type modrinthProject struct {
	ID          string
	ProjectID   string `json:"project_id"` // in search results
	Slug, Title string
	Description string
	Body, Team  string
	Author      string // in search results
	Type        string `json:"project_type"`
	Icon        string `json:"icon_url"`
	Code        string `json:"source_url"`
	Downloads   int64
	Updated     time.Time
	Modified    time.Time `json:"date_modified"` // in search results
	Followers   int64
	Follows     int64 // in search results
	Categories  []string
	More        []string `json:"additional_categories"`
	Loaders     []string
	Games       []string `json:"game_versions"`
	Published   *time.Time
	License     license
	Client      string                 `json:"client_side"`
	Server      string                 `json:"server_side"`
	Issues      string                 `json:"issues_url"`
	Wiki        string                 `json:"wiki_url"`
	Discord     string                 `json:"discord_url"`
	Donations   []struct{ URL string } `json:"donation_urls"`
	Gallery     []shot
}

// shot is an object, but only its address in search results.
type shot struct {
	URL, Title, Description string
	Raw                     string `json:"raw_url"`
}

func (s *shot) UnmarshalJSON(raw []byte) error {
	if len(raw) > 0 && raw[0] == '"' {
		return json.Unmarshal(raw, &s.URL)
	}
	type whole shot
	return json.Unmarshal(raw, (*whole)(s))
}

// license is an object, but only its ID in search results.
type license struct{ ID, Name, URL string }

func (l *license) UnmarshalJSON(raw []byte) error {
	if len(raw) > 0 && raw[0] == '"' {
		return json.Unmarshal(raw, &l.ID)
	}
	type whole license
	return json.Unmarshal(raw, (*whole)(l))
}

// Our name of a category, where Modrinth has another one.
var modrinthCategories = map[string]string{"building": "decoration", "world-generation": "worldgen", "simple": "simplistic", "interface": "gui",
	"8x-or-lower": "8x-", "512x-or-higher": "512x+", "low-impact": "low", "medium-impact": "medium", "high-impact": "high"}

// In search results loaders are among the categories.
var modrinthLoaders = []string{"fabric", "neoforge", "forge", "quilt", "babric", "bta-babric", "java-agent", "legacy-fabric", "liteloader", "modloader",
	"nilloader", "ornithe", "rift", "iris", "optifine", "canvas", "vanilla", "minecraft", "datapack",
	"paper", "spigot", "bukkit", "folia", "purpur", "sponge", "bungeecord", "geyser", "velocity", "waterfall"}

// Those that servers and proxies run.
var modrinthServers = modrinthLoaders[slices.Index(modrinthLoaders, "paper"):]

// kind is what it is here: Modrinth calls plugins and data packs mods too.
func kind(theirs string, loaders []string) string {
	server := func(l string) bool { return slices.Contains(modrinthServers, l) }
	if theirs != "mod" || slices.ContainsFunc(loaders, func(l string) bool { return l != "datapack" && !server(l) }) {
		return theirs
	}
	if slices.ContainsFunc(loaders, server) {
		return "plugin"
	}
	if len(loaders) > 0 {
		return "datapack"
	}
	return theirs
}

// sorted takes the loaders out of the categories, which get our names.
func (p modrinthProject) sorted() (categories, loaders []string) {
	categories, loaders = []string{}, append([]string{}, p.Loaders...)
	for _, c := range append(slices.Clone(p.Categories), p.More...) {
		if slices.Contains(modrinthLoaders, c) && (p.Type != "shader" || c != "vanilla") {
			loaders = append(loaders, c)
			continue
		}
		for ours, theirs := range modrinthCategories {
			if c == theirs {
				c = ours
				break
			}
		}
		categories = append(categories, c)
	}
	return categories, slices.DeleteFunc(loaders, func(l string) bool { return l == "minecraft" })
}

type modrinthVersion struct {
	ID           string
	ProjectID    string    `json:"project_id"`
	Number       string    `json:"version_number"`
	Channel      string    `json:"version_type"`
	Published    time.Time `json:"date_published"`
	Changelog    string
	GameVersions []string `json:"game_versions"`
	Loaders      []string
	Dependencies []struct {
		ProjectID string  `json:"project_id"`
		VersionID *string `json:"version_id"`
		Kind      string  `json:"dependency_type"`
	}
	Files []struct {
		Hashes        struct{ SHA512, SHA1 string }
		URL, Filename string
		Primary       bool
		Size          int64
	}
}

// Starts with a letter or digit, so it cannot be "..".
var modrinthID = regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9!@$()`.+,\"'_-]{0,63}$")

func (modrinth) validID(id string) bool { return modrinthID.MatchString(id) }

func (p modrinthProject) content(authors []string) content {
	id := cmp.Or(p.ProjectID, p.ID)
	updated := p.Updated
	if updated.IsZero() {
		updated = p.Modified
	}
	if authors == nil {
		authors = []string{}
	}
	categories, loaders := p.sorted()
	donate := ""
	if len(p.Donations) > 0 {
		donate = p.Donations[0].URL
	}
	var gallery []picture
	for _, g := range p.Gallery {
		gallery = append(gallery, picture{cmp.Or(g.Raw, g.URL), g.Title, g.Description})
	}
	return content{ID: id, Slug: p.Slug, Type: kind(p.Type, loaders), Title: p.Title, Summary: p.Description, Icon: p.Icon, Downloads: p.Downloads,
		UpdatedAt: updated, Page: "https://modrinth.com/" + url.PathEscape(p.Type) + "/" + url.PathEscape(p.Slug), Body: p.Body,
		Authors: authors, Categories: categories, Loaders: loaders, Followers: cmp.Or(p.Followers, p.Follows), GameVersions: p.Games, PublishedAt: p.Published,
		License: cmp.Or(p.License.Name, p.License.ID), LicenseURL: p.License.URL, Client: p.Client, Server: p.Server, Gallery: gallery,
		Links: links("source", p.Code, "issues", p.Issues, "wiki", p.Wiki, "discord", p.Discord, "donate", donate),
		Marks: append(marks(p.Title, authors, p.Code), atModrinth(p.Slug)), Sources: []at{{"modrinth", id}}}
}

func (v modrinthVersion) version() contentVersion {
	out := contentVersion{ID: v.ID, ProjectID: v.ProjectID, Number: v.Number, Channel: v.Channel, Status: "published", PublishedAt: v.Published,
		Changelog: v.Changelog, GameVersions: v.GameVersions, Loaders: v.Loaders, Dependencies: []contentDependency{}, Files: []contentFile{}}
	for _, d := range v.Dependencies {
		if d.ProjectID != "" {
			out.Dependencies = append(out.Dependencies, contentDependency{d.ProjectID, d.VersionID, d.Kind})
		}
	}
	for _, f := range v.Files {
		out.Files = append(out.Files, contentFile{f.URL, f.Filename, f.Size, f.Hashes.SHA512, f.Hashes.SHA1, f.Primary})
	}
	return out
}

func (m modrinth) get(ctx context.Context, path string, query url.Values, out any) error {
	if len(query) > 0 {
		path += "?" + query.Encode()
	}
	return m.do(ctx, http.MethodGet, "/v2/"+path, nil, out)
}

// about are several projects by ID. The answer does not keep their order.
func (m modrinth) about(ctx context.Context, ids []string) ([]modrinthProject, error) {
	var out []modrinthProject
	err := m.get(ctx, "projects", url.Values{"ids": {asList(ids)}}, &out)
	return out, err
}

func prefixed(with string, names []string) []string {
	out := make([]string, len(names))
	for i, n := range names {
		out[i] = with + n
	}
	return out
}

func (m modrinth) search(ctx context.Context, w wish) ([]content, int, error) {
	facets := `[["project_type:` + w.kind + `"]`
	if w.kind == "" {
		facets = `[` + asList(prefixed("project_type:", types))
	}
	if w.game != "" {
		facets += `,["versions:` + w.game + `"]`
	}
	if len(w.loaders) > 0 {
		facets += "," + asList(prefixed("categories:", w.loaders))
	}
	for _, c := range w.categories {
		facets += "," + asList([]string{"categories:" + cmp.Or(modrinthCategories[c], c)})
	}
	var found struct {
		Hits  []modrinthProject
		Total int `json:"total_hits"`
	}
	err := m.get(ctx, "search", url.Values{"query": {w.q}, "limit": {strconv.Itoa(contentWindow)}, "index": {w.sort},
		"offset": {strconv.Itoa(w.offset)}, "facets": {facets + "]"}}, &found)
	if err != nil || len(found.Hits) == 0 {
		return nil, 0, err
	}
	// Results do not say where the code is, which often is the only thing two sites have in common.
	ids := make([]string, len(found.Hits))
	for i, h := range found.Hits {
		ids[i] = h.ProjectID
	}
	code := map[string]string{}
	about, err := m.about(ctx, ids)
	if err != nil {
		slog.WarnContext(ctx, "modrinth did not say where code is", "error", err)
	}
	for _, p := range about {
		code[p.ID] = p.Code
	}
	out := make([]content, len(found.Hits))
	for i, h := range found.Hits {
		h.Code = code[h.ProjectID]
		out[i] = h.content([]string{h.Author})
		// One that is several things is what was searched for.
		out[i].Type = cmp.Or(w.kind, out[i].Type)
		out[i].seat = i
	}
	return out, found.Total, nil
}

// contents adds who made them.
func (m modrinth) contents(ctx context.Context, projects []modrinthProject) []content {
	teams := make([]string, len(projects))
	for i, p := range projects {
		teams[i] = p.Team
	}
	var members [][]struct {
		Team string `json:"team_id"`
		User struct{ Username string }
	}
	if err := m.get(ctx, "teams", url.Values{"ids": {asList(teams)}}, &members); err != nil {
		slog.WarnContext(ctx, "modrinth did not say who made it", "error", err)
	}
	names := map[string][]string{}
	for _, team := range members {
		for _, one := range team {
			names[one.Team] = append(names[one.Team], one.User.Username)
		}
	}
	out := make([]content, len(projects))
	for i, p := range projects {
		out[i] = p.content(names[p.Team])
	}
	return out
}

func (m modrinth) project(ctx context.Context, id string) (content, error) {
	var p modrinthProject
	if err := m.get(ctx, "project/"+url.PathEscape(id), nil, &p); err != nil {
		return content{}, err
	}
	return m.contents(ctx, []modrinthProject{p})[0], nil
}

func (m modrinth) versions(ctx context.Context, id, game string) ([]contentVersion, error) {
	query := url.Values{}
	if game != "" {
		query.Set("game_versions", asList([]string{game}))
	}
	var all []modrinthVersion
	err := m.get(ctx, "project/"+url.PathEscape(id)+"/version", query, &all)
	out := make([]contentVersion, len(all))
	for i, v := range all {
		out[i] = v.version()
	}
	return out, err
}

func (m modrinth) version(ctx context.Context, id string) (contentVersion, error) {
	var v modrinthVersion
	err := m.get(ctx, "version/"+url.PathEscape(id), nil, &v)
	return v.version(), err
}

func (m modrinth) updates(ctx context.Context, items []held, game string, loaders []string) ([]newer, error) {
	sums, project := map[string][]string{}, map[string]string{}
	for _, h := range items {
		sums[h.Type] = append(sums[h.Type], h.SHA512)
		project[h.SHA512] = h.ProjectID
	}
	var out []newer
	for kind, some := range sums {
		ask := map[string]any{"hashes": some, "algorithm": "sha512", "game_versions": []string{game}}
		if kind == "mod" { // other things are not bound to a loader
			ask["loaders"] = loaders
		}
		var found map[string]modrinthVersion
		if err := m.do(ctx, http.MethodPost, "/v2/version_files/update", ask, &found); err != nil {
			return nil, err
		}
		for sum, v := range found {
			if project[sum] == v.ProjectID {
				out = append(out, newer{ProjectID: v.ProjectID, Version: v.version()})
			}
		}
	}
	return out, nil
}

// known is what a file is.
type known struct {
	Source  string         `json:"source"`
	SHA512  string         `json:"sha512"`
	Project content        `json:"project"`
	Version contentVersion `json:"version"`
}

func (m modrinth) lookup(ctx context.Context, sums []string) ([]known, error) {
	var found map[string]modrinthVersion
	if err := m.do(ctx, http.MethodPost, "/v2/version_files", map[string]any{"hashes": sums, "algorithm": "sha512"}, &found); err != nil || len(found) == 0 {
		return nil, err
	}
	var ids []string
	for _, v := range found {
		ids = append(ids, v.ProjectID)
	}
	about, err := m.about(ctx, ids)
	if err != nil {
		return nil, err
	}
	projects := map[string]content{}
	for _, p := range m.contents(ctx, about) {
		p.Body = ""
		projects[p.ID] = p
	}
	var out []known
	for sum, v := range found {
		if p, ok := projects[v.ProjectID]; ok {
			out = append(out, known{SHA512: sum, Project: p, Version: v.version()})
		}
	}
	return out, nil
}
