package leadfinder

import (
	"context"
	"errors"
	"net/url"
	"strconv"
	"strings"

	"github.com/warmbly/warmbly/internal/models"
)

// KeylessWebSource is the web search source when no SearXNG container runs:
// company websites from DuckDuckGo, then Mojeek, without a key. Each page asks
// the question a different way, since these engines return one page.
type KeylessWebSource struct{ K *KeylessSearch }

func (k KeylessWebSource) ID() models.LeadProvider { return models.LeadProviderSearXNG }

// keylessPhrasings ask for companies' own sites, one page each; "best" or "directory" wording brings list pages.
var keylessPhrasings = []string{"%s", "%s company", "%s contact", "local %s", "%s services", "%s official website", "%s about us", "%s near me"}

func (k KeylessWebSource) Search(ctx context.Context, q Query) (*Page, error) {
	text := queryText(q)
	if text == "" {
		return nil, errors.New("type what to search for")
	}
	page, _ := strconv.Atoi(q.Cursor)
	if page < 0 || page >= len(keylessPhrasings) {
		return &Page{}, nil
	}
	ask := strings.Replace(keylessPhrasings[page], "%s", text, 1)
	if where := strings.TrimSpace(strings.Split(q.Location, ",")[0]); where != "" {
		ask += " " + where
	} else if q.Country != "" {
		ask += " " + CountryName(q.Country)
	}
	results, err := k.K.Search(ctx, ask, 30)
	if err != nil && len(results) == 0 {
		return nil, err
	}
	c := areaCenter(q.Area)
	if q.Area.Bounds == WorldArea.Bounds {
		c = models.LatLng{}
	}
	seen := map[string]bool{}
	var leads []models.Lead
	for _, r := range results {
		u, err := url.Parse(r.URL)
		if err != nil || u.Hostname() == "" {
			continue
		}
		domain := registrable(u.Hostname())
		skip := domain == "" || seen[domain] || listResult(r.Title, u.Hostname(), text)
		for _, h := range skipHosts {
			if strings.Contains(u.Hostname(), h) {
				skip = true
			}
		}
		if skip {
			continue
		}
		seen[domain] = true
		name := webLeadName(r.Title, domain, text, firstNonEmpty(strings.Split(q.Location, ",")[0], CountryName(q.Country)))
		leads = append(leads, models.Lead{Provider: models.LeadProviderSearXNG, ExternalID: domain, Name: name,
			Website: u.Scheme + "://" + u.Host + "/", Domain: domain, Description: r.Snippet, Latitude: c.Lat, Longitude: c.Lng,
			Country: strings.ToUpper(q.Country), Socials: map[string]string{}})
	}
	next := ""
	if page+1 < len(keylessPhrasings) {
		next = strconv.Itoa(page + 1)
	}
	return &Page{Leads: leads, NextCursor: next}, nil
}
