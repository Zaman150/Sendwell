package leadfinder

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/warmbly/warmbly/internal/models"
)

// Sendwell: leads from sources without a map position (registers, Wikidata,
// the web) are placed at their town, so a search without a place still fills
// the map. A town nobody could find stays off the map, as before.

const (
	placeLeadsMax         = 40
	placeLeadsBudget      = 12 * time.Second
	placeLeadsConcurrency = 4
)

var placeCache sync.Map // "city|region|country" -> models.LatLng (zero when not found)

func placeKey(l models.Lead) string {
	city := strings.TrimSpace(firstNonEmpty(l.City, l.Postcode))
	if city == "" {
		return ""
	}
	return strings.ToLower(city + "|" + strings.TrimSpace(l.Region) + "|" + strings.TrimSpace(l.Country))
}

// placeLeads gives leads with no position the centre of their town.
func (s *Service) placeLeads(ctx context.Context, leads []models.Lead) {
	if s.geocoder == nil {
		return
	}
	todo := map[string][]int{}
	var keys []string
	for i, l := range leads {
		if l.Latitude != 0 || l.Longitude != 0 {
			continue
		}
		k := placeKey(l)
		if k == "" {
			continue
		}
		if c, ok := placeCache.Load(k); ok {
			p := c.(models.LatLng)
			leads[i].Latitude, leads[i].Longitude = p.Lat, p.Lng
			continue
		}
		if _, ok := todo[k]; !ok {
			if len(keys) >= placeLeadsMax {
				continue
			}
			keys = append(keys, k)
		}
		todo[k] = append(todo[k], i)
	}
	if len(keys) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, placeLeadsBudget)
	defer cancel()
	sem := make(chan struct{}, placeLeadsConcurrency)
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, k := range keys {
		wg.Add(1)
		go func(k string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			parts := strings.Split(k, "|")
			q := strings.Join(nonEmpty(parts[0], parts[1], CountryName(strings.ToUpper(parts[2])), parts[2]), ", ")
			res, err := s.geocoder.Search(ctx, q, nil, 1, "en")
			if err != nil {
				return
			}
			var p models.LatLng
			if len(res) > 0 {
				p = res[0].Center
			}
			placeCache.Store(k, p)
			mu.Lock()
			for _, i := range todo[k] {
				leads[i].Latitude, leads[i].Longitude = p.Lat, p.Lng
			}
			mu.Unlock()
		}(k)
	}
	wg.Wait()
}

// nonEmpty keeps the non-blank values; a country code is dropped when its name is there.
func nonEmpty(city, region, countryName, code string) []string {
	var out []string
	for _, v := range []string{city, region} {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	if countryName != "" {
		out = append(out, countryName)
	} else if code != "" {
		out = append(out, strings.ToUpper(code))
	}
	return out
}
