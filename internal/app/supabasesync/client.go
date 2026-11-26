// Package supabasesync imports enriched leads from a workspace's Supabase table as contacts, on a schedule and on demand.
package supabasesync

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

// Config is the Supabase project the instance reads leads from; the key never leaves the backend.
type Config struct {
	URL        string
	ServiceKey string
}

// ConfigFromEnv reads SUPABASE_URL and SUPABASE_SERVICE_ROLE_KEY.
func ConfigFromEnv() Config {
	return Config{
		URL:        strings.TrimRight(strings.TrimSpace(os.Getenv("SUPABASE_URL")), "/"),
		ServiceKey: strings.TrimSpace(os.Getenv("SUPABASE_SERVICE_ROLE_KEY")),
	}
}

// Configured reports whether both settings are present.
func (c Config) Configured() bool { return c.URL != "" && c.ServiceKey != "" }

// pageSize is how many rows one request asks for; maxPages bounds one run.
const (
	pageSize = 500
	maxPages = 20
)

// Row is one Supabase record, column name to JSON value.
type Row map[string]any

// statusValues are the email_status spellings that count as each verdict.
var statusValues = map[string][]string{
	"valid":     {"valid", "deliverable", "ok"},
	"catch_all": {"catch_all", "catch-all", "catchall", "accept_all"},
	"unknown":   {"unknown", "risky"},
}

// Fetcher reads one page of rows.
type Fetcher interface {
	Fetch(ctx context.Context, q Query) ([]Row, error)
}

// Query is one page request.
type Query struct {
	Table         string
	StatusColumn  string
	Statuses      []string
	ScrapedColumn string
	EmailColumn   string
	ScrapedFrom   *time.Time
	Offset, Limit int
}

type httpFetcher struct {
	cfg    Config
	client *http.Client
}

// NewFetcher reads through Supabase's REST API (PostgREST) with the service-role key.
func NewFetcher(cfg Config) Fetcher {
	return &httpFetcher{cfg: cfg, client: &http.Client{Timeout: 30 * time.Second}}
}

// BuildURL is the PostgREST request for one page, oldest scraped_at first so the cursor only moves forward.
func BuildURL(base string, q Query) string {
	v := url.Values{}
	v.Set("select", "*")
	var accepted []string
	for _, s := range q.Statuses {
		accepted = append(accepted, statusValues[s]...)
	}
	v.Set(q.StatusColumn, "in.("+strings.Join(accepted, ",")+")")
	if q.ScrapedFrom != nil {
		v.Set(q.ScrapedColumn, "gte."+q.ScrapedFrom.UTC().Format(time.RFC3339Nano))
	}
	v.Set("order", q.ScrapedColumn+".asc.nullsfirst,"+q.EmailColumn+".asc")
	v.Set("offset", fmt.Sprint(q.Offset))
	v.Set("limit", fmt.Sprint(q.Limit))
	return base + "/rest/v1/" + url.PathEscape(q.Table) + "?" + v.Encode()
}

func (f *httpFetcher) Fetch(ctx context.Context, q Query) ([]Row, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, BuildURL(f.cfg.URL, q), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("apikey", f.cfg.ServiceKey)
	req.Header.Set("Authorization", "Bearer "+f.cfg.ServiceKey)
	req.Header.Set("Accept", "application/json")
	resp, err := f.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("supabase unreachable: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, supabaseError(resp.StatusCode, body)
	}
	var rows []Row
	if err := json.Unmarshal(body, &rows); err != nil {
		return nil, errors.New("supabase returned rows that are not a JSON list")
	}
	return rows, nil
}

// supabaseError keeps Supabase's own message, which names a missing table or column, and never the key.
func supabaseError(status int, body []byte) error {
	var e struct {
		Message string `json:"message"`
		Hint    string `json:"hint"`
	}
	_ = json.Unmarshal(body, &e)
	if e.Message == "" {
		return fmt.Errorf("supabase answered %d", status)
	}
	if e.Hint != "" {
		return fmt.Errorf("supabase answered %d: %s (%s)", status, e.Message, e.Hint)
	}
	return fmt.Errorf("supabase answered %d: %s", status, e.Message)
}
