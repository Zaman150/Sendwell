package leadfinder

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/warmbly/warmbly/internal/models"
)

// Where a company fact came from, as the grid and drawer name it.
const (
	firmoKvK      = "kvk"
	firmoWikidata = "wikidata"
	firmoWebsite  = "website"
	firmoTeamPage = "team_page"
	firmoEstimate = "estimate"
	firmoDataset  = "dataset"
)

// CompanyFilterSource is the workspace's company filters and the title words
// that rule a person out.
type CompanyFilterSource func(ctx context.Context, orgID uuid.UUID) (models.ICPCompanyFilter, []string)

// WikidataBase is the public Wikidata query service; free, no key.
const WikidataBase = "https://query.wikidata.org/sparql"

// Wikidata reads a company's head count, revenue, founding year and type from
// Wikidata by its official website. Mostly larger companies are there.
type Wikidata struct {
	Base      string
	UserAgent string
	Client    *http.Client

	mu        sync.Mutex
	next      time.Time
	failures  int
	pausedTil time.Time
}

// NewWikidata returns the lookup, or nil when off is set.
func NewWikidata(off bool, userAgent string) *Wikidata {
	if off {
		return nil
	}
	if userAgent == "" {
		userAgent = defaultUserAgent
	}
	return &Wikidata{Base: WikidataBase, UserAgent: userAgent, Client: &http.Client{Timeout: 6 * time.Second}}
}

// Wikidata currency items to US dollars, roughly; other currencies are skipped.
var wikidataUSD = map[string]float64{
	"Q4917": 1, "Q4916": 1.08, "Q25224": 1.27, "Q25344": 1.13, "Q25417": 0.095, "Q122922": 0.096, "Q1104069": 0.73,
}

var wikidataType = map[string]string{
	"Q891723": models.CompanyTypePublic, "Q163740": models.CompanyTypeNonprofit, "Q157031": models.CompanyTypeNonprofit,
	"Q327333": models.CompanyTypeGovernment, "Q3918": models.CompanyTypeEducational, "Q38723": models.CompanyTypeEducational,
	"Q3914": models.CompanyTypeEducational, "Q5225895": models.CompanyTypePrivate,
}

// Company looks the domain's company up. ok is false when Wikidata has none
// or could not be asked.
func (w *Wikidata) Company(ctx context.Context, domain string) (models.LeadFirmographics, bool) {
	var out models.LeadFirmographics
	domain = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(domain)), "www.")
	if w == nil || domain == "" || strings.ContainsAny(domain, "<> \"{}") {
		return out, false
	}
	w.mu.Lock()
	if time.Now().Before(w.pausedTil) {
		w.mu.Unlock()
		return out, false
	}
	at := w.next
	if now := time.Now(); at.Before(now) {
		at = now
	}
	w.next = at.Add(time.Second)
	w.mu.Unlock()
	select {
	case <-ctx.Done():
		return out, false
	case <-time.After(time.Until(at)):
	}
	var sites []string
	for _, scheme := range []string{"https://", "http://"} {
		for _, host := range []string{domain, "www." + domain} {
			sites = append(sites, "<"+scheme+host+">", "<"+scheme+host+"/>")
		}
	}
	query := `SELECT ?emp ?rev ?unit ?inc ?exch ?type WHERE {
  VALUES ?site { ` + strings.Join(sites, " ") + ` }
  ?item wdt:P856 ?site .
  OPTIONAL { ?item wdt:P1128 ?emp }
  OPTIONAL { ?item p:P2139/psv:P2139 [ wikibase:quantityAmount ?rev ; wikibase:quantityUnit ?unit ] }
  OPTIONAL { ?item wdt:P571 ?inc }
  OPTIONAL { ?item wdt:P414 ?exch }
  OPTIONAL { ?item wdt:P31 ?type }
} LIMIT 200`
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, w.Base+"?"+url.Values{"query": {query}, "format": {"json"}}.Encode(), nil)
	if err != nil {
		return out, false
	}
	req.Header.Set("User-Agent", w.UserAgent)
	req.Header.Set("Accept", "application/sparql-results+json")
	resp, err := w.Client.Do(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		if resp != nil {
			_ = resp.Body.Close()
		}
		// An unreachable service is left alone for a while rather than slowing every read.
		w.mu.Lock()
		if w.failures++; w.failures >= 3 {
			w.pausedTil, w.failures = time.Now().Add(10*time.Minute), 0
		}
		w.mu.Unlock()
		return out, false
	}
	defer func() { _ = resp.Body.Close() }()
	w.mu.Lock()
	w.failures = 0
	w.mu.Unlock()
	var body struct {
		Results struct {
			Bindings []map[string]struct {
				Value string `json:"value"`
			} `json:"bindings"`
		} `json:"results"`
	}
	if json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&body) != nil || len(body.Results.Bindings) == 0 {
		return out, false
	}
	item := func(v string) string { return v[strings.LastIndex(v, "/")+1:] }
	for _, b := range body.Results.Bindings {
		if v, ok := b["emp"]; ok {
			if n, err := strconv.ParseFloat(v.Value, 64); err == nil && int(n) > out.EmployeesMin {
				out.EmployeesMin, out.EmployeesMax, out.EmployeesSource = int(n), int(n), firmoWikidata
			}
		}
		if v, ok := b["rev"]; ok {
			if rate, known := wikidataUSD[item(b["unit"].Value)]; known {
				if n, err := strconv.ParseFloat(v.Value, 64); err == nil && int64(n*rate) > out.RevenueMin {
					out.RevenueMin = int64(n * rate)
					out.RevenueMax, out.RevenueSource = out.RevenueMin, firmoWikidata
				}
			}
		}
		if v, ok := b["inc"]; ok && len(v.Value) >= 4 && out.Founded == 0 {
			if y, err := strconv.Atoi(strings.TrimPrefix(v.Value, "+")[:4]); err == nil && y > 1000 {
				out.Founded, out.FoundedSource = y, firmoWikidata
			}
		}
		if _, ok := b["exch"]; ok {
			out.CompanyType, out.CompanyTypeSource = models.CompanyTypePublic, firmoWikidata
		} else if t := wikidataType[item(b["type"].Value)]; t != "" && out.CompanyType != models.CompanyTypePublic {
			out.CompanyType, out.CompanyTypeSource = t, firmoWikidata
		}
	}
	return out, true
}

var (
	// "25 employees", "50+ medewerkers", "meer dan 200 werknemers", "120 Mitarbeiter".
	employeesText = regexp.MustCompile(`(?i)(more than|over|ruim|meer dan|mehr als|über)?\s*(\d{1,3}(?:[.,]\d{3})+|\d{1,6})\s*(\+)?\s*(?:fte|full-time employees|employees|staff members|people work|medewerkers|werknemers|personeelsleden|collega's|mitarbeiter(?:innen)?|mitarbeitende|beschäftigte)\b`)
	// "a team of 12", "een team van 8".
	teamText = regexp.MustCompile(`(?i)\b(?:team of|team van|team von|team aus)\s+(\d{1,4})\b`)
	// "founded in 1998", "sinds 1987", "est. 2004", "gegründet 1972".
	foundedText = regexp.MustCompile(`(?i)\b(?:founded|established|est\.|opgericht|gegründet|gegr\.|sinds|since|seit)\s*(?:in|im)?\s*((?:1[6-9]|20)\d{2})\b`)
	// JSON-LD on the home page.
	// The crawler keeps home page markup lowercased, so these match either case.
	ldEmployees = regexp.MustCompile(`(?i)"numberOfEmployees"\s*:\s*(\{[^}]*\}|"?\d+"?)`)
	ldValue     = regexp.MustCompile(`(?i)"(value|minValue|maxValue)"\s*:\s*"?(\d+)"?`)
	ldFounded   = regexp.MustCompile(`(?i)"foundingDate"\s*:\s*"((?:1[6-9]|20)\d{2})`)
	// Legal-form suffixes and words, most telling first.
	legalForms = []struct {
		re  *regexp.Regexp
		typ string
	}{
		{regexp.MustCompile(`(?i)\beenmanszaak\b`), models.CompanyTypeSelfEmployed},
		{regexp.MustCompile(`(?i)\b(?:v\.o\.f\.|vof|vennootschap onder firma|maatschap|c\.v\.|commanditaire vennootschap|llp|gbr|ohg)\b`), models.CompanyTypePartnership},
		{regexp.MustCompile(`(?i)\b(?:stichting|vereniging|e\.v\.|non-profit|nonprofit|not-for-profit|registered charity|anbi)\b`), models.CompanyTypeNonprofit},
		{regexp.MustCompile(`\b(?:N\.V\.|PLC|plc|S\.A\.)(?:\W|$)`), models.CompanyTypePublic},
		{regexp.MustCompile(`\b(?:B\.V\.|BV|GmbH|Ltd\.?|Limited|LLC|S\.r\.l\.|SARL|BVBA|Pty Ltd)(?:\W|$)`), models.CompanyTypePrivate},
	}
	// Just before a head count: it is about someone else's company ("companies with 50 employees", "10-500").
	employeesNotOurs = regexp.MustCompile(`(?i)(?:(?:compan(?:y|ies)|bedrijven|bedrijf|organisaties|organi[sz]ations?|business(?:es)?|firms?|klanten|clients|customers|unternehmen|firmen|smes?|mkb'?s?)\s+(?:with|met|mit|van|of|tot|up to|bis)|\bfor|\bvoor|\bfür|\bup to|\btot|\bbis|[-–])\s*$`)
)

// Legal forms as the KvK names them.
func kvkCompanyType(form string) string {
	f := strings.ToLower(form)
	switch {
	case f == "":
		return ""
	case strings.Contains(f, "eenmanszaak"):
		return models.CompanyTypeSelfEmployed
	case strings.Contains(f, "onder firma"), strings.Contains(f, "commanditaire"), strings.Contains(f, "maatschap"):
		return models.CompanyTypePartnership
	case strings.Contains(f, "stichting"), strings.Contains(f, "vereniging"), strings.Contains(f, "kerkgenootschap"):
		return models.CompanyTypeNonprofit
	case strings.Contains(f, "naamloze"):
		return models.CompanyTypePublic
	case strings.Contains(f, "publiekrechtelijke"):
		return models.CompanyTypeGovernment
	}
	return models.CompanyTypePrivate
}

func parseCount(s string) int {
	n, err := strconv.Atoi(strings.NewReplacer(".", "", ",", "").Replace(s))
	if err != nil {
		return 0
	}
	return n
}

// siteFirmographics reads what a company's own pages say about its size,
// founding year and legal form.
func siteFirmographics(home string, pages []ReadPage, people int, year int) models.LeadFirmographics {
	var f models.LeadFirmographics
	if m := ldEmployees.FindStringSubmatch(home); m != nil {
		vals := map[string]int{}
		for _, v := range ldValue.FindAllStringSubmatch(m[1], -1) {
			vals[strings.ToLower(v[1])] = parseCount(v[2])
		}
		if len(vals) == 0 {
			vals["value"] = parseCount(strings.Trim(m[1], `"`))
		}
		switch {
		case vals["value"] > 0:
			f.EmployeesMin, f.EmployeesMax = vals["value"], vals["value"]
		case vals["minvalue"] > 0 || vals["maxvalue"] > 0:
			f.EmployeesMin, f.EmployeesMax = vals["minvalue"], vals["maxvalue"]
		}
		if f.EmployeesMin > 0 || f.EmployeesMax > 0 {
			f.EmployeesSource = firmoWebsite
		}
	}
	if m := ldFounded.FindStringSubmatch(home); m != nil {
		f.Founded, _ = strconv.Atoi(m[1])
		f.FoundedSource = firmoWebsite
	}
	for _, p := range pages {
		text := p.Title + " " + p.Text
		if f.EmployeesSource == "" {
			for _, loc := range employeesText.FindAllStringSubmatchIndex(text, -1) {
				if employeesNotOurs.MatchString(text[max(loc[0]-40, 0):loc[0]]) {
					continue
				}
				n := parseCount(text[loc[4]:loc[5]])
				if n < 1 || n > 2_000_000 || (n >= 1900 && n <= 2100 && !strings.ContainsAny(text[loc[4]:loc[5]], ".,")) {
					continue
				}
				f.EmployeesMin, f.EmployeesMax, f.EmployeesSource = n, n, firmoWebsite
				if loc[2] >= 0 || loc[6] >= 0 {
					f.EmployeesMax = 0
				}
				break
			}
		}
		if f.EmployeesSource == "" {
			if m := teamText.FindStringSubmatch(text); m != nil {
				if n := parseCount(m[1]); n > 0 {
					f.EmployeesMin, f.EmployeesMax, f.EmployeesSource = n, n, firmoWebsite
				}
			}
		}
		if f.Founded == 0 {
			if m := foundedText.FindStringSubmatch(text); m != nil {
				if y, _ := strconv.Atoi(m[1]); y <= year {
					f.Founded, f.FoundedSource = y, firmoWebsite
				}
			}
		}
	}
	if f.CompanyType == "" {
		var all strings.Builder
		for _, p := range pages {
			all.WriteString(p.Text + " ")
		}
	forms:
		for _, lf := range legalForms {
			if lf.re.MatchString(all.String()) {
				f.CompanyType, f.CompanyTypeSource = lf.typ, firmoWebsite
				break forms
			}
		}
	}
	// People named on the site are a floor when nothing says more.
	if f.EmployeesSource == "" && people > 0 {
		f.EmployeesMin, f.EmployeesSource = people, firmoTeamPage
	}
	return f
}

// Revenue per employee used to estimate a range from a head count, in US
// dollars a year. Deliberately wide: it says what is plausible, not what is.
const (
	revenuePerEmployeeLow  = 60_000
	revenuePerEmployeeHigh = 250_000
)

// estimateRevenue fills a revenue range from the head count when no source gave one.
func estimateRevenue(f *models.LeadFirmographics) {
	if f.RevenueSource != "" || f.EmployeesMin <= 0 {
		return
	}
	f.RevenueMin = int64(f.EmployeesMin) * revenuePerEmployeeLow
	if f.EmployeesMax > 0 {
		f.RevenueMax = int64(f.EmployeesMax) * revenuePerEmployeeHigh
	}
	f.RevenueSource = firmoEstimate
}

// merge fills what a is missing from b.
func mergeFirmographics(a *models.LeadFirmographics, b models.LeadFirmographics) {
	if a.EmployeesSource == "" || (a.EmployeesSource == firmoTeamPage && b.EmployeesSource != "") {
		if b.EmployeesSource != "" {
			a.EmployeesMin, a.EmployeesMax, a.EmployeesSource = b.EmployeesMin, b.EmployeesMax, b.EmployeesSource
		}
	}
	if a.RevenueSource == "" && b.RevenueSource != "" {
		a.RevenueMin, a.RevenueMax, a.RevenueSource = b.RevenueMin, b.RevenueMax, b.RevenueSource
	}
	if a.Founded == 0 && b.Founded != 0 {
		a.Founded, a.FoundedSource = b.Founded, b.FoundedSource
	}
	if a.CompanyType == "" && b.CompanyType != "" {
		a.CompanyType, a.CompanyTypeSource = b.CompanyType, b.CompanyTypeSource
	}
}

// applyFirmographics works out the company facts after a site read, most
// authoritative source first: the KvK, Wikidata, then the site itself.
func (s *Service) applyFirmographics(ctx context.Context, l *models.Lead, res *CrawlResult, kvk *KvKProfile) {
	f := &models.LeadFirmographics{}
	if kvk != nil {
		k := models.LeadFirmographics{}
		if kvk.Employees > 0 {
			k.EmployeesMin, k.EmployeesMax, k.EmployeesSource = kvk.Employees, kvk.Employees, firmoKvK
		}
		if kvk.Founded > 0 {
			k.Founded, k.FoundedSource = kvk.Founded, firmoKvK
		}
		if t := kvkCompanyType(kvk.LegalForm); t != "" {
			k.CompanyType, k.CompanyTypeSource = t, firmoKvK
		}
		mergeFirmographics(f, k)
	}
	if d, ok := s.directoryFacts(ctx, l); ok {
		mergeFirmographics(f, d)
	}
	if s.Wikidata != nil && l.Domain != "" {
		if w, ok := s.Wikidata.Company(ctx, l.Domain); ok {
			mergeFirmographics(f, w)
		}
	}
	if res.Site.Reachable {
		mergeFirmographics(f, siteFirmographics(res.HomeHTML, res.Pages, len(res.People), time.Now().Year()))
	}
	if old := l.Site.Firmographics; old != nil {
		prior := *old
		// An estimate is redone from the new head count rather than kept.
		if prior.RevenueSource == firmoEstimate {
			prior.RevenueMin, prior.RevenueMax, prior.RevenueSource = 0, 0, ""
		}
		mergeFirmographics(f, prior)
	}
	estimateRevenue(f)
	l.Site.Firmographics = f
	s.matchICP(ctx, l)
}

// matchICP compares a lead to the workspace's company filters.
func (s *Service) matchICP(ctx context.Context, l *models.Lead) {
	if s.CompanyFilter == nil || l.Site.Firmographics == nil {
		return
	}
	filter, _ := s.CompanyFilter(ctx, l.OrganizationID)
	f := l.Site.Firmographics
	f.ICPMatch, f.ICPMisses, f.ICPUnconfirmed = MatchICP(l.Site, filter)
}

// MatchICP says whether a company is inside the company filters, outside
// them (with why) or unknown because a fact it filters on was not found.
// With no filter set it is empty.
func MatchICP(site models.LeadSite, c models.ICPCompanyFilter) (match models.LeadICPMatch, misses, unconfirmed []string) {
	if !c.Active() {
		return "", nil, nil
	}
	f := site.Firmographics
	if f == nil {
		f = &models.LeadFirmographics{}
	}
	// rng compares a known range [lo, hi] (hi 0 = open) with the filter [min, max].
	rng := func(lo, hi, minV, maxV int64, known bool, miss, what string) {
		if minV == 0 && maxV == 0 {
			return
		}
		switch {
		case !known:
			unconfirmed = append(unconfirmed, what+" not found")
		case (maxV > 0 && lo > maxV) || (minV > 0 && hi > 0 && hi < minV):
			misses = append(misses, miss)
		case lo >= minV && (maxV == 0 || (hi > 0 && hi <= maxV)):
		default:
			unconfirmed = append(unconfirmed, what+" only partly known")
		}
	}
	rng(int64(f.EmployeesMin), int64(f.EmployeesMax), int64(c.EmployeesMin), int64(c.EmployeesMax), f.EmployeesSource != "",
		fmt.Sprintf("%s employees", rangeLabel(int64(f.EmployeesMin), int64(f.EmployeesMax), "")), "company size")
	rng(f.RevenueMin, f.RevenueMax, c.RevenueMin, c.RevenueMax, f.RevenueSource != "",
		fmt.Sprintf("%s revenue", rangeLabel(f.RevenueMin, f.RevenueMax, "$")), "revenue")
	if c.FoundedMin > 0 || c.FoundedMax > 0 {
		switch {
		case f.Founded == 0:
			unconfirmed = append(unconfirmed, "founding year not found")
		case (c.FoundedMin > 0 && f.Founded < c.FoundedMin) || (c.FoundedMax > 0 && f.Founded > c.FoundedMax):
			misses = append(misses, fmt.Sprintf("founded %d", f.Founded))
		}
	}
	if len(c.CompanyTypes) > 0 {
		switch {
		case f.CompanyType == "":
			unconfirmed = append(unconfirmed, "company type not found")
		case !slices.Contains(c.CompanyTypes, f.CompanyType):
			misses = append(misses, strings.ReplaceAll(f.CompanyType, "_", " "))
		}
	}
	if len(c.Technologies) > 0 {
		hit := false
		for _, want := range c.Technologies {
			for _, have := range append([]string{site.Platform}, site.Tech...) {
				if have != "" && strings.Contains(strings.ToLower(have), strings.ToLower(want)) {
					hit = true
				}
			}
		}
		switch {
		case hit:
		case !site.Reachable:
			unconfirmed = append(unconfirmed, "technologies not read")
		default:
			misses = append(misses, "none of the technologies")
		}
	}
	// A company the search found for the profile matches unless a known fact
	// rules it out; facts not found are listed, and rule it out only when the
	// profile asks for proven matches.
	switch {
	case len(misses) > 0:
		return models.LeadICPOutside, misses, unconfirmed
	case len(unconfirmed) > 0 && c.ExcludeUnknown:
		return models.LeadICPOutside, []string{"not enough known"}, unconfirmed
	}
	return models.LeadICPMatches, nil, unconfirmed
}

func rangeLabel(lo, hi int64, unit string) string {
	n := func(v int64) string {
		switch {
		case v >= 1_000_000_000:
			return unit + strconv.FormatFloat(float64(v)/1e9, 'f', -1, 64) + "B"
		case v >= 1_000_000:
			return unit + strconv.FormatFloat(float64(v)/1e6, 'f', 1, 64) + "M"
		case v >= 10_000 && unit != "":
			return unit + strconv.FormatInt(v/1000, 10) + "K"
		}
		return unit + strconv.FormatInt(v, 10)
	}
	switch {
	case hi == 0:
		return n(lo) + "+"
	case lo == hi:
		return n(lo)
	}
	return n(lo) + " to " + n(hi)
}

// excludedTitle reports whether a person's title has a word the workspace rules out.
func excludedTitle(p models.LeadPerson, words []string) bool {
	title := strings.ToLower(p.Title)
	if title == "" {
		return false
	}
	for _, w := range words {
		if w = strings.ToLower(strings.TrimSpace(w)); w != "" && strings.Contains(title, w) {
			return true
		}
	}
	return false
}

// companyFilter is the workspace's company filters, for sources that filter by them.
func (s *Service) companyFilter(ctx context.Context, orgID uuid.UUID) models.ICPCompanyFilter {
	if s == nil || s.CompanyFilter == nil {
		return models.ICPCompanyFilter{}
	}
	f, _ := s.CompanyFilter(ctx, orgID)
	return f
}

// excludeTitles is the workspace's ruled-out title words, if any.
func (s *Service) excludeTitles(ctx context.Context, orgID uuid.UUID) []string {
	if s == nil || s.CompanyFilter == nil {
		return nil
	}
	_, words := s.CompanyFilter(ctx, orgID)
	return words
}

// RematchICP re-reads every enriched lead in a workspace against its current
// company filters, after they change. Bounded; runs in the background.
func (s *Service) RematchICP(ctx context.Context, orgID uuid.UUID) {
	if s.CompanyFilter == nil || s.Repo == nil {
		return
	}
	const page, most = 500, 20000
	for offset := 0; offset < most; offset += page {
		leads, _, err := s.Repo.ListLeads(ctx, orgID, nil, models.LeadSortName, page, offset)
		if err != nil || len(leads) == 0 {
			return
		}
		for i := range leads {
			l := &leads[i]
			if l.Site.CheckedAt == nil {
				continue
			}
			if l.Site.Firmographics == nil {
				l.Site.Firmographics = &models.LeadFirmographics{}
			}
			before, beforeMisses := l.Site.Firmographics.ICPMatch, strings.Join(l.Site.Firmographics.ICPMisses, "|")
			s.matchICP(ctx, l)
			if l.Site.Firmographics.ICPMatch == before && strings.Join(l.Site.Firmographics.ICPMisses, "|") == beforeMisses {
				continue
			}
			if err := s.Repo.SaveSite(ctx, orgID, l.ID, l.Site); err != nil {
				return
			}
		}
		if len(leads) < page {
			return
		}
	}
}
