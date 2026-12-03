package leadfinder

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/warmbly/warmbly/internal/models"
)

// Sendwell: a lead's rating and review count. The sources are tried in
// order and the first answer wins: Google Places when a key is set, then the
// free ones, which cost nothing: Google Maps read without a key, the
// gosom/google-maps-scraper sidecar when the operator runs one, the business's
// Facebook page when the Graph API is configured, and the schema.org rating
// its own site publishes.

const googleRatingMask = "places.displayName,places.rating,places.userRatingCount,places.googleMapsUri,places.location"

// Where a lead's rating came from.
const (
	ratingSourceGoogle   = "google"
	ratingSourceFacebook = "facebook"
	ratingSourceWebsite  = "website"
)

// googleMapsLookup is the keyless Maps lookup, swappable in tests.
var googleMapsLookup = googleMapsRating

// applyRating fills a missing rating from the first source that has one.
func (s *Service) applyRating(ctx context.Context, orgID uuid.UUID, l *models.Lead, site *CrawlResult) {
	if l.Rating != nil || strings.TrimSpace(l.Name) == "" {
		return
	}
	set := func(rating float64, count *int, link, source string) {
		l.Rating, l.ReviewCount = &rating, count
		l.Site.RatingSource = source
		if link != "" && (l.MapsURL == "" || strings.Contains(l.MapsURL, "openstreetmap.org")) {
			l.MapsURL = link
		}
	}
	key := s.workspaceKey(ctx, orgID, models.LeadProviderGooglePlaces, s.connections(ctx, orgID))
	if key == "" {
		key = s.instanceKey(models.LeadProviderGooglePlaces)
	}
	if key != "" {
		if rating, count, link, ok := placesRating(ctx, key, l); ok {
			set(rating, count, link, ratingSourceGoogle)
			return
		}
	}
	if rating, count, link, ok := googleMapsLookup(ctx, l); ok {
		set(rating, count, link, ratingSourceGoogle)
		return
	}
	if g, ok := s.sidecar(models.LeadProviderGMapsSidecar).(*GMapsSidecar); ok && g != nil {
		if r := g.lookup(ctx, l); r != nil && r.Rating != nil {
			set(*r.Rating, r.ReviewCount, r.MapsURL, ratingSourceGoogle)
			return
		}
	}
	if s.Facebook != nil && l.Socials["facebook"] != "" {
		if rating, count, ok := s.Facebook.Rating(ctx, l.Socials["facebook"]); ok {
			set(rating, count, "", ratingSourceFacebook)
			return
		}
	}
	if site != nil && site.Rating != nil {
		set(*site.Rating, site.ReviewCount, "", ratingSourceWebsite)
	}
}

// schemaRating reads the first schema.org aggregateRating in a page's JSON-LD.
func schemaRating(blocks []string) (*float64, *int) {
	var rating *float64
	var count *int
	visited := 0
	var walk func(v any, depth int)
	walk = func(v any, depth int) {
		if rating != nil || depth > 8 || visited > 400 {
			return
		}
		visited++
		switch x := v.(type) {
		case []any:
			for _, e := range x {
				walk(e, depth+1)
			}
		case map[string]any:
			if ar, ok := x["aggregateRating"].(map[string]any); ok {
				best := schemaNumber(ar["bestRating"])
				if best <= 0 {
					best = 5
				}
				if v := schemaNumber(ar["ratingValue"]); v > 0 && v <= best {
					r := math.Round(v/best*50) / 10
					rating = &r
					n := int(schemaNumber(ar["ratingCount"]))
					if n <= 0 {
						n = int(schemaNumber(ar["reviewCount"]))
					}
					if n > 0 {
						count = &n
					}
					return
				}
			}
			for k, e := range x {
				if k != "@context" {
					walk(e, depth+1)
				}
			}
		}
	}
	for _, b := range blocks {
		var v any
		if json.Unmarshal([]byte(strings.TrimSpace(b)), &v) == nil {
			walk(v, 0)
		}
	}
	return rating, count
}

func schemaNumber(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case string:
		f, _ := strconv.ParseFloat(strings.TrimSpace(strings.ReplaceAll(x, ",", ".")), 64)
		return f
	}
	return 0
}

// placesRating asks Places Text Search for the business near where it is.
func placesRating(ctx context.Context, key string, l *models.Lead) (float64, *int, string, bool) {
	q := strings.TrimSpace(l.Name + " " + firstNonEmpty(l.Address, strings.TrimSpace(l.City+" "+l.Country)))
	body := map[string]any{"textQuery": q, "pageSize": 3}
	if l.Latitude != 0 || l.Longitude != 0 {
		body["locationBias"] = map[string]any{"circle": map[string]any{
			"center": map[string]float64{"latitude": l.Latitude, "longitude": l.Longitude}, "radius": 3000.0}}
	}
	raw, _ := json.Marshal(body)
	rctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(rctx, http.MethodPost, googleSearchURL, bytes.NewReader(raw))
	if err != nil {
		return 0, nil, "", false
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Goog-Api-Key", key)
	req.Header.Set("X-Goog-FieldMask", googleRatingMask)
	resp, err := providerHTTP.Do(req)
	if err != nil {
		return 0, nil, "", false
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return 0, nil, "", false
	}
	var out struct {
		Places []googlePlace `json:"places"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&out); err != nil {
		return 0, nil, "", false
	}
	for _, p := range out.Places {
		if p.Rating != nil && sameBusiness(l.Name, p.DisplayName.Text) {
			return *p.Rating, p.UserRatingCount, p.GoogleMapsURI, true
		}
	}
	return 0, nil, "", false
}

// sameBusiness reports whether two names share their distinctive words.
func sameBusiness(a, b string) bool {
	ta, tb := nameTokens(a), nameTokens(b)
	if len(ta) == 0 || len(tb) == 0 {
		return false
	}
	set := map[string]bool{}
	for _, w := range tb {
		set[w] = true
	}
	hit := 0
	for _, w := range ta {
		if set[w] {
			hit++
		}
	}
	return hit*2 >= len(ta)
}

// lookup asks the sidecar for one business by name near it, for its rating.
func (g *GMapsSidecar) lookup(ctx context.Context, l *models.Lead) *models.Lead {
	text := strings.TrimSpace(l.Name + " " + l.City)
	body, _ := json.Marshal(map[string]any{
		"name": "sendwell rating " + text, "keywords": []string{text}, "lang": "en", "zoom": 15,
		"lat": formatCoord(l.Latitude), "lon": formatCoord(l.Longitude), "radius": 3000, "depth": 1, "email": false, "max_time": 60,
	})
	var created struct {
		ID string `json:"id"`
	}
	lctx, cancel := context.WithTimeout(ctx, 75*time.Second)
	defer cancel()
	if err := g.do(lctx, http.MethodPost, "/api/v1/jobs", body, &created); err != nil || created.ID == "" {
		return nil
	}
	for {
		var st struct {
			Status string `json:"Status"`
		}
		if err := g.do(lctx, http.MethodGet, "/api/v1/jobs/"+created.ID, nil, &st); err != nil {
			return nil
		}
		switch strings.ToLower(st.Status) {
		case "ok", "done", "completed":
			page, err := g.results(lctx, created.ID)
			if err != nil {
				return nil
			}
			for i := range page.Leads {
				if page.Leads[i].Rating != nil && sameBusiness(l.Name, page.Leads[i].Name) {
					return &page.Leads[i]
				}
			}
			return nil
		case "failed":
			return nil
		}
		select {
		case <-lctx.Done():
			return nil
		case <-time.After(3 * time.Second):
		}
	}
}

func formatCoord(v float64) string {
	b, _ := json.Marshal(v)
	return string(b)
}
