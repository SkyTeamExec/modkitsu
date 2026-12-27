package main

import (
	"cmp"
	"context"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// curseforge reads the API of CurseForge (https://docs.curseforge.com/rest-api/). Its terms forbid
// giving the key to others, so the launcher asks us, and keeping what it answers, so nothing is.
type curseforge struct{ client }

const (
	curseMinecraft = 432 // the game
	curseApproved  = 4
	cursePage      = 50
	curseMost      = 500 // versions of a project
)

var (
	curseID      = regexp.MustCompile(`^[1-9][0-9]{0,9}$`)
	curseClasses = map[string]int{"mod": 6, "resourcepack": 12, "shader": 6552}
	curseLoaders = map[string]int{"forge": 1, "fabric": 4, "quilt": 5, "neoforge": 6}
	// Popularity stands in for relevance, which it does not offer.
	curseSorts    = map[string]string{"relevance": "2", "updated": "3", "downloads": "6"}
	curseChannels = map[int]string{1: "release", 2: "beta", 3: "alpha"}
	curseNeeds    = map[int]string{1: "embedded", 2: "optional", 3: "required", 5: "incompatible", 6: "embedded"}
)

type curseMod struct {
	ID, GameID, ClassID int
	Name, Slug, Summary string
	Links               struct{ WebsiteURL, SourceURL string }
	Logo                *struct{ ThumbnailURL string }
	Authors             []struct{ Name string }
	DownloadCount       float64 // it writes large ones as 1.2e+08
	DateModified        time.Time
	LatestFilesIndexes  []struct {
		GameVersion         string
		FileID, ReleaseType int
		ModLoader           int
	}
}

type curseFile struct {
	ID, ModID, ReleaseType, FileStatus int
	IsAvailable                        bool
	IsServerPack                       *bool
	DisplayName, FileName, DownloadURL string
	FileDate                           time.Time
	FileLength                         int64
	Hashes                             []struct {
		Value string
		Algo  int
	}
	GameVersions []string
	Dependencies []struct{ ModID, RelationType int }
}

func (curseforge) validID(id string) bool { return curseID.MatchString(id) }

func (m curseMod) content() content {
	kind := ""
	for name, class := range curseClasses {
		if class == m.ClassID {
			kind = name
		}
	}
	authors := make([]string, len(m.Authors))
	for i, a := range m.Authors {
		authors[i] = a.Name
	}
	id := strconv.Itoa(m.ID)
	out := content{ID: id, Slug: m.Slug, Type: kind, Title: m.Name, Summary: m.Summary, Downloads: int64(m.DownloadCount),
		UpdatedAt: m.DateModified, Page: m.Links.WebsiteURL, Marks: marks(m.Name, authors, m.Links.SourceURL), Sources: []at{{"curseforge", id}}}
	if m.Logo != nil {
		out.Icon = m.Logo.ThumbnailURL
	}
	return out
}

// version is false for files that are not for players, or not any more.
func (f curseFile) version() (contentVersion, bool) {
	out := contentVersion{ID: strconv.Itoa(f.ID), ProjectID: strconv.Itoa(f.ModID), Number: f.DisplayName, Channel: cmp.Or(curseChannels[f.ReleaseType], "alpha"),
		Status: "published", PublishedAt: f.FileDate, GameVersions: []string{}, Loaders: []string{}, Dependencies: []contentDependency{}}
	// One list holds versions of the game, loaders, sides and versions of Java.
	for _, v := range f.GameVersions {
		if name := strings.ToLower(v); curseLoaders[name] != 0 {
			out.Loaders = append(out.Loaders, name)
		} else if v != "" && v[0] >= '0' && v[0] <= '9' {
			out.GameVersions = append(out.GameVersions, v)
		}
	}
	for _, d := range f.Dependencies {
		if kind := curseNeeds[d.RelationType]; kind != "" {
			out.Dependencies = append(out.Dependencies, contentDependency{ProjectID: strconv.Itoa(d.ModID), Kind: kind})
		}
	}
	file := contentFile{URL: f.DownloadURL, Filename: f.FileName, Size: f.FileLength, Primary: true}
	for _, h := range f.Hashes {
		if h.Algo == 1 {
			file.SHA1 = strings.ToLower(h.Value)
		}
	}
	out.Files = []contentFile{file}
	return out, f.IsAvailable && f.FileStatus == curseApproved && (f.IsServerPack == nil || !*f.IsServerPack)
}

func (c curseforge) mod(ctx context.Context, id string) (curseMod, error) {
	var out struct{ Data curseMod }
	err := c.do(ctx, http.MethodGet, "/v1/mods/"+id, nil, &out)
	if err == nil && out.Data.GameID != curseMinecraft {
		err = &statusError{status: http.StatusNotFound}
	}
	return out.Data, err
}

func (c curseforge) search(ctx context.Context, w wish) ([]content, int, error) {
	class := curseClasses[w.kind]
	if class == 0 {
		return nil, 0, nil // its modpacks have a form of their own
	}
	query := url.Values{"gameId": {strconv.Itoa(curseMinecraft)}, "classId": {strconv.Itoa(class)}, "sortField": {curseSorts[w.sort]}, "sortOrder": {"desc"},
		"pageSize": {strconv.Itoa(contentWindow)}, "index": {strconv.Itoa((w.page - 1) * contentPage)}}
	if w.q != "" {
		query.Set("searchFilter", w.q)
	}
	if w.game != "" {
		query.Set("gameVersion", w.game)
		// It takes a loader only together with a version.
		if len(w.loaders) > 0 && curseLoaders[w.loaders[0]] != 0 {
			query.Set("modLoaderType", strconv.Itoa(curseLoaders[w.loaders[0]]))
		}
	}
	var found struct {
		Data       []curseMod
		Pagination struct{ TotalCount int }
	}
	if err := c.do(ctx, http.MethodGet, "/v1/mods/search?"+query.Encode(), nil, &found); err != nil {
		return nil, 0, err
	}
	out := make([]content, len(found.Data))
	for i, m := range found.Data {
		out[i] = m.content()
	}
	return out, found.Pagination.TotalCount, nil
}

func (c curseforge) project(ctx context.Context, id string) (content, error) {
	var about struct{ Data string }
	var wg sync.WaitGroup
	// It is worth showing without this too.
	wg.Go(func() { _ = c.do(ctx, http.MethodGet, "/v1/mods/"+id+"/description", nil, &about) })
	m, err := c.mod(ctx, id)
	wg.Wait()
	out := m.content()
	out.Body = about.Data
	return out, err
}

func (c curseforge) versions(ctx context.Context, id, game string) ([]contentVersion, error) {
	ask := func(index int) ([]curseFile, int, error) {
		query := url.Values{"pageSize": {strconv.Itoa(cursePage)}, "index": {strconv.Itoa(index)}}
		if game != "" {
			query.Set("gameVersion", game)
		}
		var found struct {
			Data       []curseFile
			Pagination struct{ TotalCount int }
		}
		err := c.do(ctx, http.MethodGet, "/v1/mods/"+id+"/files?"+query.Encode(), nil, &found)
		return found.Data, found.Pagination.TotalCount, err
	}
	all, total, err := ask(0)
	if err != nil {
		return nil, err
	}
	var wg sync.WaitGroup
	rest := make([][]curseFile, (min(total, curseMost)+cursePage-1)/cursePage)
	errs := make([]error, len(rest))
	for i := 1; i < len(rest); i++ {
		wg.Go(func() { rest[i], _, errs[i] = ask(i * cursePage) })
	}
	wg.Wait()
	for i := range rest {
		if errs[i] != nil {
			return nil, errs[i]
		}
		all = append(all, rest[i]...)
	}
	out := []contentVersion{}
	for _, f := range all {
		if v, ok := f.version(); ok {
			out = append(out, v)
		}
	}
	slices.SortStableFunc(out, func(a, b contentVersion) int { return b.PublishedAt.Compare(a.PublishedAt) })
	return out, nil
}

func (c curseforge) files(ctx context.Context, ids []int) ([]curseFile, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var out struct{ Data []curseFile }
	err := c.do(ctx, http.MethodPost, "/v1/mods/files", map[string]any{"fileIds": ids}, &out)
	return out.Data, err
}

func (c curseforge) version(ctx context.Context, id string) (contentVersion, error) {
	n, _ := strconv.Atoi(id) // validID saw it
	found, err := c.files(ctx, []int{n})
	if err != nil {
		return contentVersion{}, err
	}
	for _, f := range found {
		if v, ok := f.version(); ok {
			return v, nil
		}
	}
	return contentVersion{}, &statusError{status: http.StatusNotFound}
}

// newest is the file for a version of the game and, for mods, a loader: a finished one before a beta, and
// one for the loader itself before one it can also run. 0 if there is none.
func (m curseMod) newest(game string, loaders []string) int {
	best, least := 0, []int{}
	for _, f := range m.LatestFilesIndexes {
		loader := 0
		if m.ClassID == curseClasses["mod"] {
			// Files older than the other loaders name none.
			is := cmp.Or(f.ModLoader, curseLoaders["forge"])
			loader = slices.IndexFunc(loaders, func(l string) bool { return curseLoaders[l] == is })
		}
		if f.GameVersion != game || loader < 0 {
			continue
		}
		if rank := []int{min(f.ReleaseType, 2), loader, -f.FileID}; best == 0 || slices.Compare(rank, least) < 0 {
			best, least = f.FileID, rank
		}
	}
	return best
}

func (c curseforge) updates(ctx context.Context, items []held, game string, loaders []string) ([]newer, error) {
	ids := make([]int, len(items))
	for i, h := range items {
		ids[i], _ = strconv.Atoi(h.ProjectID)
	}
	var mods struct{ Data []curseMod }
	if err := c.do(ctx, http.MethodPost, "/v1/mods", map[string]any{"modIds": ids}, &mods); err != nil {
		return nil, err
	}
	var wanted []int
	for _, m := range mods.Data {
		if id := m.newest(game, loaders); id != 0 {
			wanted = append(wanted, id)
		}
	}
	files, err := c.files(ctx, wanted)
	var out []newer
	for _, f := range files {
		if v, ok := f.version(); ok {
			out = append(out, newer{ProjectID: v.ProjectID, Version: v})
		}
	}
	return out, err
}
