package leadfinder

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// AdLibraryEndpoint is Meta's official Ad Library API.
const AdLibraryEndpoint = "https://graph.facebook.com/v21.0/ads_archive"

// AdLibrary asks Meta's Ad Library API whether a company has ads live. It only
// reads the public archive through Meta's own API with the operator's token;
// it never visits profiles or groups. One request per second at most.
type AdLibrary struct {
	Token    string
	Endpoint string
	Client   *http.Client

	mu   sync.Mutex
	next time.Time
}

// NewAdLibrary returns nil when no token is configured, so the check stays off.
func NewAdLibrary(token string) *AdLibrary {
	token = strings.TrimSpace(token)
	if token == "" {
		return nil
	}
	return &AdLibrary{Token: token, Endpoint: AdLibraryEndpoint, Client: &http.Client{Timeout: 10 * time.Second}}
}

func (a *AdLibrary) wait(ctx context.Context) bool {
	a.mu.Lock()
	now := time.Now()
	at := a.next
	if at.Before(now) {
		at = now
	}
	a.next = at.Add(time.Second)
	a.mu.Unlock()
	t := time.NewTimer(time.Until(at))
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

func normName(s string) string {
	s = strings.ToLower(s)
	for _, suffix := range []string{" b.v.", " bv", " v.o.f.", " vof", " n.v.", " nv"} {
		s = strings.TrimSuffix(s, suffix)
	}
	return strings.Join(strings.Fields(s), " ")
}

// AdsRunning reports whether an active ad from a page named like the company
// reached the given country (NL when empty).
func (a *AdLibrary) AdsRunning(ctx context.Context, company, country string) (bool, bool) {
	if a == nil || company == "" || !a.wait(ctx) {
		return false, false
	}
	cc := strings.ToUpper(strings.TrimSpace(country))
	if len(cc) != 2 {
		cc = "NL"
	}
	q := url.Values{}
	q.Set("search_terms", company)
	q.Set("ad_reached_countries", `["`+cc+`"]`)
	q.Set("ad_active_status", "ACTIVE")
	q.Set("ad_type", "ALL")
	q.Set("fields", "page_name")
	q.Set("limit", "25")
	q.Set("access_token", a.Token)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.Endpoint+"?"+q.Encode(), nil)
	if err != nil {
		return false, false
	}
	resp, err := a.Client.Do(req)
	if err != nil {
		return false, false
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return false, false
	}
	var body struct {
		Data []struct {
			PageName string `json:"page_name"`
		} `json:"data"`
	}
	if json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&body) != nil {
		return false, false
	}
	want := normName(company)
	for _, ad := range body.Data {
		if got := normName(ad.PageName); got != "" && (got == want || strings.Contains(got, want) || strings.Contains(want, got)) {
			return true, true
		}
	}
	return false, true
}
