package leadfinder

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Harvester asks a theHarvester container (GPL-2.0, run unmodified beside
// Sendwell) for the addresses public sources show under a domain. Only its
// passive (P0) sources that need no credentials are used. Off unless
// LEAD_FINDER_HARVESTER_URL is set.
type Harvester struct {
	Base   string
	APIKey string
	Client *http.Client
	// Poll is how often a run is checked; tests shorten it.
	Poll time.Duration

	mu      sync.Mutex
	sources []string
	fetched time.Time
}

// emailSourceHarvester marks an address theHarvester found.
const emailSourceHarvester = "harvester"

// NewHarvester returns nil without a URL.
func NewHarvester(base, apiKey string) *Harvester {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	if base == "" {
		return nil
	}
	return &Harvester{Base: base, APIKey: strings.TrimSpace(apiKey), Client: &http.Client{Timeout: 15 * time.Second}, Poll: 3 * time.Second}
}

func (h *Harvester) do(ctx context.Context, method, path string, body any, into any) bool {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return false
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, h.Base+path, rd)
	if err != nil {
		return false
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if h.APIKey != "" {
		req.Header.Set("X-API-Key", h.APIKey)
	}
	resp, err := h.Client.Do(req)
	if err != nil {
		return false
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode/100 != 2 {
		return false
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(into) == nil
}

// emailSources is the passive sources that find addresses and need no key,
// read from the container's catalog and kept for an hour.
func (h *Harvester) emailSources(ctx context.Context) []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.sources) > 0 && time.Since(h.fetched) < time.Hour {
		return h.sources
	}
	var cat struct {
		Sources []struct {
			Name         string `json:"name"`
			Activity     string `json:"activity"`
			Credentials  any    `json:"credentials"`
			Ready        bool   `json:"ready"`
			Capabilities any    `json:"capabilities"`
		} `json:"sources"`
	}
	if !h.do(ctx, http.MethodGet, "/api/v1/sources", nil, &cat) {
		return h.sources
	}
	var out []string
	for _, s := range cat.Sources {
		caps, _ := json.Marshal(s.Capabilities)
		if s.Ready && s.Activity == "P0" && strings.Contains(strings.ToLower(string(caps)), "email") {
			out = append(out, s.Name)
		}
	}
	h.sources, h.fetched = out, time.Now()
	return out
}

// Emails runs theHarvester on a domain and returns the addresses under it.
func (h *Harvester) Emails(ctx context.Context, domain string) []FoundEmail {
	domain = strings.ToLower(strings.TrimSpace(domain))
	if h == nil || domain == "" {
		return nil
	}
	sources := h.emailSources(ctx)
	if len(sources) == 0 {
		return nil
	}
	var run struct {
		RunID  string `json:"run_id"`
		Status string `json:"status"`
	}
	req := map[string]any{"target": domain, "sources": sources, "limit": 100, "no_hosts": true, "deadline_seconds": 60}
	if !h.do(ctx, http.MethodPost, "/api/v1/runs", req, &run) || run.RunID == "" {
		return nil
	}
	var detail struct {
		Status  string `json:"status"`
		Results []struct {
			Type  string `json:"type"`
			Value string `json:"value"`
		} `json:"results"`
	}
	for {
		t := time.NewTimer(h.Poll)
		select {
		case <-ctx.Done():
			t.Stop()
			// Nobody is waiting for it any more.
			cctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			var ignored map[string]any
			_ = h.do(cctx, http.MethodPost, "/api/v1/runs/"+run.RunID+"/cancel", map[string]any{}, &ignored)
			cancel()
			return nil
		case <-t.C:
		}
		if !h.do(ctx, http.MethodGet, "/api/v1/runs/"+run.RunID, nil, &detail) {
			return nil
		}
		if detail.Status == "completed" || detail.Status == "failed" || detail.Status == "cancelled" {
			break
		}
	}
	var out []FoundEmail
	seen := map[string]bool{}
	for _, r := range detail.Results {
		if !strings.Contains(strings.ToLower(r.Type), "email") {
			continue
		}
		e := acceptEmail(r.Value)
		if e == "" || seen[e] || !emailDomainMatches(e, domain) {
			continue
		}
		seen[e] = true
		out = append(out, FoundEmail{Email: e, Source: emailSourceHarvester})
		if len(out) >= searchMaxEmails {
			break
		}
	}
	return out
}
