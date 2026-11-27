package leadfinder

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/warmbly/warmbly/internal/models"
)

func TestGMapsSidecarRunsAJob(t *testing.T) {
	var polls int
	var started map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/jobs":
			_ = json.NewDecoder(r.Body).Decode(&started)
			_, _ = w.Write([]byte(`{"id":"j1"}`))
		case r.URL.Path == "/api/v1/jobs/j1":
			polls++
			status := "working"
			if polls > 1 {
				status = "ok"
			}
			_, _ = w.Write([]byte(`{"ID":"j1","Status":"` + status + `"}`))
		case r.URL.Path == "/api/v1/jobs/j1/download":
			_, _ = w.Write([]byte("title,category,address,website,phone,review_count,review_rating,latitude,longitude,cid,link\n" +
				"Bakkerij Jansen,Bakery,\"Oudegracht 1, Utrecht\",https://www.bakkerijjansen.nl/,030 123,12,4.6,52.09,5.12,123,https://maps.google.com/?cid=123\n" +
				"No position,Bakery,,,,,,,,9,\n"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	g := NewGMapsSidecar(srv.URL)
	g.PollFor = 0
	area := models.LeadArea{Center: &models.LatLng{Lat: 52.09, Lng: 5.12}, RadiusM: 3000}
	first, err := g.Search(context.Background(), Query{Text: "bakkerij", Area: area})
	if err != nil || first.NextCursor != "job:j1" || len(first.Leads) != 0 {
		t.Fatalf("first call: %+v %v", first, err)
	}
	if started["keywords"].([]any)[0] != "bakkerij" || started["lat"] != "52.090000" {
		t.Fatalf("job body %v", started)
	}
	g.PollFor = 10 * time.Second
	done, err := g.Search(context.Background(), Query{Cursor: first.NextCursor, Area: area})
	if err != nil || len(done.Leads) != 1 {
		t.Fatalf("results: %+v %v", done, err)
	}
	l := done.Leads[0]
	if l.Name != "Bakkerij Jansen" || l.Domain != "bakkerijjansen.nl" || *l.ReviewCount != 12 || l.ExternalID != "123" || l.Provider != models.LeadProviderGMapsSidecar {
		t.Fatalf("lead %+v", l)
	}
}

func TestSearXNGSidecar(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("format") != "json" {
			http.Error(w, "no", http.StatusBadRequest)
			return
		}
		_, _ = w.Write([]byte(`{"results":[
			{"url":"https://www.bakkerijjansen.nl/over-ons","title":"Bakkerij Jansen | Vers brood","content":"Ambachtelijk"},
			{"url":"https://bakkerijjansen.nl/contact","title":"Contact"},
			{"url":"https://www.facebook.com/bakkerij","title":"Facebook"},
			{"url":"https://www.tripadvisor.nl/x","title":"Trip"}]}`))
	}))
	defer srv.Close()
	page, err := NewSearXNGSidecar(srv.URL).Search(context.Background(), Query{Text: "bakkerij utrecht",
		Area: models.LeadArea{Bounds: models.LeadBounds{South: 52, North: 52.2, West: 5, East: 5.2}}})
	if err != nil || len(page.Leads) != 1 || page.NextCursor != "2" {
		t.Fatalf("%+v %v", page, err)
	}
	l := page.Leads[0]
	if l.Name != "Bakkerij Jansen" || l.Website != "https://www.bakkerijjansen.nl/" || l.Latitude != 52.1 || !strings.Contains(l.Description, "Ambachtelijk") {
		t.Fatalf("lead %+v", l)
	}
}

func TestSidecarsOffUntilConfigured(t *testing.T) {
	s := &Service{}
	if s.sidecar(models.LeadProviderSearXNG) != nil || s.sidecar(models.LeadProviderGMapsSidecar) != nil {
		t.Fatal("sidecar on without a URL")
	}
	s.Config.SearXNGURL = "http://searxng:8080"
	if s.sidecar(models.LeadProviderSearXNG) == nil {
		t.Fatal("configured sidecar off")
	}
}

func TestKvKLegalForm(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("apikey") != "k" {
			http.Error(w, "no key", http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/v2/zoeken":
			_, _ = w.Write([]byte(`{"resultaten":[{"kvkNummer":"11111111","naam":"Ander Bedrijf"},{"kvkNummer":"12345678","naam":"Bakkerij Jansen"}]}`))
		case "/v1/basisprofielen/12345678":
			_, _ = w.Write([]byte(`{"kvkNummer":"12345678","_embedded":{"eigenaar":{"rechtsvorm":"Eenmanszaak"}}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	k := NewKvK("k")
	k.Base = srv.URL
	nr, form, ok := k.LegalForm(context.Background(), "Bakkerij Jansen", "Utrecht")
	if !ok || nr != "12345678" || form != "Eenmanszaak" {
		t.Fatalf("%s %s %v", nr, form, ok)
	}
	if NewKvK("") != nil {
		t.Fatal("lookup on without a key")
	}
}

func TestSupabaseStatus(t *testing.T) {
	if supabaseStatus(ConfidenceVerified, false) != "valid" || supabaseStatus(ConfidenceRisky, true) != "catch-all" ||
		supabaseStatus(ConfidenceRisky, false) != "unknown" || supabaseStatus(ConfidenceGuess, false) != "" || supabaseStatus(ConfidenceInvalid, false) != "" {
		t.Fatal("status mapping")
	}
}
