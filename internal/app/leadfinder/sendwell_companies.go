package leadfinder

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/warmbly/warmbly/internal/models"
	"github.com/warmbly/warmbly/internal/repository"
)

// Sources that find companies without a location: the company directory
// loaded on this instance, GLEIF's index of legal entities and Wikidata. They
// search by words and an optional country, and their leads have no position.

// CompanyDirectory is the instance's imported company directory.
type CompanyDirectory interface {
	Search(ctx context.Context, q repository.DirectoryQuery) ([]repository.DirectoryCompany, error)
	Get(ctx context.Context, source, id string) (*repository.DirectoryCompany, error)
	HasRows(ctx context.Context) (bool, error)
}

// WorldArea is the area a location-free search is stored with.
var WorldArea = models.LeadArea{Kind: models.LeadAreaBBox, Bounds: models.LeadBounds{South: -90, West: -180, North: 90, East: 180}}

// locationFree reports whether a source searches without an area.
func locationFree(id models.LeadProvider) bool {
	switch id {
	case models.LeadProviderDirectory, models.LeadProviderGLEIF, models.LeadProviderWikidata, models.LeadProviderSearXNG, models.LeadProviderJobs:
		return true
	}
	return false
}

// legalSuffixes restores the usual casing of legal forms after titleCase.
var legalSuffixes = strings.NewReplacer(
	" Gmbh ", " GmbH ", " B.v. ", " B.V. ", " N.v. ", " N.V. ", " Bv ", " BV ", " Nv ", " NV ", " Llc ", " LLC ", " Ag ", " AG ", " Sa ", " SA ", " Plc ", " PLC ", " Vof ", " VOF ", " V.o.f. ", " V.O.F. ", " Ug ", " UG ", " Srl ", " SRL ", " Bvba ", " BVBA ")

// titleCase capitalises a lowercased dataset value ("acme software gmbh" to "Acme Software GmbH").
func titleCase(s string) string {
	if s != strings.ToLower(s) {
		return s
	}
	return strings.TrimSpace(legalSuffixes.Replace(titleWords(s) + " "))
}

func titleWords(s string) string {
	up := true
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) {
			if up {
				up = false
				return unicode.ToUpper(r)
			}
			return r
		}
		up = r == ' ' || r == '-' || r == '(' || r == '/'
		return r
	}, s)
}

// --- the company directory ---------------------------------------------------

// directoryAvailability caches whether the directory has rows.
type directoryAvailability struct {
	mu      sync.Mutex
	ok      bool
	checked time.Time
}

func (s *Service) directoryReady() bool {
	if s.Directory == nil {
		return false
	}
	s.dirAvail.mu.Lock()
	defer s.dirAvail.mu.Unlock()
	if !s.dirAvail.checked.IsZero() && time.Since(s.dirAvail.checked) < 5*time.Minute {
		return s.dirAvail.ok
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ok, err := s.Directory.HasRows(ctx)
	s.dirAvail.ok, s.dirAvail.checked = err == nil && ok, time.Now()
	return s.dirAvail.ok
}

// DirectorySource searches the imported company directory.
type DirectorySource struct{ Dir CompanyDirectory }

func (d DirectorySource) ID() models.LeadProvider { return models.LeadProviderDirectory }

const directoryPage = 100

func (d DirectorySource) Search(ctx context.Context, q Query) (*Page, error) {
	offset, _ := strconv.Atoi(q.Cursor)
	c := q.Companies
	rows, err := d.Dir.Search(ctx, repository.DirectoryQuery{Text: queryText(q), CountryCode: q.Country,
		EmployeesMin: c.EmployeesMin, EmployeesMax: c.EmployeesMax, FoundedMin: c.FoundedMin, FoundedMax: c.FoundedMax,
		Limit: directoryPage, Offset: offset})
	if err != nil {
		return nil, err
	}
	leads := make([]models.Lead, 0, len(rows))
	for _, r := range rows {
		leads = append(leads, directoryLead(r))
	}
	next := ""
	if len(rows) == directoryPage {
		next = strconv.Itoa(offset + directoryPage)
	}
	return &Page{Leads: leads, NextCursor: next}, nil
}

func directoryLead(r repository.DirectoryCompany) models.Lead {
	l := models.Lead{Provider: models.LeadProviderDirectory, ExternalID: r.Source + ":" + r.SourceID, Name: titleCase(r.Name),
		Category: titleCase(r.Industry), City: titleCase(r.Locality), Region: titleCase(r.Region), Country: r.CountryCode,
		Socials: map[string]string{}}
	if r.Domain != "" {
		l.Domain = strings.TrimPrefix(strings.ToLower(r.Domain), "www.")
		l.Website = "https://" + l.Domain + "/"
	}
	if r.LinkedInURL != "" {
		li := r.LinkedInURL
		if !strings.Contains(li, "://") {
			li = "https://www." + strings.TrimPrefix(li, "www.")
		}
		l.Socials["linkedin"] = li
	}
	var facts []string
	if r.SizeMin != nil || r.SizeMax != nil {
		facts = append(facts, rangeLabel(int64(deref(r.SizeMin)), int64(deref(r.SizeMax)), "")+" employees")
	}
	if r.Founded != nil && *r.Founded > 0 {
		facts = append(facts, "founded "+strconv.Itoa(*r.Founded))
	}
	l.Description = strings.Join(facts, " · ")
	return l
}

func deref(p *int) int {
	if p == nil {
		return 0
	}
	return *p
}

// directoryFacts is what the directory knows about a lead it supplied.
func (s *Service) directoryFacts(ctx context.Context, l *models.Lead) (models.LeadFirmographics, bool) {
	if s.Directory == nil || l.Provider != models.LeadProviderDirectory {
		return models.LeadFirmographics{}, false
	}
	src, id, ok := strings.Cut(l.ExternalID, ":")
	if !ok {
		return models.LeadFirmographics{}, false
	}
	r, err := s.Directory.Get(ctx, src, id)
	if err != nil || r == nil {
		return models.LeadFirmographics{}, false
	}
	var f models.LeadFirmographics
	if r.SizeMin != nil || r.SizeMax != nil {
		f.EmployeesMin, f.EmployeesMax, f.EmployeesSource = deref(r.SizeMin), deref(r.SizeMax), firmoDataset
	}
	if r.Founded != nil && *r.Founded > 0 {
		f.Founded, f.FoundedSource = *r.Founded, firmoDataset
	}
	return f, true
}

// --- GLEIF ------------------------------------------------------------------

// GLEIFBase is the Global LEI index API; free, no key.
const GLEIFBase = "https://api.gleif.org/api/v1"

// GLEIFSource searches registered legal entities by name and country.
type GLEIFSource struct {
	Base   string
	Client *http.Client
}

func (g GLEIFSource) ID() models.LeadProvider { return models.LeadProviderGLEIF }

func (g GLEIFSource) Search(ctx context.Context, q Query) (*Page, error) {
	text := queryText(q)
	if text == "" {
		return nil, errors.New("type a word in the company name, e.g. bakkerij")
	}
	page := 1
	if n, err := strconv.Atoi(q.Cursor); err == nil && n > 1 {
		page = n
	}
	v := url.Values{"filter[fulltext]": {text}, "filter[entity.status]": {"ACTIVE"}, "page[size]": {"100"}, "page[number]": {strconv.Itoa(page)}}
	if q.Country != "" {
		v.Set("filter[entity.legalAddress.country]", q.Country)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, g.Base+"/lei-records?"+v.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.api+json")
	resp, err := g.Client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("GLEIF did not answer: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, statusErr(resp.StatusCode)
	}
	var body struct {
		Data []struct {
			ID         string `json:"id"`
			Attributes struct {
				Entity struct {
					LegalName struct {
						Name string `json:"name"`
					} `json:"legalName"`
					LegalAddress struct {
						AddressLines []string `json:"addressLines"`
						City         string   `json:"city"`
						Region       string   `json:"region"`
						Country      string   `json:"country"`
						PostalCode   string   `json:"postalCode"`
					} `json:"legalAddress"`
					LegalForm struct {
						Other string `json:"other"`
					} `json:"legalForm"`
					CreationDate string `json:"creationDate"`
				} `json:"entity"`
			} `json:"attributes"`
		} `json:"data"`
		Meta struct {
			Pagination struct {
				LastPage int `json:"lastPage"`
			} `json:"pagination"`
		} `json:"meta"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 16<<20)).Decode(&body); err != nil {
		return nil, errors.New("GLEIF answered with something unreadable")
	}
	leads := make([]models.Lead, 0, len(body.Data))
	for _, d := range body.Data {
		e := d.Attributes.Entity
		a := e.LegalAddress
		desc := []string{}
		if e.LegalForm.Other != "" {
			desc = append(desc, e.LegalForm.Other)
		}
		if len(e.CreationDate) >= 4 {
			desc = append(desc, "registered "+e.CreationDate[:4])
		}
		leads = append(leads, models.Lead{Provider: models.LeadProviderGLEIF, ExternalID: d.ID, Name: e.LegalName.Name,
			Address: strings.Join(append(append([]string{}, a.AddressLines...), a.PostalCode+" "+a.City), ", "), Street: strings.Join(a.AddressLines, ", "),
			City: a.City, Region: a.Region, Postcode: a.PostalCode, Country: a.Country, Description: strings.Join(desc, " · "), Socials: map[string]string{}})
	}
	next := ""
	if page < body.Meta.Pagination.LastPage {
		next = strconv.Itoa(page + 1)
	}
	return &Page{Leads: leads, NextCursor: next}, nil
}

// --- Wikidata ---------------------------------------------------------------

// WikidataSource finds companies by industry on Wikidata, with their websites.
type WikidataSource struct{ W *Wikidata }

func (w WikidataSource) ID() models.LeadProvider { return models.LeadProviderWikidata }

const wikidataPage = 100

func (w WikidataSource) Search(ctx context.Context, q Query) (*Page, error) {
	text := queryText(q)
	if text == "" {
		return nil, errors.New("type an industry, e.g. software or logistics")
	}
	offset, _ := strconv.Atoi(q.Cursor)
	leads, n, err := w.W.Companies(ctx, text, q.Country, q.Companies, offset, wikidataPage)
	if err != nil {
		return nil, err
	}
	next := ""
	// The page held a full set of companies (rows can repeat a company with several values).
	if n >= wikidataPage {
		next = strconv.Itoa(offset + wikidataPage)
	}
	return &Page{Leads: leads, NextCursor: next}, nil
}

// sparqlString quotes a value for a SPARQL string literal.
func sparqlString(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", " ", "\r", " ").Replace(s) + `"`
}

// Companies lists companies whose industry matches text, optionally in one
// country and within the company filters' size and founding years. n is how
// many rows the page had, before companies were merged.
func (w *Wikidata) Companies(ctx context.Context, text, country string, c models.ICPCompanyFilter, offset, limit int) ([]models.Lead, int, error) {
	if w == nil {
		return nil, 0, errors.New("Wikidata is turned off on this instance")
	}
	var filters strings.Builder
	// The code is matched at any rank: the Netherlands' "NL" is not truthy, the Kingdom's is.
	if country != "" {
		fmt.Fprintf(&filters, "  ?item wdt:P17 ?cty . ?cty p:P297/ps:P297 %s .\n", sparqlString(strings.ToUpper(country)))
	}
	// An unrecorded size or founding year keeps the company; the ICP check decides once it is read.
	if c.EmployeesMin > 0 || c.EmployeesMax > 0 {
		filters.WriteString("  OPTIONAL { ?item wdt:P1128 ?e0 }\n")
	}
	if c.EmployeesMin > 0 {
		fmt.Fprintf(&filters, "  FILTER(!BOUND(?e0) || ?e0 >= %d)\n", c.EmployeesMin)
	}
	if c.EmployeesMax > 0 {
		fmt.Fprintf(&filters, "  FILTER(!BOUND(?e0) || ?e0 <= %d)\n", c.EmployeesMax)
	}
	if c.FoundedMin > 0 || c.FoundedMax > 0 {
		filters.WriteString("  OPTIONAL { ?item wdt:P571 ?f0 }\n")
	}
	if c.FoundedMin > 0 {
		fmt.Fprintf(&filters, "  FILTER(!BOUND(?f0) || YEAR(?f0) >= %d)\n", c.FoundedMin)
	}
	if c.FoundedMax > 0 {
		fmt.Fprintf(&filters, "  FILTER(!BOUND(?f0) || YEAR(?f0) <= %d)\n", c.FoundedMax)
	}
	// Industries are often named "<word> industry" ("software industry"), so both forms are matched.
	industry := func(term string) string {
		return `{ SERVICE wikibase:mwapi {
    bd:serviceParam wikibase:api "EntitySearch" ; wikibase:endpoint "www.wikidata.org" ;
      mwapi:search ` + sparqlString(term) + ` ; mwapi:language "en" ; mwapi:limit "10" .
    ?industry wikibase:apiOutputItem mwapi:item .
  } }`
	}
	// The companies are picked first, in the written order (Wikidata's optimizer
	// otherwise scans every company with an industry and times out), then described.
	query := `SELECT ?item ?itemLabel ?site ?emp ?inc ?cc ?hqLabel ?industryLabel WHERE {
  { SELECT DISTINCT ?item ?site ?industry WHERE {
    hint:Query hint:optimizer "None" .
    ` + industry(text) + ` UNION ` + industry(text+" industry") + `
    ?item wdt:P452 ?industry ; wdt:P856 ?site .
` + filters.String() + `    FILTER NOT EXISTS { ?item wdt:P576 ?ended }
  } LIMIT ` + strconv.Itoa(limit) + ` OFFSET ` + strconv.Itoa(offset) + ` }
  OPTIONAL { ?item wdt:P1128 ?emp }
  OPTIONAL { ?item wdt:P571 ?inc }
  OPTIONAL { ?item wdt:P17 ?c2 . ?c2 p:P297/ps:P297 ?cc }
  OPTIONAL { ?item wdt:P159 ?hq }
  SERVICE wikibase:label { bd:serviceParam wikibase:language "en,nl,de,fr,es". }
}`
	var body struct {
		Results struct {
			Bindings []map[string]struct {
				Value string `json:"value"`
			} `json:"bindings"`
		} `json:"results"`
	}
	if err := w.sparql(ctx, query, &body); err != nil {
		return nil, 0, err
	}
	byItem := map[string]*models.Lead{}
	var order []string
	for _, b := range body.Results.Bindings {
		id := b["item"].Value
		id = id[strings.LastIndex(id, "/")+1:]
		l, ok := byItem[id]
		if !ok {
			l = &models.Lead{Provider: models.LeadProviderWikidata, ExternalID: id, Name: b["itemLabel"].Value,
				Category: b["industryLabel"].Value, City: b["hqLabel"].Value, Country: b["cc"].Value, Socials: map[string]string{}}
			if u, err := url.Parse(strings.TrimSpace(b["site"].Value)); err == nil && u.Host != "" {
				l.Website = u.Scheme + "://" + u.Host + "/"
				l.Domain = strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
			}
			byItem[id] = l
			order = append(order, id)
		}
		var facts []string
		if e := b["emp"].Value; e != "" {
			if n, err := strconv.ParseFloat(e, 64); err == nil {
				facts = append(facts, strconv.Itoa(int(n))+" employees")
			}
		}
		if inc := strings.TrimPrefix(b["inc"].Value, "+"); len(inc) >= 4 {
			facts = append(facts, "founded "+inc[:4])
		}
		if len(facts) > 0 {
			l.Description = strings.Join(facts, " · ")
		}
	}
	out := make([]models.Lead, 0, len(order))
	for _, id := range order {
		if l := byItem[id]; l.Name != "" && l.Name != id {
			out = append(out, *l)
		}
	}
	return out, len(body.Results.Bindings), nil
}

// sparql runs one query, paced like Company.
func (w *Wikidata) sparql(ctx context.Context, query string, into any) error {
	w.mu.Lock()
	at := w.next
	if now := time.Now(); at.Before(now) {
		at = now
	}
	w.next = at.Add(time.Second)
	w.mu.Unlock()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(time.Until(at)):
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, w.Base, strings.NewReader(url.Values{"query": {query}, "format": {"json"}}.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", w.UserAgent)
	req.Header.Set("Accept", "application/sparql-results+json")
	client := *w.Client
	// A query Wikidata cannot answer quickly is not worth holding a search for.
	client.Timeout = 25 * time.Second
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("Wikidata did not answer: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return statusErr(resp.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 16<<20)).Decode(into)
}

func init() {
	providerMeta[models.LeadProviderDirectory] = ProviderInfo{
		Name:        "Company database",
		Description: "Companies by industry, country, size and founding year, from the open company dataset loaded on this instance. No location needed.",
		PageSize:    directoryPage, MaxPages: 50, LocationFree: true,
		Fields: []string{"name", "website", "industry", "size", "founded", "city", "country", "linkedin"},
	}
	providerMeta[models.LeadProviderGLEIF] = ProviderInfo{
		Name:        "Company registers (GLEIF)",
		Description: "Registered legal entities by a word in their name, anywhere or in one country. Free; addresses and legal forms, websites found when read.",
		PageSize:    100, MaxPages: 20, LocationFree: true,
		Fields: []string{"name", "address", "legal form"},
	}
	providerMeta[models.LeadProviderWikidata] = ProviderInfo{
		Name:        "Wikidata",
		Description: "Companies by industry with their websites, sizes and founding years. Free; strongest on larger companies.",
		PageSize:    wikidataPage, MaxPages: 10, LocationFree: true,
		Fields: []string{"name", "website", "industry", "employees", "founded", "country"},
	}
}
