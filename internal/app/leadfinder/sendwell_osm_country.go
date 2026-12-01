package leadfinder

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/warmbly/warmbly/internal/models"
)

// Sendwell: OpenStreetMap searched by country, one state or region per page,
// so a search without a place still finds local businesses anywhere in it.

// osmRegion is one first-level subdivision of a country (a state, a province).
type osmRegion struct {
	ID   int64
	Name string
}

// osmRegionCache keeps each country's subdivisions; they barely change.
var osmRegionCache = struct {
	mu   sync.Mutex
	byCC map[string][]osmRegion
	at   map[string]time.Time
}{byCC: map[string][]osmRegion{}, at: map[string]time.Time{}}

// countryMode reports whether a query searches a whole country instead of an area.
func countryMode(q Query) bool {
	return q.Country != "" && q.Area.Bounds == WorldArea.Bounds
}

// regions lists a country's first-level subdivisions, or the country itself
// when it has none on the map.
func (p *osmProvider) regions(ctx context.Context, cc string) ([]osmRegion, error) {
	cc = strings.ToUpper(cc)
	osmRegionCache.mu.Lock()
	if r, ok := osmRegionCache.byCC[cc]; ok && time.Since(osmRegionCache.at[cc]) < 24*time.Hour {
		osmRegionCache.mu.Unlock()
		return r, nil
	}
	osmRegionCache.mu.Unlock()

	// Cheap first: provinces carry their ISO 3166-2 code ("NL-NH"), so no area
	// operation is needed; countries whose regions lack it use the boundary query.
	light := fmt.Sprintf(`[out:json][timeout:25];
rel["ISO3166-1"=%q]["admin_level"="2"];
out ids tags;
rel["ISO3166-2"~"^%s-"]["admin_level"="4"]["boundary"="administrative"];
out ids tags;`, cc, cc)
	els, err := p.hedged(ctx, light)
	if err != nil {
		return nil, err
	}
	if len(els) <= 1 {
		heavy := fmt.Sprintf(`[out:json][timeout:60];
rel["ISO3166-1"=%q]["admin_level"="2"];
out ids tags;
map_to_area->.c;
rel(area.c)["admin_level"="4"]["boundary"="administrative"];
out ids tags;`, cc)
		if els, err = p.hedged(ctx, heavy); err != nil {
			return nil, err
		}
	}
	var country *osmRegion
	var out []osmRegion
	seen := map[int64]bool{}
	for _, el := range els {
		if el.Type != "relation" || seen[el.ID] {
			continue
		}
		seen[el.ID] = true
		name := firstNonEmpty(el.Tags["name:en"], el.Tags["name"])
		if el.Tags["admin_level"] == "2" {
			if strings.EqualFold(el.Tags["ISO3166-1"], cc) {
				country = &osmRegion{ID: el.ID, Name: name}
			}
			continue
		}
		// A neighbour's region touching the border is not this country's.
		if iso := el.Tags["ISO3166-2"]; iso != "" && !strings.HasPrefix(strings.ToUpper(iso), cc+"-") {
			continue
		}
		out = append(out, osmRegion{ID: el.ID, Name: name})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	if len(out) == 0 {
		if country == nil {
			return nil, errors.New("OpenStreetMap does not know this country")
		}
		out = []osmRegion{*country}
	}
	osmRegionCache.mu.Lock()
	osmRegionCache.byCC[cc], osmRegionCache.at[cc] = out, time.Now()
	osmRegionCache.mu.Unlock()
	return out, nil
}

// searchCountry runs one page of a country search: the region the cursor names.
func (p *osmProvider) searchCountry(ctx context.Context, q Query) (*Page, error) {
	if q.Category == nil && strings.TrimSpace(q.Text) == "" {
		return nil, errors.New("pick a category or type what to look for")
	}
	regions, err := p.regions(ctx, q.Country)
	if err != nil {
		return nil, err
	}
	i, _ := strconv.Atoi(q.Cursor)
	if i < 0 || i >= len(regions) {
		return &Page{}, nil
	}
	selectors := genericOSM
	if q.Category != nil {
		selectors = q.Category.OSM
	}
	name := ""
	if t := strings.TrimSpace(q.Text); t != "" {
		name = `["name"~"` + overpassString(regexEscape(t)) + `",i]`
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "[out:json][timeout:50];\narea(id:%d)->.r;\n(\n", 3600000000+regions[i].ID)
	for _, sel := range selectors {
		fmt.Fprintf(&sb, "  nwr%s[\"name\"]%s(area.r);\n", sel, name)
	}
	fmt.Fprintf(&sb, ");\nout center tags %d;\n", osmMaxResults)
	elements, err := p.hedged(ctx, sb.String())
	if err != nil {
		return nil, err
	}
	out := make([]models.Lead, 0, len(elements))
	for _, el := range elements {
		if l, ok := osmLead(el, q.Category); ok {
			if l.Region == "" {
				l.Region = regions[i].Name
			}
			if l.Country == "" {
				l.Country = strings.ToUpper(q.Country)
			}
			out = append(out, l)
		}
	}
	next := ""
	if i+1 < len(regions) {
		next = strconv.Itoa(i + 1)
	}
	return &Page{Leads: out, NextCursor: next}, nil
}

// searchNamedRegion searches inside a named state, province or region that is
// too large for a bounding-box query, by its administrative boundary.
func (p *osmProvider) searchNamedRegion(ctx context.Context, q Query) (*Page, error) {
	name := strings.TrimSpace(strings.Split(q.Location, ",")[0])
	if name == "" {
		return nil, ErrAreaTooLarge
	}
	selectors := genericOSM
	if q.Category != nil {
		selectors = q.Category.OSM
	}
	words := ""
	if t := strings.TrimSpace(q.Text); t != "" && q.Category == nil {
		words = `["name"~"` + overpassString(regexEscape(t)) + `",i]`
	}
	if q.Category == nil && words == "" {
		return nil, errors.New("pick a category or type what to look for")
	}
	b := q.Area.Bounds
	n := overpassString(name)
	var sb strings.Builder
	fmt.Fprintf(&sb, "[out:json][timeout:50][bbox:%.6f,%.6f,%.6f,%.6f];\n", b.South, b.West, b.North, b.East)
	fmt.Fprintf(&sb, "(rel[\"name\"=\"%s\"][\"boundary\"=\"administrative\"];rel[\"name:en\"=\"%s\"][\"boundary\"=\"administrative\"];);\nmap_to_area->.r;\n(\n", n, n)
	for _, sel := range selectors {
		fmt.Fprintf(&sb, "  nwr%s[\"name\"]%s(area.r);\n", sel, words)
	}
	fmt.Fprintf(&sb, ");\nout center tags %d;\n", osmMaxResults)
	elements, err := p.hedged(ctx, sb.String())
	if err != nil {
		return nil, err
	}
	out := make([]models.Lead, 0, len(elements))
	for _, el := range elements {
		if l, ok := osmLead(el, q.Category); ok {
			if l.Region == "" {
				l.Region = name
			}
			out = append(out, l)
		}
	}
	return &Page{Leads: out}, nil
}
