package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// clickhouse speaks the HTTP interface of a ClickHouse server.
type clickhouse struct{ url, user, password, database string }

var clickhouseHTTP = &http.Client{
	Timeout: time.Minute,
	// The password must not follow a redirect elsewhere.
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// do runs one statement. body, if any, is its data; params fill {name:Type}.
func (c clickhouse) do(ctx context.Context, query string, params map[string]string, body []byte) ([]byte, error) {
	q := url.Values{"database": {c.database}, "async_insert": {"0"}}
	for k, v := range params {
		q.Set("param_"+k, v)
	}
	if body == nil {
		body = []byte(query)
	} else {
		q.Set("query", query)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url+"/?"+q.Encode(), bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-ClickHouse-User", c.user)
	req.Header.Set("X-ClickHouse-Key", c.password)
	res, err := clickhouseHTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("clickhouse: %w", err)
	}
	defer func() { _ = res.Body.Close() }()
	// ponytail: 64 MiB of answer, hundreds of thousands of projects a day.
	out, err := io.ReadAll(io.LimitReader(res.Body, 64<<20))
	if err != nil {
		return nil, fmt.Errorf("clickhouse: %w", err)
	}
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("clickhouse: %d %.300s", res.StatusCode, out)
	}
	return out, nil
}

// schema creates the raw event tables. The same event written twice has the
// same sorting key, and merges drop the copy; queries count distinct anyway.
func (c clickhouse) schema(ctx context.Context) error {
	for table, extra := range map[string]string{"download_events": "version_id UUID,", "view_events": ""} {
		if _, err := c.do(ctx, `CREATE TABLE IF NOT EXISTS `+table+` (
			event_id UUID, occurred_at DateTime64(3, 'UTC'), project_id UUID, `+extra+`
			country LowCardinality(String), source LowCardinality(String), visitor_hash String)
			ENGINE = ReplacingMergeTree PARTITION BY toYYYYMM(occurred_at)
			ORDER BY (project_id, occurred_at, event_id)
			TTL toDateTime(occurred_at) + INTERVAL 13 MONTH`, nil, nil); err != nil {
			return err
		}
	}
	return nil
}

const clickhouseTime = "2006-01-02 15:04:05.000"

// insert writes rows, one JSON object a line.
func (c clickhouse) insert(ctx context.Context, table string, rows []map[string]any) error {
	var body strings.Builder
	enc := json.NewEncoder(&body)
	for _, row := range rows {
		if err := enc.Encode(row); err != nil {
			return err
		}
	}
	_, err := c.do(ctx, "INSERT INTO "+table+" FORMAT JSONEachRow", nil, []byte(body.String()))
	return err
}

// counts returns, by project, how many different (thing, visitor) pairs the
// table saw in [from, to). A visitor with more than most things in that time is
// a crawler and counts for nothing.
func (c clickhouse) counts(ctx context.Context, table, thing string, most int, from, to time.Time) (map[string]int64, error) {
	within := " FROM " + table + " WHERE occurred_at >= {from:DateTime64(3, 'UTC')} AND occurred_at < {to:DateTime64(3, 'UTC')}"
	out, err := c.do(ctx, `SELECT toString(project_id) AS project, toUInt32(count()) AS n FROM (
		SELECT DISTINCT project_id, `+thing+`, visitor_hash`+within+` AND visitor_hash NOT IN (
			SELECT visitor_hash`+within+` GROUP BY visitor_hash HAVING uniqExact(`+thing+`) > {most:UInt32}))
		GROUP BY project_id FORMAT JSONEachRow`,
		map[string]string{"from": from.UTC().Format(clickhouseTime), "to": to.UTC().Format(clickhouseTime), "most": fmt.Sprint(most)}, nil)
	if err != nil {
		return nil, err
	}
	counts := map[string]int64{}
	for dec := json.NewDecoder(bytes.NewReader(out)); dec.More(); {
		var row struct {
			Project string `json:"project"`
			N       int64  `json:"n"`
		}
		if err := dec.Decode(&row); err != nil {
			return nil, fmt.Errorf("clickhouse: %w", err)
		}
		counts[row.Project] = row.N
	}
	return counts, nil
}
