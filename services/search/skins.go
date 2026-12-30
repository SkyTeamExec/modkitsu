package main

// Skins that people made public at MineSkin. Theirs is the list, Mojang holds the pictures; both are
// asked from here, as the key stays on the server and a browser may not read the pictures of Mojang.

import (
	"bytes"
	"context"
	"image/png"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/UnknowUser0/modkitsu/platform/httpx"
)

var (
	textureHash = regexp.MustCompile(`^[0-9a-f]{1,64}$`)
	skinCursor  = regexp.MustCompile(`^([0-9a-f]{32})?$`)
)

type publicSkin struct {
	Name string `json:"name"`
	PNG  []byte `json:"png"`
}

type skinPage struct {
	Items []publicSkin `json:"items"`
	Next  string       `json:"next"`
	until time.Time
}

type gallery struct {
	list     client
	textures string
	mu       sync.Mutex
	seen     map[string]skinPage
}

func newGallery(list, textures, key string) *gallery {
	c := client{base: list}
	if key != "" {
		c.key, c.keyHeader = "Bearer "+key, "Authorization"
	}
	return &gallery{list: c, textures: textures, seen: map[string]skinPage{}}
}

func (a *api) publicSkins(w http.ResponseWriter, r *http.Request) error {
	q, after := strings.TrimSpace(r.URL.Query().Get("q")), r.URL.Query().Get("after")
	if utf8.RuneCountInString(q) > 32 {
		return httpx.Invalid("invalid_query", "q has at most 32 characters")
	}
	if !skinCursor.MatchString(after) {
		return httpx.Invalid("invalid_cursor", "after is the next of the page before")
	}
	page, err := a.gallery.page(r.Context(), q, after)
	if err != nil {
		return told(r, "mineskin", err)
	}
	w.Header().Set("Cache-Control", "public, max-age=3600")
	httpx.WriteJSON(w, http.StatusOK, page)
	return nil
}

// page is kept for an hour, so that MineSkin is not asked the same again.
// ponytail: in memory, one instance's own; Redis if there are ever many.
func (g *gallery) page(ctx context.Context, q, after string) (skinPage, error) {
	ask := url.Values{"size": {"32"}}
	if q != "" {
		ask.Set("filter", q)
	}
	if after != "" {
		ask.Set("after", after)
	}
	key := ask.Encode()
	g.mu.Lock()
	kept, ok := g.seen[key]
	g.mu.Unlock()
	if ok && time.Now().Before(kept.until) {
		return kept, nil
	}
	var found struct {
		Skins      []struct{ Name, Texture string }
		Pagination struct{ Next struct{ After string } }
	}
	if err := g.list.do(ctx, http.MethodGet, "/v2/skins?"+key, nil, &found); err != nil {
		return skinPage{}, err
	}
	// Their filter also answers with what has nothing to do with the word, and many have no name.
	var wanted []publicSkin
	var hashes []string
	had := map[string]bool{}
	for _, s := range found.Skins {
		if s.Name == "" || had[s.Texture] || !textureHash.MatchString(s.Texture) ||
			!strings.Contains(strings.ToLower(s.Name), strings.ToLower(q)) {
			continue
		}
		had[s.Texture] = true
		wanted, hashes = append(wanted, publicSkin{Name: s.Name}), append(hashes, s.Texture)
	}
	var wg sync.WaitGroup
	for i := range wanted {
		wg.Go(func() { wanted[i].PNG = g.picture(ctx, hashes[i]) })
	}
	wg.Wait()
	page := skinPage{Items: []publicSkin{}, Next: found.Pagination.Next.After, until: time.Now().Add(time.Hour)}
	all := true
	for _, s := range wanted {
		if s.PNG != nil {
			page.Items = append(page.Items, s)
		} else {
			all = false
		}
	}
	// What did not arrive may arrive next time.
	if all || len(page.Items) > 0 {
		g.mu.Lock()
		if len(g.seen) >= 200 {
			clear(g.seen)
		}
		g.seen[key] = page
		g.mu.Unlock()
	}
	return page, nil
}

// picture is a skin of Mojang, or nothing if it is something else or does not come.
func (g *gallery) picture(ctx context.Context, hash string) []byte {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, g.textures+"/texture/"+hash, nil)
	if err != nil {
		return nil
	}
	req.Header.Set("User-Agent", "ModKitsu")
	res, err := httpClient.Do(req)
	if err != nil {
		return nil
	}
	defer func() { _ = res.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 64<<10))
	if err != nil || res.StatusCode != http.StatusOK {
		return nil
	}
	c, err := png.DecodeConfig(bytes.NewReader(raw))
	if err != nil || c.Width != 64 || (c.Height != 64 && c.Height != 32) {
		return nil
	}
	return raw
}
