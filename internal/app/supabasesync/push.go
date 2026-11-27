package supabasesync

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

// pushBatch is how many rows one upsert carries.
const pushBatch = 500

// Push upserts rows into a Supabase table on the email column, so pushing the
// same lead again updates its row instead of adding one.
func Push(ctx context.Context, cfg Config, table string, rows []Row) (int, error) {
	if !cfg.Configured() {
		return 0, errNotConfigured
	}
	if !tableName.MatchString(table) {
		return 0, fmt.Errorf("the table name must be a plain Postgres identifier")
	}
	client := &http.Client{Timeout: 60 * time.Second}
	u := cfg.URL + "/rest/v1/" + url.PathEscape(table) + "?on_conflict=email"
	sent := 0
	for start := 0; start < len(rows); start += pushBatch {
		batch := rows[start:min(start+pushBatch, len(rows))]
		body, err := json.Marshal(batch)
		if err != nil {
			return sent, err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, bytes.NewReader(body))
		if err != nil {
			return sent, err
		}
		req.Header.Set("apikey", cfg.ServiceKey)
		req.Header.Set("Authorization", "Bearer "+cfg.ServiceKey)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Prefer", "resolution=merge-duplicates,return=minimal")
		resp, err := client.Do(req)
		if err != nil {
			return sent, fmt.Errorf("supabase unreachable: %w", err)
		}
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
		_ = resp.Body.Close()
		if resp.StatusCode >= 300 {
			return sent, supabaseError(resp.StatusCode, msg)
		}
		sent += len(batch)
	}
	return sent, nil
}
