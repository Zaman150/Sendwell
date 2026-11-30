package leadfinder

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"github.com/warmbly/warmbly/internal/models"
)

// --- Hiring companies through a JobSpy API sidecar (jobspy-api, MIT) ----------

// JobsSidecar finds companies that are hiring: it searches job boards
// (LinkedIn, Indeed, Glassdoor, Google, ZipRecruiter and others) through a
// jobspy-api container and turns the postings into one lead per company.
// Scraping job boards may breach their terms; the operator decides whether to
// run it.
type JobsSidecar struct {
	BaseURL string
	APIKey  string
	Sites   string
	// HoursOld keeps postings from the last this many hours; 0 is any age.
	HoursOld int
	Client   *http.Client
}

// NewJobsSidecar returns the source for a jobspy-api container.
func NewJobsSidecar(base, apiKey, sites string, hoursOld int) *JobsSidecar {
	if strings.TrimSpace(sites) == "" {
		sites = "indeed,linkedin,glassdoor,google"
	}
	return &JobsSidecar{BaseURL: strings.TrimRight(base, "/"), APIKey: strings.TrimSpace(apiKey), Sites: sites, HoursOld: hoursOld, Client: providerHTTP}
}

func (j *JobsSidecar) ID() models.LeadProvider { return models.LeadProviderJobs }

// jobsPageSize is the postings asked for per page; companies are fewer.
const jobsPageSize = 50

// indeedCountries maps a country as a place label ends ("Amsterdam, Nederland") to the name Indeed expects.
var indeedCountries = map[string]string{"nederland": "netherlands", "netherlands": "netherlands", "the netherlands": "netherlands",
	"belgië": "belgium", "belgie": "belgium", "belgium": "belgium", "belgique": "belgium", "deutschland": "germany", "germany": "germany",
	"united kingdom": "uk", "uk": "uk", "england": "uk", "united states": "usa", "united states of america": "usa", "usa": "usa",
	"france": "france", "españa": "spain", "spain": "spain", "italia": "italy", "italy": "italy", "ireland": "ireland", "österreich": "austria",
	"austria": "austria", "schweiz": "switzerland", "switzerland": "switzerland", "canada": "canada", "australia": "australia",
	"pakistan": "pakistan", "india": "india", "polska": "poland", "poland": "poland", "portugal": "portugal", "sverige": "sweden", "sweden": "sweden"}

// indeedCountry is Indeed's name for the country a place label ends with; empty when unknown.
func indeedCountry(label string) string {
	parts := strings.Split(label, ",")
	return indeedCountries[strings.ToLower(strings.TrimSpace(parts[len(parts)-1]))]
}

func (j *JobsSidecar) Search(ctx context.Context, q Query) (*Page, error) {
	term := queryText(q)
	if term == "" {
		return nil, errors.New("type a job title or skill, e.g. marketing manager")
	}
	offset, _ := strconv.Atoi(q.Cursor)
	v := url.Values{"search_term": {term}, "results_wanted": {strconv.Itoa(jobsPageSize)}, "offset": {strconv.Itoa(offset)},
		"description_format": {"markdown"}, "format": {"json"}}
	for _, s := range strings.Split(j.Sites, ",") {
		if s = strings.TrimSpace(s); s != "" {
			v.Add("site_name", s)
		}
	}
	loc := strings.TrimSpace(q.Location)
	if loc == "" && q.Country != "" {
		loc = CountryName(q.Country)
	}
	if loc != "" {
		v.Set("location", loc)
	}
	if c := indeedCountry(loc); c != "" {
		v.Set("country_indeed", c)
	}
	if j.HoursOld > 0 {
		v.Set("hours_old", strconv.Itoa(j.HoursOld))
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, j.BaseURL+"/api/v1/search_jobs?"+v.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	if j.APIKey != "" {
		req.Header.Set("x-api-key", j.APIKey)
	}
	resp, err := j.Client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("the job search sidecar did not answer: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, statusErr(resp.StatusCode)
	}
	var body struct {
		Jobs []map[string]any `json:"jobs"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 32<<20)).Decode(&body); err != nil {
		return nil, errors.New("the job search sidecar answered with something unreadable")
	}
	leads := jobsToLeads(body.Jobs, areaCenter(q.Area), q.Location)
	next := ""
	if len(body.Jobs) >= jobsPageSize {
		next = strconv.Itoa(offset + jobsPageSize)
	}
	return &Page{Leads: leads, NextCursor: next}, nil
}

// field reads a posting's value by its lowercase name; the API has used both cases.
func field(job map[string]any, name string) string {
	for k, v := range job {
		if strings.EqualFold(k, name) {
			switch t := v.(type) {
			case string:
				return strings.TrimSpace(t)
			case float64:
				return strconv.FormatFloat(t, 'f', -1, 64)
			case []any:
				var parts []string
				for _, p := range t {
					if s, ok := p.(string); ok && strings.TrimSpace(s) != "" {
						parts = append(parts, strings.TrimSpace(s))
					}
				}
				return strings.Join(parts, ",")
			}
		}
	}
	return ""
}

// jobsToLeads groups postings by company: one lead per company, naming what it hires for.
func jobsToLeads(jobs []map[string]any, at models.LatLng, location string) []models.Lead {
	type company struct {
		lead   models.Lead
		titles []string
		boards map[string]bool
		newest string
	}
	byKey := map[string]*company{}
	var order []string
	for _, job := range jobs {
		name := field(job, "company")
		if name == "" || strings.EqualFold(name, "nan") {
			continue
		}
		site := field(job, "company_url_direct")
		domain := ""
		if u, err := url.Parse(normalizeSiteURL(site)); err == nil && u.Host != "" && !jobBoardHost(u.Hostname()) {
			domain = strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
			site = u.Scheme + "://" + u.Host + "/"
		} else {
			site = ""
		}
		// Postings group by company name; a website any of them names becomes the lead's id.
		key := "company:" + normName(name)
		c, ok := byKey[key]
		if ok && c.lead.Domain == "" && domain != "" {
			c.lead.Website, c.lead.Domain, c.lead.ExternalID = site, domain, domain
		}
		if !ok {
			ext := key
			if domain != "" {
				ext = domain
			}
			c = &company{boards: map[string]bool{}, lead: models.Lead{Provider: models.LeadProviderJobs, ExternalID: ext, Name: name,
				Website: site, Domain: domain, Latitude: at.Lat, Longitude: at.Lng, Socials: map[string]string{}}}
			c.lead.Category = field(job, "company_industry")
			c.lead.City = firstNonEmpty(field(job, "city"), location)
			byKey[key] = c
			order = append(order, key)
		}
		if cu := field(job, "company_url"); strings.Contains(cu, "linkedin.com/company") && c.lead.Socials["linkedin"] == "" {
			c.lead.Socials["linkedin"] = cu
		}
		if c.lead.Category == "" {
			c.lead.Category = field(job, "company_industry")
		}
		if t := field(job, "title"); t != "" && len(c.titles) < 6 {
			c.titles = append(c.titles, t)
		}
		if b := field(job, "site"); b != "" {
			c.boards[b] = true
		}
		if d := field(job, "date_posted"); d > c.newest {
			c.newest = d
		}
		for _, e := range strings.Split(field(job, "emails"), ",") {
			if e = acceptEmail(e); e != "" {
				c.lead.Emails = append(c.lead.Emails, models.LeadEmail{Email: e, Source: "job_post", URL: field(job, "job_url"),
					DomainMatch: emailDomainMatches(e, domain)})
			}
		}
	}
	out := make([]models.Lead, 0, len(order))
	for _, k := range order {
		c := byKey[k]
		boards := make([]string, 0, len(c.boards))
		for b := range c.boards {
			boards = append(boards, b)
		}
		sort.Strings(boards)
		desc := "Hiring: " + strings.Join(c.titles, "; ")
		if len(boards) > 0 {
			desc += " (" + strings.Join(boards, ", ")
			if c.newest != "" {
				desc += ", newest " + c.newest
			}
			desc += ")"
		}
		c.lead.Description = desc
		if len(c.lead.Emails) > 0 {
			c.lead.Email = c.lead.Emails[0].Email
		}
		out = append(out, c.lead)
	}
	return out
}

func jobBoardHost(h string) bool {
	h = strings.ToLower(h)
	for _, b := range []string{"linkedin.com", "indeed.", "glassdoor.", "ziprecruiter.", "google.", "bayt.com", "naukri.com", "monster.", "werk.nl", "nationalevacaturebank.nl"} {
		if strings.Contains(h, b) {
			return true
		}
	}
	return false
}

// jobsHoursDefault is how recent a posting must be when not configured: two weeks.
const jobsHoursDefault = 14 * 24

func jobsHours(s string) int {
	if n, err := strconv.Atoi(strings.TrimSpace(s)); err == nil && n >= 0 {
		return n
	}
	return jobsHoursDefault
}

func init() {
	providerMeta[models.LeadProviderJobs] = ProviderInfo{
		Name: "Hiring companies (job boards)",
		Description: "Companies with open jobs matching what you type (a job title or skill), from LinkedIn, Indeed, Glassdoor and Google Jobs " +
			"through a JobSpy container you run. Free; scraping job boards may break their terms. Results have no map position.",
		PageSize: jobsPageSize, MaxPages: 10,
		Fields: []string{"name", "website", "category", "description"},
	}
}

// ParseDepth reads LEAD_FINDER_GMAPS_DEPTH; 0 (the default of 5) when unset or not a number.
func ParseDepth(s string) int {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || n < 0 {
		return 0
	}
	return n
}
