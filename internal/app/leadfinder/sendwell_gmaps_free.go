package leadfinder

import (
	"context"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/warmbly/warmbly/internal/models"
)

// Sendwell: a business's Google rating read the way the Maps web app reads
// it, with no key and no browser. One request a business, paced per process,
// and paused for a while when Google answers with anything but results.

var googleMapsSearchURL = "https://www.google.com/search"

const (
	googleMapsUA       = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0 Safari/537.36"
	googleMapsGap      = 400 * time.Millisecond
	googleMapsCooldown = 15 * time.Minute
	// A listing further than this from where the lead is is another branch.
	googleMapsMaxKm = 3.0
)

var googleMapsPace struct {
	mu     sync.Mutex
	next   time.Time
	paused time.Time
}

// googleMapsWait takes the next request slot; false while Google is cooling down.
func googleMapsWait(ctx context.Context) bool {
	googleMapsPace.mu.Lock()
	now := time.Now()
	if now.Before(googleMapsPace.paused) {
		googleMapsPace.mu.Unlock()
		return false
	}
	at := googleMapsPace.next
	if at.Before(now) {
		at = now
	}
	googleMapsPace.next = at.Add(googleMapsGap)
	googleMapsPace.mu.Unlock()
	select {
	case <-ctx.Done():
		return false
	case <-time.After(time.Until(at)):
		return true
	}
}

func googleMapsPause() {
	googleMapsPace.mu.Lock()
	googleMapsPace.paused = time.Now().Add(googleMapsCooldown)
	googleMapsPace.mu.Unlock()
}

type mapsPlace struct {
	Name     string
	Rating   float64
	Count    *int
	Lat, Lng float64
	CID      string
}

// googleMapsRating finds the business on Google Maps and returns its rating.
func googleMapsRating(ctx context.Context, l *models.Lead) (float64, *int, string, bool) {
	q := strings.TrimSpace(l.Name + " " + firstNonEmpty(l.Address, strings.TrimSpace(l.City+" "+l.Country)))
	if q == "" || !googleMapsWait(ctx) {
		return 0, nil, "", false
	}
	rctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	v := url.Values{"tbm": {"map"}, "hl": {"en"}, "q": {q}}
	req, err := http.NewRequestWithContext(rctx, http.MethodGet, googleMapsSearchURL+"?"+v.Encode(), nil)
	if err != nil {
		return 0, nil, "", false
	}
	req.Header.Set("User-Agent", googleMapsUA)
	req.Header.Set("Accept-Language", "en")
	req.Header.Set("Cookie", "CONSENT=YES+cb")
	resp, err := providerHTTP.Do(req)
	if err != nil {
		return 0, nil, "", false
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusForbidden || resp.StatusCode >= 500 {
			googleMapsPause()
		}
		return 0, nil, "", false
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return 0, nil, "", false
	}
	places, ok := parseMapsPlaces(body)
	if !ok {
		// An HTML page instead of the answer is a consent or challenge page.
		if strings.Contains(strings.ToLower(string(body[:min(len(body), 512)])), "<html") {
			googleMapsPause()
		}
		return 0, nil, "", false
	}
	for _, p := range places {
		if !sameBusiness(l.Name, p.Name) {
			continue
		}
		if (l.Latitude != 0 || l.Longitude != 0) && (p.Lat != 0 || p.Lng != 0) && distanceKm(l.Latitude, l.Longitude, p.Lat, p.Lng) > googleMapsMaxKm {
			continue
		}
		link := ""
		if p.CID != "" {
			link = "https://maps.google.com/?cid=" + p.CID
		}
		return p.Rating, p.Count, link, true
	}
	return 0, nil, "", false
}

// parseMapsPlaces reads the rated places in a Maps search answer. ok is false
// when the body is not that answer at all.
func parseMapsPlaces(body []byte) ([]mapsPlace, bool) {
	s := strings.TrimSpace(string(body))
	if !strings.HasPrefix(s, ")]}'") {
		return nil, false
	}
	s = s[strings.IndexByte(s+"\n", '\n'):]
	var root any
	if json.Unmarshal([]byte(s), &root) != nil {
		return nil, false
	}
	var out []mapsPlace
	visited := 0
	var walk func(v any, depth int)
	walk = func(v any, depth int) {
		arr, isArr := v.([]any)
		if !isArr || depth > 12 || visited > 20000 || len(out) >= 20 {
			return
		}
		visited++
		if p, ok := mapsPlaceOf(arr); ok {
			out = append(out, p)
			return
		}
		for _, e := range arr {
			walk(e, depth+1)
		}
	}
	walk(root, 0)
	return out, true
}

// mapsPlaceOf reads one place record: name at 11, rating and count at 4[7]
// and 4[8], coordinates at 9[2] and 9[3], feature id at 10.
func mapsPlaceOf(a []any) (mapsPlace, bool) {
	if len(a) <= 40 {
		return mapsPlace{}, false
	}
	name, _ := a[11].(string)
	stats, _ := a[4].([]any)
	if name == "" || len(stats) <= 8 {
		return mapsPlace{}, false
	}
	rating, ok := stats[7].(float64)
	if !ok || rating <= 0 || rating > 5 {
		return mapsPlace{}, false
	}
	p := mapsPlace{Name: name, Rating: math.Round(rating*10) / 10}
	if n, ok := stats[8].(float64); ok && n >= 0 {
		c := int(n)
		p.Count = &c
	}
	if geo, ok := a[9].([]any); ok && len(geo) > 3 {
		p.Lat, _ = geo[2].(float64)
		p.Lng, _ = geo[3].(float64)
	}
	if fid, ok := a[10].(string); ok {
		if i := strings.Index(fid, ":0x"); i >= 0 {
			if cid, err := strconv.ParseUint(fid[i+3:], 16, 64); err == nil {
				p.CID = strconv.FormatUint(cid, 10)
			}
		}
	}
	return p, true
}

func distanceKm(lat1, lng1, lat2, lng2 float64) float64 {
	const r = 6371.0
	rad := math.Pi / 180
	dLat, dLng := (lat2-lat1)*rad, (lng2-lng1)*rad
	h := math.Sin(dLat/2)*math.Sin(dLat/2) + math.Cos(lat1*rad)*math.Cos(lat2*rad)*math.Sin(dLng/2)*math.Sin(dLng/2)
	return 2 * r * math.Asin(math.Sqrt(h))
}
