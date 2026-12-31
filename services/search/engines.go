// Plain HTTP clients for the three engines.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
)

const (
	dimensions = 384        // of multilingual-e5-small
	liveIndex  = "projects" // a Meilisearch index, and a Qdrant alias
)

var httpClient = &http.Client{Transport: otelhttp.NewTransport(http.DefaultTransport), Timeout: 10 * time.Second}

type client struct {
	base, key string
	keyHeader string // for sites that want the key in another header
}

// statusError is an answer that is not 2xx. Code is Meilisearch's error code.
type statusError struct {
	status     int
	code, body string
}

func (e *statusError) Error() string { return fmt.Sprintf("status %d: %s", e.status, e.body) }

func hasStatus(err error, status int) bool {
	e, ok := errors.AsType[*statusError](err)
	return ok && e.status == status
}

func hasCode(err error, code string) bool {
	e, ok := errors.AsType[*statusError](err)
	return ok && e.code == code
}

// do sends in as JSON, if not nil, and decodes the answer into out, if not nil.
func (c client) do(ctx context.Context, method, path string, in, out any) error {
	var body io.Reader
	if in != nil {
		raw, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "ModKitsu") // Modrinth blocks clients without a name
	if c.keyHeader != "" {
		req.Header.Set(c.keyHeader, c.key)
	} else if c.key != "" {
		req.Header.Set("Authorization", "Bearer "+c.key) // Meilisearch, embedding
		req.Header.Set("api-key", c.key)                 // Qdrant
	}
	res, err := httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("%s %s: %w", method, path, err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode >= 300 {
		raw, _ := io.ReadAll(io.LimitReader(res.Body, 4<<10))
		var e struct {
			Code string `json:"code"`
		}
		_ = json.Unmarshal(raw, &e)
		return fmt.Errorf("%s %s: %w", method, path, &statusError{res.StatusCode, e.Code, string(raw)})
	}
	if out == nil {
		_, _ = io.Copy(io.Discard, res.Body)
		return nil
	}
	return json.NewDecoder(io.LimitReader(res.Body, 64<<20)).Decode(out)
}

// document is a project as Meilisearch keeps it.
type document struct {
	ID           string   `json:"id"`
	Slug         string   `json:"slug"`
	Type         string   `json:"type"`
	Title        string   `json:"title"`
	Summary      string   `json:"summary"`
	Body         string   `json:"body,omitempty"`
	Icon         string   `json:"icon"`
	Downloads    int64    `json:"downloads"`
	UpdatedAt    int64    `json:"updated_at"`
	GameVersions []string `json:"game_versions"`
	Loaders      []string `json:"loaders"`
	Sides        []string `json:"sides"`
	Categories   []string `json:"categories"`
	Compat       []string `json:"compat,omitempty"`
	DependsOn    []string `json:"depends_on,omitempty"`
}

// condition is one filter, applied the same way by both engines.
// A project meets it with any one of the values, or, if not is set, with none of them.
type condition struct {
	field  string
	values []string
	not    bool
}

type meili struct{ client }

// task waits for the asynchronous work a write only enqueues.
func (m meili) task(ctx context.Context, method, path string, in any) error {
	var t struct {
		ID int64 `json:"taskUid"`
	}
	if err := m.do(ctx, method, path, in, &t); err != nil {
		return err
	}
	for {
		var s struct {
			Status string `json:"status"`
			Error  struct {
				Code    string `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := m.do(ctx, http.MethodGet, "/tasks/"+strconv.FormatInt(t.ID, 10), nil, &s); err != nil {
			return err
		}
		switch s.Status {
		case "succeeded":
			return nil
		case "failed", "canceled":
			return fmt.Errorf("%s %s: %w", method, path, &statusError{http.StatusOK, s.Error.Code, s.Error.Message})
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(20 * time.Millisecond):
		}
	}
}

// create makes an index with its settings; an existing one only gets the settings.
func (m meili) create(ctx context.Context, index string) error {
	err := m.task(ctx, http.MethodPost, "/indexes", map[string]string{"uid": index, "primaryKey": "id"})
	if err != nil && !hasCode(err, "index_already_exists") {
		return err
	}
	return m.task(ctx, http.MethodPatch, "/indexes/"+index+"/settings", map[string]any{
		"searchableAttributes": []string{"title", "slug", "summary", "body"},
		"filterableAttributes": []string{"id", "slug", "type", "game_versions", "loaders", "sides", "categories", "compat", "depends_on", "downloads", "updated_at"},
		"sortableAttributes":   []string{"downloads", "updated_at"},
		// "sort" first, so that an asked for order is exact; without one it does nothing.
		"rankingRules": []string{"sort", "words", "typo", "proximity", "attribute", "exactness"},
		// Counts of a list are cut off here; there are more Minecraft versions than the 100 it begins with.
		"faceting": map[string]any{"maxValuesPerFacet": 1000},
	})
}

func (m meili) put(ctx context.Context, index string, d document) error {
	return m.task(ctx, http.MethodPost, "/indexes/"+index+"/documents", []document{d})
}

func (m meili) delete(ctx context.Context, index, id string) error {
	return m.task(ctx, http.MethodDelete, "/indexes/"+index+"/documents/"+id, nil)
}

func (m meili) exists(ctx context.Context, id string) (bool, error) {
	err := m.do(ctx, http.MethodGet, "/indexes/"+liveIndex+"/documents/"+id+"?fields=id", nil, nil)
	if hasStatus(err, http.StatusNotFound) {
		return false, nil
	}
	return err == nil, err
}

// meiliFilter joins the conditions. Values were validated by the handler.
func meiliFilter(conditions []condition) string {
	var parts []string
	for _, c := range conditions {
		op := " IN "
		if c.not {
			op = " NOT IN "
		}
		parts = append(parts, c.field+op+`["`+strings.Join(c.values, `","`)+`"]`)
	}
	return strings.Join(parts, " AND ")
}

// search queries the live index, which is empty until something was indexed.
func (m meili) search(ctx context.Context, q, filter string, sort []string, offset, limit int) (found []document, total int, err error) {
	var res struct {
		Hits  []document `json:"hits"`
		Total int        `json:"estimatedTotalHits"`
	}
	err = m.do(ctx, http.MethodPost, "/indexes/"+liveIndex+"/search", map[string]any{
		"q": q, "filter": filter, "sort": sort, "offset": offset, "limit": limit,
		"attributesToRetrieve": []string{"id", "slug", "type", "title", "summary", "icon", "downloads", "updated_at",
			"game_versions", "loaders", "sides", "categories"},
	}, &res)
	if hasCode(err, "index_not_found") {
		return nil, 0, nil
	}
	return res.Hits, res.Total, err
}

// count is a list of values to count among the projects that meet the conditions.
type count struct {
	conditions []condition
	field      string
}

// count says how many projects have each value, in the order of asked.
func (m meili) count(ctx context.Context, q string, asked []count) ([]map[string]int, error) {
	queries := make([]any, len(asked))
	for i, c := range asked {
		queries[i] = map[string]any{"indexUid": liveIndex, "q": q, "filter": meiliFilter(c.conditions), "facets": []string{c.field}, "limit": 0}
	}
	var res struct {
		Results []struct {
			Facets map[string]map[string]int `json:"facetDistribution"`
		} `json:"results"`
	}
	if err := m.do(ctx, http.MethodPost, "/multi-search", map[string]any{"queries": queries}, &res); err != nil {
		return nil, err
	}
	if len(res.Results) != len(asked) {
		return nil, errors.New("multi-search: an answer is missing")
	}
	out := make([]map[string]int, len(asked))
	for i, r := range res.Results {
		if out[i] = r.Facets[asked[i].field]; out[i] == nil {
			out[i] = map[string]int{}
		}
	}
	return out, nil
}

// byID returns the listed documents that exist and match, in the order of ids.
func (m meili) byID(ctx context.Context, ids []string, conditions []condition) ([]document, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	filter := `id IN ["` + strings.Join(ids, `","`) + `"]`
	if f := meiliFilter(conditions); f != "" {
		filter += " AND " + f
	}
	found, _, err := m.search(ctx, "", filter, nil, 0, len(ids))
	slices.SortFunc(found, func(a, b document) int { return slices.Index(ids, a.ID) - slices.Index(ids, b.ID) })
	return found, err
}

type qdrant struct{ client }

func (q qdrant) create(ctx context.Context, collection string) error {
	err := q.do(ctx, http.MethodPut, "/collections/"+collection,
		map[string]any{"vectors": map[string]any{"size": dimensions, "distance": "Cosine"}}, nil)
	if err != nil && !hasStatus(err, http.StatusConflict) {
		return err
	}
	for _, field := range []string{"type", "game_versions", "loaders", "sides", "categories", "compat", "depends_on"} {
		if err := q.do(ctx, http.MethodPut, "/collections/"+collection+"/index?wait=true",
			map[string]string{"field_name": field, "field_schema": "keyword"}, nil); err != nil {
			return err
		}
	}
	return nil
}

// live returns the collection behind the alias, or "".
func (q qdrant) live(ctx context.Context) (string, error) {
	var res struct {
		Result struct {
			Aliases []struct {
				Alias      string `json:"alias_name"`
				Collection string `json:"collection_name"`
			} `json:"aliases"`
		} `json:"result"`
	}
	if err := q.do(ctx, http.MethodGet, "/aliases", nil, &res); err != nil {
		return "", err
	}
	for _, a := range res.Result.Aliases {
		if a.Alias == liveIndex {
			return a.Collection, nil
		}
	}
	return "", nil
}

// point the alias at a collection, atomically replacing where it pointed.
func (q qdrant) alias(ctx context.Context, collection string, replace bool) error {
	var actions []any
	if replace {
		actions = append(actions, map[string]any{"delete_alias": map[string]string{"alias_name": liveIndex}})
	}
	actions = append(actions, map[string]any{"create_alias": map[string]string{"alias_name": liveIndex, "collection_name": collection}})
	return q.do(ctx, http.MethodPost, "/collections/aliases", map[string]any{"actions": actions}, nil)
}

func (q qdrant) drop(ctx context.Context, collection string) error {
	return q.do(ctx, http.MethodDelete, "/collections/"+collection, nil, nil)
}

func (q qdrant) put(ctx context.Context, collection string, d document, vector []float32) error {
	return q.do(ctx, http.MethodPut, "/collections/"+collection+"/points?wait=true", map[string]any{"points": []any{map[string]any{
		"id": d.ID, "vector": vector,
		"payload": map[string]any{"type": d.Type, "game_versions": d.GameVersions, "loaders": d.Loaders, "sides": d.Sides, "categories": d.Categories, "compat": d.Compat, "depends_on": d.DependsOn},
	}}}, nil)
}

func (q qdrant) delete(ctx context.Context, collection, id string) error {
	return q.do(ctx, http.MethodPost, "/collections/"+collection+"/points/delete?wait=true", map[string]any{"points": []string{id}}, nil)
}

// nearest returns ids close to query: a vector, or the id of an indexed project,
// which is then not among them.
func (q qdrant) nearest(ctx context.Context, query any, conditions []condition, limit int) ([]string, error) {
	must, not := []any{}, []any{}
	for _, c := range conditions {
		match := map[string]any{"key": c.field, "match": map[string][]string{"any": c.values}}
		if c.not {
			not = append(not, match)
		} else {
			must = append(must, match)
		}
	}
	var res struct {
		Result struct {
			Points []struct {
				ID string `json:"id"`
			} `json:"points"`
		} `json:"result"`
	}
	if err := q.do(ctx, http.MethodPost, "/collections/"+liveIndex+"/points/query",
		map[string]any{"query": query, "filter": map[string]any{"must": must, "must_not": not}, "limit": limit}, &res); err != nil {
		return nil, err
	}
	ids := make([]string, len(res.Result.Points))
	for i, p := range res.Result.Points {
		ids[i] = p.ID
	}
	return ids, nil
}

type embedder struct{ client }

// embed runs the model. e5 expects a "query: " or "passage: " prefix.
func (e embedder) embed(ctx context.Context, text string) ([]float32, error) {
	var out [][]float32
	if err := e.do(ctx, http.MethodPost, "/embed", map[string]any{"inputs": []string{text}, "truncate": true}, &out); err != nil {
		return nil, err
	}
	if len(out) != 1 || len(out[0]) != dimensions {
		return nil, fmt.Errorf("embedder: not one vector of %d", dimensions)
	}
	return out[0], nil
}
