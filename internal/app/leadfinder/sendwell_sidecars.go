package leadfinder

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/warmbly/warmbly/internal/models"
	"unicode"
)

// Sidecar sources run as separate containers the operator starts; each is
// off until its URL is configured, and neither costs credits.

func areaCenter(a models.LeadArea) models.LatLng {
	if a.Center != nil {
		return *a.Center
	}
	return models.LatLng{Lat: (a.Bounds.North + a.Bounds.South) / 2, Lng: (a.Bounds.East + a.Bounds.West) / 2}
}

func queryText(q Query) string {
	if t := strings.TrimSpace(q.Text); t != "" {
		return t
	}
	if q.Category != nil {
		return firstNonEmpty(q.Category.Term, q.Category.Label)
	}
	return ""
}

// --- Google Maps through the gosom/google-maps-scraper sidecar (MIT) ---------

// GMapsSidecar searches Google Maps through a google-maps-scraper container
// running in web mode. Scraping Google Maps may breach Google's terms; the
// operator decides whether to run it.
type GMapsSidecar struct {
	BaseURL string
	Client  *http.Client
	// PollFor is how long one search call waits for the scrape to finish.
	PollFor time.Duration
	// Depth is how far a search scrolls; each step is about 20 more places.
	Depth int
}

func NewGMapsSidecar(base string) *GMapsSidecar {
	return &GMapsSidecar{BaseURL: strings.TrimRight(base, "/"), Client: providerHTTP, PollFor: 35 * time.Second, Depth: 5}
}

func (g *GMapsSidecar) ID() models.LeadProvider { return models.LeadProviderGMapsSidecar }

// Search starts a scrape on the first call and hands back its job id as the
// cursor while it runs; the call that finds it finished returns the results.
func (g *GMapsSidecar) Search(ctx context.Context, q Query) (*Page, error) {
	job := strings.TrimPrefix(q.Cursor, "job:")
	if job == "" {
		text := queryText(q)
		if text == "" {
			return nil, errors.New("type what to search for")
		}
		c := areaCenter(q.Area)
		radius := q.Area.RadiusM
		if radius <= 0 {
			radius = 5000
		}
		body, _ := json.Marshal(map[string]any{
			"name": "sendwell " + text, "keywords": []string{text}, "lang": firstNonEmpty(q.Language, "nl"),
			"zoom": 14, "lat": strconv.FormatFloat(c.Lat, 'f', 6, 64), "lon": strconv.FormatFloat(c.Lng, 'f', 6, 64),
			"radius": int(radius), "depth": max(g.Depth, 1), "email": false, "max_time": 300,
		})
		var created struct {
			ID string `json:"id"`
		}
		if err := g.do(ctx, http.MethodPost, "/api/v1/jobs", body, &created); err != nil {
			return nil, err
		}
		if created.ID == "" {
			return nil, errors.New("the Google Maps sidecar did not start a job")
		}
		job = created.ID
	}
	deadline := time.Now().Add(g.PollFor)
	for {
		var st struct {
			Status string `json:"Status"`
		}
		if err := g.do(ctx, http.MethodGet, "/api/v1/jobs/"+url.PathEscape(job), nil, &st); err != nil {
			return nil, err
		}
		switch strings.ToLower(st.Status) {
		case "ok", "done", "completed":
			return g.results(ctx, job)
		case "failed":
			return nil, errors.New("the Google Maps sidecar could not finish the search")
		}
		if time.Now().After(deadline) {
			return &Page{NextCursor: "job:" + job}, nil
		}
		select {
		case <-ctx.Done():
			return &Page{NextCursor: "job:" + job}, nil
		case <-time.After(3 * time.Second):
		}
	}
}

func (g *GMapsSidecar) do(ctx context.Context, method, path string, body []byte, into any) error {
	req, err := http.NewRequestWithContext(ctx, method, g.BaseURL+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := g.Client.Do(req)
	if err != nil {
		return fmt.Errorf("the Google Maps sidecar is not reachable: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= 300 {
		return statusErr(resp.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(into)
}

func (g *GMapsSidecar) results(ctx context.Context, job string) (*Page, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, g.BaseURL+"/api/v1/jobs/"+url.PathEscape(job)+"/download", nil)
	if err != nil {
		return nil, err
	}
	resp, err := g.Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, statusErr(resp.StatusCode)
	}
	leads, err := parseGMapsCSV(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return nil, err
	}
	return &Page{Leads: leads}, nil
}

// parseGMapsCSV reads the scraper's CSV by header name, so a column added or
// moved in a newer scraper release does not break it.
func parseGMapsCSV(r io.Reader) ([]models.Lead, error) {
	cr := csv.NewReader(r)
	cr.FieldsPerRecord = -1
	cr.LazyQuotes = true
	head, err := cr.Read()
	if err != nil {
		return nil, fmt.Errorf("the Google Maps sidecar answered something that is not CSV: %w", err)
	}
	col := map[string]int{}
	for i, h := range head {
		col[strings.ToLower(strings.TrimSpace(h))] = i
	}
	get := func(rec []string, name string) string {
		if i, ok := col[name]; ok && i < len(rec) {
			return strings.TrimSpace(rec[i])
		}
		return ""
	}
	var out []models.Lead
	for {
		rec, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			continue
		}
		lat, e1 := strconv.ParseFloat(get(rec, "latitude"), 64)
		lng, e2 := strconv.ParseFloat(get(rec, "longitude"), 64)
		name := get(rec, "title")
		if name == "" || e1 != nil || e2 != nil {
			continue
		}
		id := firstNonEmpty(get(rec, "cid"), get(rec, "data_id"), get(rec, "place_id"), get(rec, "link"))
		l := models.Lead{Provider: models.LeadProviderGMapsSidecar, ExternalID: id, Name: name,
			Category: get(rec, "category"), Address: get(rec, "address"), Latitude: lat, Longitude: lng,
			Phone: get(rec, "phone"), Website: get(rec, "website"), MapsURL: get(rec, "link")}
		if v, err := strconv.ParseFloat(get(rec, "review_rating"), 64); err == nil && v > 0 {
			l.Rating = &v
		}
		if v, err := strconv.Atoi(get(rec, "review_count")); err == nil {
			l.ReviewCount = &v
		}
		if l.Website != "" {
			if u, err := url.Parse(l.Website); err == nil {
				l.Domain = registrable(u.Hostname())
			}
		}
		out = append(out, l)
	}
	return out, nil
}

// --- SearXNG web search sidecar (AGPL, run unmodified as its own container) ---

// SearXNGSidecar finds company websites through a SearXNG instance. Results
// have no map position, so each is placed at the centre of the searched area
// and marked approximate.
type SearXNGSidecar struct {
	BaseURL string
	Client  *http.Client
}

func NewSearXNGSidecar(base string) *SearXNGSidecar {
	return &SearXNGSidecar{BaseURL: strings.TrimRight(base, "/"), Client: providerHTTP}
}

func (s *SearXNGSidecar) ID() models.LeadProvider { return models.LeadProviderSearXNG }

// skipHosts are directories and social sites, not company websites.
var skipHosts = []string{"google.", "facebook.com", "instagram.com", "linkedin.com", "twitter.com", "x.com", "youtube.com",
	"wikipedia.org", "yelp.", "tripadvisor.", "telefoonboek.nl", "detelefoongids.nl", "kvk.nl", "openingstijden.nl", "werkspot.nl", "marktplaats.nl",
	// Marketplaces, review sites and business directories list companies; they are not one.
	"amazon.", "bol.com", "ebay.", "etsy.", "aliexpress.", "trustpilot.", "kieskeurig.", "beslist.", "tweakers.", "webwinkelkeur.",
	"thuiswinkel.", "yellowpages.", "bbb.org", "indeed.", "glassdoor.", "crunchbase.com", "zoominfo.", "dnb.com", "opencorporates.",
	"bizapedia.", "manta.com", "reddit.com", "quora.com", "medium.com", "tiktok.com", "pinterest.", "funda.nl", "jameda.", "gelbeseiten.",
	// Doctor directories and review sites.
	"realself.", "healthgrades.", "zocdoc.", "vitals.com", "webmd.", "doximity.", "castleconnolly.", "ratemds.", "plasticsurgery.org"}

// listTitle marks a result that is a list of companies rather than a company.
var listTitle = regexp.MustCompile(`(?i)^(top ?\d+|the \d+ best|\d+ best|best |beste |de beste|overzicht|lijst|list of|directory|vergelijk|compare |alle |all the )`)

// listWords mark a list page wherever they sit in its title.
var listWords = regexp.MustCompile(`(?i)(overzicht|overview|directory|\blijst\b|\blist of\b|vergelijk|comparison|\branking\b|verzeichnis|annuaire|\bgids\b)`)

// listHosts are words a directory's own domain is made of.
var listHosts = []string{"overzicht", "index", "gids", "directory", "vergelijk", "ranking", "top10", "lijst"}

// fillerWords carry no name in a page title ("Dakdekker in Utrecht").
var fillerWords = toSet("in de het een van voor uw je the a an of for your and en und der die das le la les et y el los")

// pageWords name a page or praise a business rather than naming it ("Home", "Top rated").
var pageWords = toSet("home homepage welcome about contact official site website page best top expert experts affordable premier leading trusted board certified rated")

// titleParts splits a page title at the separators sites put between page and site name.
var titleParts = regexp.MustCompile(`\s+[|\-–—:·•]\s+|\s*\|\s*`)

// nameKnown are the searched words, the place and their synonyms, which name no business.
func nameKnown(text string) map[string]bool {
	known := toSet(strings.ToLower(text))
	for _, w := range osmWords(text) {
		known[w] = true
		for _, g := range osmSynonyms {
			for _, syn := range g {
				if strings.HasPrefix(w, syn) {
					for _, x := range g {
						known[x] = true
					}
				}
			}
		}
	}
	return known
}

// genericTitle reports whether a title part is only searched words, the place and page words.
func genericTitle(part string, known map[string]bool) bool {
	for _, w := range strings.FieldsFunc(strings.ToLower(part), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		if known[w] || fillerWords[w] || pageWords[w] || (len([]rune(w)) <= 2 && w != "dr" && w != "md") {
			continue
		}
		stem := false
		for k := range known {
			if len(k) >= 5 && len(w) >= 5 && k[:5] == w[:5] {
				stem = true
				break
			}
		}
		if !stem {
			return false
		}
	}
	return true
}

// domainName is a domain's label with the known words it is made of spaced out ("prestigeplasticsurgery").
func domainName(domain string, known map[string]bool) string {
	label := domain
	if i := strings.Index(label, "."); i > 0 {
		label = label[:i]
	}
	label = strings.NewReplacer("-", " ", "_", " ").Replace(strings.ToLower(label))
	words := make([]string, 0, len(known))
	for k := range known {
		if len(k) >= 4 {
			words = append(words, k)
		}
	}
	sort.Slice(words, func(i, j int) bool { return len(words[i]) > len(words[j]) })
	for _, k := range words {
		if strings.Contains(label, k) && !strings.Contains(" "+label+" ", " "+k+" ") {
			label = strings.ReplaceAll(label, k, " "+k+" ")
		}
	}
	return titleWords(strings.Join(strings.Fields(label), " "))
}

// webLeadName names a web result: the first part of its title that names something
// beyond the searched words and the place, or its domain when no part does.
func webLeadName(title, domain, term, where string) string {
	known := nameKnown(term + " " + where)
	for _, part := range titleParts.Split(title, -1) {
		if part = strings.TrimSpace(part); part != "" && !genericTitle(part, known) {
			return part
		}
	}
	return domainName(domain, known)
}

// listResult reports whether a web result lists companies of the kind searched
// rather than being one: by its title, its host, or the kind in the plural.
func listResult(title, host, term string) bool {
	title = strings.TrimSpace(title)
	if listTitle.MatchString(title) || listWords.MatchString(title) {
		return true
	}
	host = strings.ToLower(host)
	for _, w := range listHosts {
		if strings.Contains(host, w) {
			return true
		}
	}
	words := strings.Fields(strings.ToLower(term))
	if len(words) == 0 || len(words[len(words)-1]) < 4 {
		return false
	}
	kind := words[len(words)-1]
	if len(kind) > 4 && strings.HasSuffix(kind, "s") && !strings.HasSuffix(kind, "ss") {
		kind = strings.TrimSuffix(kind, "s")
	}
	plurals := []string{kind + "s", kind + "en"}
	if strings.HasSuffix(kind, "y") {
		plurals = append(plurals, strings.TrimSuffix(kind, "y")+"ies")
	}
	for _, w := range strings.FieldsFunc(strings.ToLower(title), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		for _, pl := range plurals {
			if w == pl {
				return true
			}
		}
	}
	return false
}

func (s *SearXNGSidecar) Search(ctx context.Context, q Query) (*Page, error) {
	text := queryText(q)
	if text == "" {
		return nil, errors.New("type what to search for")
	}
	page := 1
	if q.Cursor != "" {
		page, _ = strconv.Atoi(q.Cursor)
		page = max(page, 1)
	}
	// The place or country narrows the words, since a web search has no area.
	if where := strings.TrimSpace(strings.Split(q.Location, ",")[0]); where != "" {
		text += " " + where
	} else if q.Country != "" {
		text += " " + CountryName(q.Country)
	}
	v := url.Values{"q": {text}, "format": {"json"}, "pageno": {strconv.Itoa(page)}, "language": {firstNonEmpty(q.Language, "nl")}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.BaseURL+"/search?"+v.Encode(), nil)
	if err != nil {
		return nil, err
	}
	resp, err := s.Client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("the SearXNG sidecar is not reachable: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, statusErr(resp.StatusCode)
	}
	var body struct {
		Results []struct {
			URL     string `json:"url"`
			Title   string `json:"title"`
			Content string `json:"content"`
		} `json:"results"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&body); err != nil {
		return nil, errors.New("the SearXNG sidecar did not answer in JSON; enable the json format in its settings")
	}
	c := areaCenter(q.Area)
	seen := map[string]bool{}
	var leads []models.Lead
	for _, r := range body.Results {
		u, err := url.Parse(r.URL)
		if err != nil || u.Hostname() == "" {
			continue
		}
		domain := registrable(u.Hostname())
		skip := seen[domain]
		for _, h := range skipHosts {
			if strings.Contains(u.Hostname(), h) {
				skip = true
			}
		}
		if skip || domain == "" || listResult(r.Title, u.Hostname(), queryText(q)) {
			continue
		}
		seen[domain] = true
		name := webLeadName(r.Title, domain, queryText(q), firstNonEmpty(strings.Split(q.Location, ",")[0], CountryName(q.Country)))
		leads = append(leads, models.Lead{Provider: models.LeadProviderSearXNG, ExternalID: domain, Name: name,
			Website: u.Scheme + "://" + u.Host + "/", Domain: domain, Description: r.Content, Latitude: c.Lat, Longitude: c.Lng})
	}
	next := ""
	if len(body.Results) > 0 && page < 5 {
		next = strconv.Itoa(page + 1)
	}
	return &Page{Leads: leads, NextCursor: next}, nil
}

func isSidecar(id models.LeadProvider) bool {
	switch id {
	case models.LeadProviderGMapsSidecar, models.LeadProviderSearXNG, models.LeadProviderJobs,
		models.LeadProviderDirectory, models.LeadProviderGLEIF, models.LeadProviderWikidata, models.LeadProviderNPI:
		return true
	}
	return false
}

// sidecar is the configured sidecar provider for id, nil when it is not set up.
func (s *Service) sidecar(id models.LeadProvider) Provider {
	switch id {
	case models.LeadProviderGMapsSidecar:
		if s.Config.GMapsSidecarURL != "" {
			g := NewGMapsSidecar(s.Config.GMapsSidecarURL)
			if s.Config.GMapsDepth > 0 {
				g.Depth = min(s.Config.GMapsDepth, 20)
			}
			return g
		}
	case models.LeadProviderSearXNG:
		if s.Config.SearXNGURL != "" {
			return NewSearXNGSidecar(s.Config.SearXNGURL)
		}
		if s.Keyless != nil {
			return KeylessWebSource{K: s.Keyless}
		}
	case models.LeadProviderDirectory:
		if s.directoryReady() {
			return DirectorySource{Dir: s.Directory}
		}
	case models.LeadProviderGLEIF:
		if !s.GLEIFOff {
			return GLEIFSource{Base: GLEIFBase, Client: providerHTTP}
		}
	case models.LeadProviderNPI:
		return NPISource{UA: s.geocoder.userAgent}
	case models.LeadProviderWikidata:
		if s.Wikidata != nil {
			return WikidataSource{W: s.Wikidata}
		}
	case models.LeadProviderJobs:
		if s.Config.JobsURL != "" {
			return NewJobsSidecar(s.Config.JobsURL, s.Config.JobsAPIKey, s.Config.JobsSites, jobsHours(s.Config.JobsHoursOld))
		}
	}
	return nil
}

func init() {
	providerMeta[models.LeadProviderGMapsSidecar] = ProviderInfo{
		Name: "Google Maps (sidecar)",
		Description: "Google Maps listings through a google-maps-scraper container you run. Free, but scraping Google Maps may break Google's terms; " +
			"a search takes a minute or more, so press Load more until results appear.",
		PageSize: 100, MaxPages: 20,
		Fields: []string{"name", "address", "category", "website", "phone", "rating", "reviews"},
	}
	providerMeta[models.LeadProviderSearXNG] = ProviderInfo{
		Name: "Web search",
		Description: "Company websites from a SearXNG container you run, or DuckDuckGo and Mojeek without one. Free. " +
			"Results have no map position, so they are placed at the centre of the area you searched.",
		PageSize: 20, MaxPages: 8,
		Fields: []string{"name", "website", "description"},
	}
}
