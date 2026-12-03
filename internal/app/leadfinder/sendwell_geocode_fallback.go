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

	"github.com/warmbly/warmbly/internal/models"
	"sort"
)

// Sendwell: Photon's public instance rate-limits busy servers. A typed place
// falls back to OpenStreetMap's Nominatim and then Open-Meteo's geocoder, all
// free and keyless, and answers are cached so a repeat costs nothing.

const (
	nominatimURL = "https://nominatim.openstreetmap.org/search"
	openMeteoURL = "https://geocoding-api.open-meteo.com/v1/search"
	geocodeTTL   = 6 * time.Hour
)

type geoCacheEntry struct {
	res []GeocodeResult
	at  time.Time
}

var (
	geoCache   sync.Map // key -> geoCacheEntry
	geoCacheN  int
	geoCacheMu sync.Mutex
	// Nominatim's policy is at most one request a second.
	nominatimMu   sync.Mutex
	nominatimNext time.Time
)

func geoCacheGet(key string) ([]GeocodeResult, bool) {
	v, ok := geoCache.Load(key)
	if !ok {
		return nil, false
	}
	e := v.(geoCacheEntry)
	if time.Since(e.at) > geocodeTTL {
		geoCache.Delete(key)
		return nil, false
	}
	return e.res, true
}

func geoCachePut(key string, res []GeocodeResult) {
	geoCacheMu.Lock()
	defer geoCacheMu.Unlock()
	if geoCacheN > 5000 {
		geoCache.Range(func(k, _ any) bool { geoCache.Delete(k); return true })
		geoCacheN = 0
	}
	geoCacheN++
	geoCache.Store(key, geoCacheEntry{res: res, at: time.Now()})
}

// Search returns up to limit places matching q, nearest bias first when given.
func (g *Geocoder) Search(ctx context.Context, q string, near *models.LatLng, limit int, lang string) ([]GeocodeResult, error) {
	q = strings.TrimSpace(q)
	if q == "" {
		return []GeocodeResult{}, nil
	}
	key := strings.ToLower(q) + "|" + strconv.Itoa(limit) + "|" + lang
	if near != nil {
		key += fmt.Sprintf("|%.1f,%.1f", near.Lat, near.Lng)
	}
	if res, ok := geoCacheGet(key); ok {
		return res, nil
	}
	res, err := g.photon(ctx, q, near, limit, lang)
	if err == nil {
		res = majorFirst(q, res)
	}
	if err != nil || len(res) == 0 {
		if alt, aerr := nominatim(ctx, g.userAgent, q, limit, lang); aerr == nil && len(alt) > 0 {
			res, err = alt, nil
		} else if alt, aerr := openMeteo(ctx, q, "", limit, lang); aerr == nil && len(alt) > 0 {
			res, err = alt, nil
		}
	}
	if err != nil {
		return nil, err
	}
	geoCachePut(key, res)
	return res, nil
}

// majorKinds are the places someone typing just a name usually means.
var majorKinds = map[string]bool{"country": true, "state": true, "region": true, "province": true, "county": true, "city": true}

// majorFirst moves a country, state, county or city named exactly q ahead of
// smaller places sharing its name ("Texas" the state, not a Queensland district).
func majorFirst(q string, res []GeocodeResult) []GeocodeResult {
	major := func(r GeocodeResult) bool { return strings.EqualFold(r.Label, q) && majorKinds[r.Kind] }
	sort.SliceStable(res, func(i, j int) bool { return major(res[i]) && !major(res[j]) })
	return res
}

// CityCenter finds a town for placing a lead: Open-Meteo first, which is made
// for city lookups, so Photon's limit stays for what people type.
func (g *Geocoder) CityCenter(ctx context.Context, city, region, countryCode string) (models.LatLng, bool) {
	key := "city|" + strings.ToLower(city+"|"+region+"|"+countryCode)
	if res, ok := geoCacheGet(key); ok {
		if len(res) == 0 {
			return models.LatLng{}, false
		}
		return res[0].Center, true
	}
	res, err := openMeteo(ctx, city, countryCode, 1, "en")
	if err != nil || len(res) == 0 {
		q := strings.Join(nonEmpty(city, region, CountryName(strings.ToUpper(countryCode)), countryCode), ", ")
		res, err = g.Search(ctx, q, nil, 1, "en")
	}
	if err != nil {
		return models.LatLng{}, false
	}
	if len(res) > 1 {
		res = res[:1]
	}
	geoCachePut(key, res)
	if len(res) == 0 {
		return models.LatLng{}, false
	}
	return res[0].Center, true
}

func nominatim(ctx context.Context, ua, q string, limit int, lang string) ([]GeocodeResult, error) {
	nominatimMu.Lock()
	wait := time.Until(nominatimNext)
	nominatimNext = time.Now().Add(max(wait, 0) + 1100*time.Millisecond)
	nominatimMu.Unlock()
	if wait > 0 {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(wait):
		}
	}
	v := url.Values{"q": {q}, "format": {"jsonv2"}, "limit": {strconv.Itoa(max(limit, 1))}, "addressdetails": {"1"}}
	if lang != "" {
		v.Set("accept-language", lang)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, nominatimURL+"?"+v.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", ua)
	resp, err := providerHTTP.Do(req)
	if err != nil {
		return nil, errors.New("the location search did not answer; try again")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, statusErr(resp.StatusCode)
	}
	var body []struct {
		Lat, Lon    string
		Name        string   `json:"name"`
		Type        string   `json:"type"`
		AddressType string   `json:"addresstype"`
		BoundingBox []string `json:"boundingbox"`
		Address     struct {
			City, Town, Village, State, Country string
		} `json:"address"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&body); err != nil {
		return nil, errors.New("the location search sent an answer that could not be read")
	}
	var out []GeocodeResult
	for _, b := range body {
		lat, e1 := strconv.ParseFloat(b.Lat, 64)
		lng, e2 := strconv.ParseFloat(b.Lon, 64)
		if e1 != nil || e2 != nil || b.Name == "" {
			continue
		}
		r := GeocodeResult{Label: b.Name, Kind: firstNonEmpty(b.AddressType, b.Type), Center: models.LatLng{Lat: lat, Lng: lng}}
		var parts []string
		for _, p := range []string{firstNonEmpty(b.Address.City, b.Address.Town, b.Address.Village), b.Address.State, b.Address.Country} {
			if p != "" && p != b.Name {
				parts = append(parts, p)
			}
		}
		r.Detail = strings.Join(parts, ", ")
		if len(b.BoundingBox) == 4 {
			var bb [4]float64
			ok := true
			for i, x := range b.BoundingBox {
				f, err := strconv.ParseFloat(x, 64)
				if err != nil {
					ok = false
					break
				}
				bb[i] = f
			}
			if ok {
				r.Bounds = &models.LeadBounds{South: bb[0], North: bb[1], West: bb[2], East: bb[3]}
			}
		}
		out = append(out, r)
	}
	return out, nil
}

func openMeteo(ctx context.Context, name, countryCode string, limit int, lang string) ([]GeocodeResult, error) {
	// Open-Meteo matches a place name, not "City, Region, Country".
	name = strings.TrimSpace(strings.Split(name, ",")[0])
	if name == "" {
		return nil, nil
	}
	v := url.Values{"name": {name}, "count": {strconv.Itoa(max(limit, 10))}, "language": {firstNonEmpty(lang, "en")}, "format": {"json"}}
	if countryCode != "" {
		v.Set("countryCode", strings.ToUpper(countryCode))
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, openMeteoURL+"?"+v.Encode(), nil)
	if err != nil {
		return nil, err
	}
	resp, err := providerHTTP.Do(req)
	if err != nil {
		return nil, errors.New("the location search did not answer; try again")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, statusErr(resp.StatusCode)
	}
	var body struct {
		Results []struct {
			Name        string  `json:"name"`
			Latitude    float64 `json:"latitude"`
			Longitude   float64 `json:"longitude"`
			FeatureCode string  `json:"feature_code"`
			Admin1      string  `json:"admin1"`
			Country     string  `json:"country"`
			CountryCode string  `json:"country_code"`
		} `json:"results"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&body); err != nil {
		return nil, errors.New("the location search sent an answer that could not be read")
	}
	var out []GeocodeResult
	for _, r := range body.Results {
		if countryCode != "" && !strings.EqualFold(r.CountryCode, countryCode) {
			continue
		}
		var parts []string
		for _, p := range []string{r.Admin1, r.Country} {
			if p != "" && p != r.Name {
				parts = append(parts, p)
			}
		}
		kind := "city"
		if strings.HasPrefix(r.FeatureCode, "ADM") {
			kind = "region"
		}
		out = append(out, GeocodeResult{Label: r.Name, Detail: strings.Join(parts, ", "), Kind: kind,
			Center: models.LatLng{Lat: r.Latitude, Lng: r.Longitude}})
		if len(out) >= max(limit, 1) {
			break
		}
	}
	return out, nil
}

// nominatimPOIs lists businesses of a kind inside a box, and in country cc when
// set, through Nominatim, for when every Overpass mirror is busy. Same
// OpenStreetMap data, at most 50.
func nominatimPOIs(ctx context.Context, ua, what string, b models.LeadBounds, cc string, c *Category) ([]models.Lead, error) {
	nominatimMu.Lock()
	wait := time.Until(nominatimNext)
	nominatimNext = time.Now().Add(max(wait, 0) + 1100*time.Millisecond)
	nominatimMu.Unlock()
	if wait > 0 {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(wait):
		}
	}
	v := url.Values{"q": {what}, "format": {"jsonv2"}, "limit": {"50"}, "bounded": {"1"}, "extratags": {"1"}, "addressdetails": {"1"},
		"viewbox": {fmt.Sprintf("%.6f,%.6f,%.6f,%.6f", b.West, b.North, b.East, b.South)}}
	if cc != "" {
		v.Set("countrycodes", cc)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, nominatimURL+"?"+v.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", ua)
	resp, err := providerHTTP.Do(req)
	if err != nil {
		return nil, errOverpassBusy
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, errOverpassBusy
	}
	var body []struct {
		OSMType   string `json:"osm_type"`
		OSMID     int64  `json:"osm_id"`
		Lat, Lon  string
		Name      string            `json:"name"`
		Category  string            `json:"category"`
		Type      string            `json:"type"`
		ExtraTags map[string]string `json:"extratags"`
		Address   map[string]string `json:"address"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&body); err != nil {
		return nil, errOverpassBusy
	}
	out := make([]models.Lead, 0, len(body))
	for _, r := range body {
		lat, e1 := strconv.ParseFloat(r.Lat, 64)
		lng, e2 := strconv.ParseFloat(r.Lon, 64)
		if e1 != nil || e2 != nil || strings.TrimSpace(r.Name) == "" || r.Category == "boundary" || r.Category == "place" || r.Category == "highway" {
			continue
		}
		tags := map[string]string{"name": r.Name}
		for k, val := range r.ExtraTags {
			tags[k] = val
		}
		if r.Category != "" && r.Type != "" {
			tags[r.Category] = r.Type
		}
		a := r.Address
		tags["addr:housenumber"], tags["addr:street"], tags["addr:postcode"] = a["house_number"], a["road"], a["postcode"]
		tags["addr:city"] = firstNonEmpty(a["city"], a["town"], a["village"], a["suburb"])
		tags["addr:state"] = a["state"]
		typ := map[string]string{"node": "node", "way": "way", "relation": "relation"}[r.OSMType]
		if typ == "" {
			continue
		}
		if l, ok := osmLead(overpassElement{Type: typ, ID: r.OSMID, Lat: lat, Lon: lng, Tags: tags}, c); ok {
			out = append(out, l)
		}
	}
	return out, nil
}
