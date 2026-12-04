package leadfinder

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/warmbly/warmbly/internal/models"
	"github.com/warmbly/warmbly/internal/pkg/generation"
)

// Keyless lookups that fill the website (and, through it, every other column)
// when an instance has no search provider configured: company-name-to-domain
// suggestions, Wikidata's official websites, and a web search over DuckDuckGo
// and Mojeek's HTML pages, the engines the ddgs metasearch library (MIT) reads
// without a key. LEAD_FINDER_KEYLESS=off turns all of it off.

// keylessUA is a browser's, since both engines answer automated clients with a challenge.
const keylessUA = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0 Safari/537.36"

// engine is one keyless search engine with its own pace and back-off.
type engine struct {
	name   string
	search func(ctx context.Context, c *http.Client, q string) ([]generation.SearchResult, int, error)
	// gap paces calls to the engine; zero is 1.5 s.
	gap time.Duration
	// pause rests the engine after a refusal; zero is ten minutes, or 90 s for a paced route.
	pause time.Duration

	mu        sync.Mutex
	next      time.Time
	pausedTil time.Time
}

// KeylessSearch searches DuckDuckGo, then Mojeek, without a key.
type KeylessSearch struct {
	client  *http.Client
	engines []*engine

	cacheMu sync.Mutex
	cache   map[string]keylessHit
}

type keylessHit struct {
	res []generation.SearchResult
	at  time.Time
}

// keylessCacheTTL keeps an answer for repeat queries in one enrichment session.
const keylessCacheTTL = 30 * time.Minute

func (k *KeylessSearch) cached(q string) ([]generation.SearchResult, bool) {
	k.cacheMu.Lock()
	defer k.cacheMu.Unlock()
	h, ok := k.cache[q]
	if !ok || time.Since(h.at) > keylessCacheTTL {
		return nil, false
	}
	return append([]generation.SearchResult(nil), h.res...), true
}

func (k *KeylessSearch) remember(q string, res []generation.SearchResult) {
	k.cacheMu.Lock()
	defer k.cacheMu.Unlock()
	if k.cache == nil || len(k.cache) > 2000 {
		k.cache = map[string]keylessHit{}
	}
	k.cache[q] = keylessHit{res: res, at: time.Now()}
}

// order keeps the engines' preference but moves one with a queue longer than
// two seconds behind those free now, so parallel enrichment spreads across them.
func (k *KeylessSearch) order() []*engine {
	now := time.Now()
	var free, busy []*engine
	for _, e := range k.engines {
		e.mu.Lock()
		backlog := e.next.Sub(now)
		e.mu.Unlock()
		if backlog > 2*time.Second {
			busy = append(busy, e)
		} else {
			free = append(free, e)
		}
	}
	return append(free, busy...)
}

// NewKeylessSearch returns the search, or nil when off.
func NewKeylessSearch(off bool) *KeylessSearch {
	if off {
		return nil
	}
	return &KeylessSearch{
		client: &http.Client{Timeout: 25 * time.Second},
		// DuckDuckGo through Jina Reader last: it works from data-centre networks
		// that the engines challenge, within Jina's keyless rate limit.
		// From data-centre networks DuckDuckGo and Mojeek often refuse; Yahoo read
		// through Jina Reader and Bing answer, with DuckDuckGo through the reader last.
		engines: []*engine{{name: "duckduckgo", search: duckDuckGo}, {name: "mojeek", search: mojeek},
			{name: "yahoo-reader", search: yahooViaReader, gap: 3500 * time.Millisecond},
			// Bing answers a faster pace than the others; a challenge rests it for two minutes.
			{name: "bing", search: bing, gap: 600 * time.Millisecond, pause: 2 * time.Minute},
			{name: "duckduckgo-reader", search: duckDuckGoViaReader, gap: 3500 * time.Millisecond}},
	}
}

// Search asks each engine in turn until one answers with results. An engine
// that challenges or refuses is left alone for ten minutes.
func (k *KeylessSearch) Search(ctx context.Context, query string, limit int) ([]generation.SearchResult, error) {
	if k == nil {
		return nil, errors.New("keyless search is off")
	}
	// These engines challenge or find nothing for quoted phrases; the relevance check keeps the answer on topic.
	query = strings.Join(strings.Fields(strings.ReplaceAll(query, `"`, " ")), " ")
	cacheKey := strings.ToLower(query)
	if res, ok := k.cached(cacheKey); ok {
		if limit > 0 && len(res) > limit {
			res = res[:limit]
		}
		return res, nil
	}
	var errs []error
	for _, e := range k.order() {
		e.mu.Lock()
		if time.Now().Before(e.pausedTil) {
			e.mu.Unlock()
			continue
		}
		at := e.next
		if now := time.Now(); at.Before(now) {
			at = now
		}
		// A slot the caller cannot reach before its deadline is left for one that can.
		if deadline, ok := ctx.Deadline(); ok && at.Add(keylessMinAnswer).After(deadline) {
			e.mu.Unlock()
			continue
		}
		gap := e.gap
		if gap == 0 {
			gap = 1500 * time.Millisecond
		}
		e.next = at.Add(gap)
		e.mu.Unlock()
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(time.Until(at)):
		}
		res, status, err := e.search(ctx, k.client, query)
		if err == nil && len(res) > 0 && !relevantTo(query, res) {
			// A soft-blocked engine answers with popular pages that share no word with the question.
			err = fmt.Errorf("%s answered with unrelated pages", e.name)
		}
		if err == nil && len(res) > 0 {
			k.remember(cacheKey, res)
			if limit > 0 && len(res) > limit {
				res = res[:limit]
			}
			return res, nil
		}
		if status == http.StatusTooManyRequests || status == http.StatusForbidden || status == http.StatusAccepted || status >= 500 {
			e.mu.Lock()
			pause := e.pause
			if pause == 0 {
				pause = 10 * time.Minute
				if e.gap > 0 {
					// The reader route is the last one left; a rate limit there passes quickly.
					pause = 90 * time.Second
				}
			}
			e.pausedTil = time.Now().Add(pause)
			e.mu.Unlock()
		}
		if err != nil {
			errs = append(errs, err)
		}
	}
	return nil, errors.Join(errs...)
}

// keylessMinAnswer is the least time an engine needs to answer once its slot comes.
const keylessMinAnswer = 2 * time.Second

// queryNoise are words in a question that any page could contain.
var queryNoise = toSet("the and for with near company services official website contact about local best top van het een voor der die das les des")

// relevantTo reports whether any result shares at least two of the query's
// words (one when it has one), counting words run together in a domain.
func relevantTo(query string, res []generation.SearchResult) bool {
	var words []string
	for _, w := range strings.Fields(folded(query)) {
		if len(w) >= 3 && !queryNoise[w] && !strings.Contains(w, ":") {
			words = append(words, w)
		}
	}
	if len(words) == 0 {
		return true
	}
	need := min(2, len(words))
	for _, r := range res {
		hay := strings.ReplaceAll(folded(r.Title+" "+r.Snippet+" "+r.URL), " ", "")
		n := 0
		for _, w := range words {
			if strings.Contains(hay, w) {
				n++
			}
		}
		if n >= need {
			return true
		}
	}
	return false
}

func keylessGet(ctx context.Context, c *http.Client, method, u string, body io.Reader) (string, int, error) {
	req, err := http.NewRequestWithContext(ctx, method, u, body)
	if err != nil {
		return "", 0, err
	}
	req.Header.Set("User-Agent", keylessUA)
	req.Header.Set("Accept", "text/html,application/xhtml+xml")
	req.Header.Set("Accept-Language", "en-US,en;q=0.8,nl;q=0.6")
	if body != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	resp, err := c.Do(req)
	if err != nil {
		return "", 0, err
	}
	defer func() { _ = resp.Body.Close() }()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return "", resp.StatusCode, err
	}
	if resp.StatusCode != http.StatusOK {
		return "", resp.StatusCode, errors.New(http.StatusText(resp.StatusCode))
	}
	return string(b), resp.StatusCode, nil
}

var (
	tagStrip   = regexp.MustCompile(`<[^>]+>`)
	ddgLink    = regexp.MustCompile(`(?s)<a[^>]+class="result__a"[^>]+href="([^"]+)"[^>]*>(.*?)</a>`)
	ddgSnippet = regexp.MustCompile(`(?s)class="result__snippet"[^>]*>(.*?)</(?:a|td|div)>`)
	mojLink    = regexp.MustCompile(`(?s)<a[^>]+class="title"[^>]+href="([^"]+)"[^>]*>(.*?)</a>`)
	mojSnippet = regexp.MustCompile(`(?s)<p class="s">(.*?)</p>`)
	ddgAnomaly = regexp.MustCompile(`(?i)anomaly-modal|unusual traffic|challenge`)
)

func plainText(s string) string {
	return strings.Join(strings.Fields(html.UnescapeString(tagStrip.ReplaceAllString(s, " "))), " ")
}

// duckDuckGo reads DuckDuckGo's HTML results page.
func duckDuckGo(ctx context.Context, c *http.Client, q string) ([]generation.SearchResult, int, error) {
	body, status, err := keylessGet(ctx, c, http.MethodPost, "https://html.duckduckgo.com/html/", strings.NewReader(url.Values{"q": {q}, "kl": {"wt-wt"}}.Encode()))
	if err != nil {
		return nil, status, err
	}
	if ddgAnomaly.MatchString(body) && !strings.Contains(body, "result__a") {
		return nil, http.StatusAccepted, errors.New("duckduckgo asked for a challenge")
	}
	var out []generation.SearchResult
	// One block per result, so a result's snippet is never another's.
	for _, block := range strings.Split(body, "result__body")[1:] {
		m := ddgLink.FindStringSubmatch(block)
		if m == nil {
			continue
		}
		snippet := ""
		if sm := ddgSnippet.FindStringSubmatch(block); sm != nil {
			snippet = sm[1]
		}
		link := html.UnescapeString(m[1])
		// Result links go through DuckDuckGo's redirect: the target is in uddg.
		if u, err := url.Parse(link); err == nil && strings.HasSuffix(u.Host, "duckduckgo.com") {
			if t := u.Query().Get("uddg"); t != "" {
				link = t
			} else {
				continue
			}
		}
		if strings.HasPrefix(link, "//") {
			link = "https:" + link
		}
		if !strings.HasPrefix(link, "http") {
			continue
		}
		out = append(out, generation.SearchResult{Title: plainText(m[2]), URL: link, Snippet: plainText(snippet)})
		if len(out) == 20 {
			break
		}
	}
	return out, status, nil
}

var (
	// "## [Title](https://duckduckgo.com/l/?uddg=...)" in Jina Reader's markdown of the results page.
	readerResult = regexp.MustCompile(`^##\s+\[(.+?)\]\((\S+?)\)\s*$`)
	readerLink   = regexp.MustCompile(`^\[(.+?)\]\(\S+\)\s*$`)
	mdNoise      = strings.NewReplacer("****", " ", "**", "", "__", "")
)

// duckDuckGoViaReader reads DuckDuckGo's HTML results through Jina Reader's
// keyless tier, for hosts whose own address DuckDuckGo challenges.
func duckDuckGoViaReader(ctx context.Context, c *http.Client, q string) ([]generation.SearchResult, int, error) {
	target := "https://html.duckduckgo.com/html/?" + url.Values{"q": {q}, "kl": {"wt-wt"}}.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://r.jina.ai/"+target, nil)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Accept", "text/plain")
	req.Header.Set("X-Return-Format", "markdown")
	resp, err := c.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = resp.Body.Close() }()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil, resp.StatusCode, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, resp.StatusCode, errors.New(http.StatusText(resp.StatusCode))
	}
	out := parseReaderResults(string(b))
	if len(out) == 0 && strings.Contains(string(b), "anomaly") {
		return nil, http.StatusAccepted, errors.New("duckduckgo asked the reader for a challenge")
	}
	return out, resp.StatusCode, nil
}

// parseReaderResults reads results out of Jina Reader's markdown of a DuckDuckGo page.
func parseReaderResults(body string) []generation.SearchResult {
	lines := strings.Split(body, "\n")
	var out []generation.SearchResult
	for i, line := range lines {
		m := readerResult.FindStringSubmatch(strings.TrimSpace(line))
		if m == nil {
			continue
		}
		link := m[2]
		if u, err := url.Parse(link); err == nil && strings.HasSuffix(u.Host, "duckduckgo.com") {
			if t := u.Query().Get("uddg"); t != "" {
				link = t
			} else {
				continue
			}
		}
		if !strings.HasPrefix(link, "http") {
			continue
		}
		// The snippet is the next plain link line; the one starting with an image is the shown address.
		snippet := ""
		for _, next := range lines[i+1 : min(len(lines), i+8)] {
			next = strings.TrimSpace(next)
			if strings.HasPrefix(next, "## ") {
				break
			}
			if strings.HasPrefix(next, "[![") || !strings.HasPrefix(next, "[") {
				continue
			}
			if sm := readerLink.FindStringSubmatch(next); sm != nil {
				snippet = sm[1]
				break
			}
		}
		out = append(out, generation.SearchResult{Title: mdNoise.Replace(m[1]), URL: link, Snippet: mdNoise.Replace(snippet)})
		if len(out) == 20 {
			break
		}
	}
	return out
}

var (
	yahooHref     = regexp.MustCompile(`href="(https?://[^"]+)"`)
	yahooTitle    = regexp.MustCompile(`(?s)<h3[^>]*>(.*?)</h3>`)
	yahooSnippet  = regexp.MustCompile(`(?s)class="compText[^"]*"[^>]*>(.*?)</div>`)
	bingHref      = regexp.MustCompile(`(?s)<h2[^>]*>\s*<a[^>]+href="([^"]+)"[^>]*>(.*?)</a>`)
	bingSnippet   = regexp.MustCompile(`(?s)<p class="b_lineclamp[^"]*"[^>]*>(.*?)</p>`)
	bingChallenge = regexp.MustCompile(`(?i)b_captcha|/challenge/|captcha`)
)

// yahooViaReader reads Yahoo's results page through Jina Reader's keyless tier.
func yahooViaReader(ctx context.Context, c *http.Client, q string) ([]generation.SearchResult, int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://r.jina.ai/https://search.yahoo.com/search?"+url.Values{"p": {q}}.Encode(), nil)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Accept", "text/plain")
	req.Header.Set("X-Return-Format", "html")
	resp, err := c.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = resp.Body.Close() }()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, resp.StatusCode, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, resp.StatusCode, errors.New(http.StatusText(resp.StatusCode))
	}
	return parseYahoo(string(b)), resp.StatusCode, nil
}

// parseYahoo reads results out of Yahoo's HTML results page.
func parseYahoo(body string) []generation.SearchResult {
	var out []generation.SearchResult
	seen := map[string]bool{}
	for _, block := range strings.Split(body, `class="compTitle`)[1:] {
		m := yahooHref.FindStringSubmatch(block)
		if m == nil {
			continue
		}
		link := html.UnescapeString(m[1])
		// A tracked link carries the target after /RU=.
		if i := strings.Index(link, "/RU="); i >= 0 {
			rest := link[i+4:]
			if j := strings.Index(rest, "/R"); j >= 0 {
				rest = rest[:j]
			}
			if u, err := url.QueryUnescape(rest); err == nil {
				link = u
			}
		}
		if u, err := url.Parse(link); err != nil || strings.Contains(u.Hostname(), "yahoo.") || u.Hostname() == "" {
			continue
		}
		if seen[link] {
			continue
		}
		seen[link] = true
		title := ""
		if t := yahooTitle.FindStringSubmatch(block); t != nil {
			title = plainText(t[1])
		}
		snippet := ""
		if sn := yahooSnippet.FindStringSubmatch(block); sn != nil {
			snippet = plainText(sn[1])
		}
		out = append(out, generation.SearchResult{Title: title, URL: link, Snippet: snippet})
		if len(out) == 20 {
			break
		}
	}
	return out
}

// bing reads Bing's results page. Quotes are dropped: Bing answers a quoted
// query from a server address with unrelated pages.
func bing(ctx context.Context, c *http.Client, q string) ([]generation.SearchResult, int, error) {
	q = strings.ReplaceAll(q, `"`, "")
	body, status, err := keylessGet(ctx, c, http.MethodGet, "https://www.bing.com/search?"+url.Values{"q": {q}, "setlang": {"en"}}.Encode(), nil)
	if err != nil {
		return nil, status, err
	}
	res := parseBing(body)
	if len(res) == 0 && bingChallenge.MatchString(body) {
		return nil, http.StatusTooManyRequests, errors.New("bing asked for a challenge")
	}
	return res, status, nil
}

func parseBing(body string) []generation.SearchResult {
	var out []generation.SearchResult
	for _, block := range strings.Split(body, `<li class="b_algo"`)[1:] {
		m := bingHref.FindStringSubmatch(block)
		if m == nil {
			continue
		}
		link := bingTarget(html.UnescapeString(m[1]))
		if !strings.HasPrefix(link, "http") {
			continue
		}
		snippet := ""
		if sn := bingSnippet.FindStringSubmatch(block); sn != nil {
			snippet = plainText(sn[1])
		}
		out = append(out, generation.SearchResult{Title: plainText(m[2]), URL: link, Snippet: snippet})
		if len(out) == 20 {
			break
		}
	}
	return out
}

// bingTarget unwraps Bing's click-tracking link: the target is base64 in u=a1....
func bingTarget(link string) string {
	u, err := url.Parse(link)
	if err != nil || !strings.HasSuffix(u.Hostname(), "bing.com") {
		return link
	}
	v := strings.TrimPrefix(u.Query().Get("u"), "a1")
	if v == "" {
		return ""
	}
	for _, enc := range []*base64.Encoding{base64.RawURLEncoding, base64.URLEncoding, base64.StdEncoding, base64.RawStdEncoding} {
		if d, err := enc.DecodeString(v); err == nil {
			return string(d)
		}
	}
	return ""
}

// mojeek reads Mojeek's results page.
func mojeek(ctx context.Context, c *http.Client, q string) ([]generation.SearchResult, int, error) {
	body, status, err := keylessGet(ctx, c, http.MethodGet, "https://www.mojeek.com/search?"+url.Values{"q": {q}}.Encode(), nil)
	if err != nil {
		return nil, status, err
	}
	var out []generation.SearchResult
	for _, block := range strings.Split(body, "<li")[1:] {
		m := mojLink.FindStringSubmatch(block)
		if m == nil {
			continue
		}
		link := html.UnescapeString(m[1])
		if !strings.HasPrefix(link, "http") {
			continue
		}
		snippet := ""
		if sm := mojSnippet.FindStringSubmatch(block); sm != nil {
			snippet = sm[1]
		}
		out = append(out, generation.SearchResult{Title: plainText(m[2]), URL: link, Snippet: plainText(snippet)})
		if len(out) == 20 {
			break
		}
	}
	return out, status, nil
}

// --- company name to domain ---------------------------------------------------

// clearbitSuggest is Clearbit's free, keyless company autocomplete.
const clearbitSuggest = "https://autocomplete.clearbit.com/v1/companies/suggest"

// nameDomains are domains the company's own name points to, from Clearbit's
// autocomplete and Wikidata, for the website finder to check first. Only a
// suggestion whose name matches the lead's is kept; the finder still reads
// each one and keeps it only when the page names the business.
func (s *Service) nameDomains(ctx context.Context, l *models.Lead) []string {
	if s.Keyless == nil || strings.TrimSpace(l.Name) == "" {
		return nil
	}
	want := strings.Join(nameTokens(l.Name), " ")
	if want == "" {
		return nil
	}
	var out []string
	add := func(host string) {
		host = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(host)), "www.")
		if host != "" && !containsStr(out, host) {
			out = append(out, host)
		}
	}
	matches := func(name string) bool {
		got := strings.Join(nameTokens(name), " ")
		return got != "" && (got == want || strings.HasPrefix(got, want+" ") || strings.HasPrefix(want, got+" "))
	}
	cctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	if body, _, err := keylessGet(cctx, s.Keyless.client, http.MethodGet, clearbitSuggest+"?"+url.Values{"query": {l.Name}}.Encode(), nil); err == nil {
		var sugg []struct {
			Name   string `json:"name"`
			Domain string `json:"domain"`
		}
		if json.Unmarshal([]byte(body), &sugg) == nil {
			for _, sg := range sugg {
				if sg.Domain != "" && matches(sg.Name) {
					add(sg.Domain)
				}
			}
		}
	}
	if s.Wikidata != nil {
		wctx, wcancel := context.WithTimeout(ctx, 15*time.Second)
		defer wcancel()
		for _, site := range s.Wikidata.SitesByName(wctx, l.Name, matches) {
			if u, err := url.Parse(site); err == nil && u.Host != "" {
				add(u.Hostname())
			}
		}
	}
	if len(out) > 3 {
		out = out[:3]
	}
	return out
}

// SitesByName is the official websites of Wikidata items whose label matches.
func (w *Wikidata) SitesByName(ctx context.Context, name string, matches func(string) bool) []string {
	if w == nil {
		return nil
	}
	query := `SELECT ?itemLabel ?site WHERE {
  SERVICE wikibase:mwapi {
    bd:serviceParam wikibase:api "EntitySearch" ; wikibase:endpoint "www.wikidata.org" ;
      mwapi:search ` + sparqlString(name) + ` ; mwapi:language "en" ; mwapi:limit "5" .
    ?item wikibase:apiOutputItem mwapi:item .
  }
  ?item wdt:P856 ?site .
  SERVICE wikibase:label { bd:serviceParam wikibase:language "en,nl,de,fr,es". }
} LIMIT 10`
	var body struct {
		Results struct {
			Bindings []map[string]struct {
				Value string `json:"value"`
			} `json:"bindings"`
		} `json:"results"`
	}
	if w.sparql(ctx, query, &body) != nil {
		return nil
	}
	var out []string
	for _, b := range body.Results.Bindings {
		if matches(b["itemLabel"].Value) {
			out = append(out, b["site"].Value)
		}
	}
	return out
}
