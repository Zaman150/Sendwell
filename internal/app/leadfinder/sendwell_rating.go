package leadfinder

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/warmbly/warmbly/internal/models"
)

// Sendwell: a lead's Google rating and review count. Google's Places API is
// the official source and is asked first when a key is set; otherwise the
// gosom/google-maps-scraper sidecar, when the operator runs one, looks the
// business up. Without either, the rating stays as the listing gave it.

const googleRatingMask = "places.displayName,places.rating,places.userRatingCount,places.googleMapsUri,places.location"

// applyGoogleRating fills a missing rating from Google.
func (s *Service) applyGoogleRating(ctx context.Context, orgID uuid.UUID, l *models.Lead) {
	if l.Rating != nil || strings.TrimSpace(l.Name) == "" {
		return
	}
	key := s.workspaceKey(ctx, orgID, models.LeadProviderGooglePlaces, s.connections(ctx, orgID))
	if key == "" {
		key = s.instanceKey(models.LeadProviderGooglePlaces)
	}
	if key != "" {
		if rating, count, link, ok := placesRating(ctx, key, l); ok {
			l.Rating, l.ReviewCount = &rating, count
			if l.MapsURL == "" || strings.Contains(l.MapsURL, "openstreetmap.org") {
				l.MapsURL = link
			}
		}
		return
	}
	if g, ok := s.sidecar(models.LeadProviderGMapsSidecar).(*GMapsSidecar); ok && g != nil {
		if r := g.lookup(ctx, l); r != nil {
			l.Rating, l.ReviewCount = r.Rating, r.ReviewCount
			if l.MapsURL == "" || strings.Contains(l.MapsURL, "openstreetmap.org") {
				l.MapsURL = r.MapsURL
			}
		}
	}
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
