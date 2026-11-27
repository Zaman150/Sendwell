package buyingsignals

import (
	"reflect"
	"testing"
)

func TestDetect(t *testing.T) {
	three, yes := 3, true
	got := Detect(Facts{Platform: "Shopify", CatalogSize: 340, MedianPrice: 24, Hiring: true, ReviewCount: &three, AdsRunning: &yes,
		SiteSignals: []string{"Meta Pixel", "Outdated footer (2019)"}})
	want := []string{"ads_running", "hiring", "large_catalog", "low_prices", "missing_reviews", "no_online_booking", "outdated_site", "shopify"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v\nwant %v", got, want)
	}
	if got := Detect(Facts{SiteSignals: []string{"Online booking", "No analytics"}, CatalogSize: -1}); !reflect.DeepEqual(got, []string{"no_analytics"}) {
		t.Fatalf("booking site: %v", got)
	}
	if got := Detect(Facts{CatalogSize: -1}); len(got) != 0 {
		t.Fatalf("nothing known yet signalled %v", got)
	}
}

func TestHiringLink(t *testing.T) {
	for _, s := range []string{"/werken-bij", "https://x.nl/vacatures/", "Careers", "/jobs"} {
		if !IsHiringLink(s) {
			t.Errorf("missed %s", s)
		}
	}
	if IsHiringLink("/contact") {
		t.Error("contact page read as hiring")
	}
}

func TestFit(t *testing.T) {
	p := Profile{Industries: []string{"bakkerij"}, Regions: []string{"utrecht"}, Disqualifiers: []string{"franchise"}, Signals: []string{"shopify", "no_online_booking"}}
	full, _ := Fit(p, Company{Name: "Bakkerij Jansen", City: "Utrecht", Signals: []string{"shopify", "no_online_booking"}})
	half, _ := Fit(p, Company{Name: "Bakkerij Jansen", City: "Amsterdam", Signals: []string{"shopify"}})
	if full != 100 || half != 55 {
		t.Fatalf("full %d half %d", full, half)
	}
	if s, d := Fit(p, Company{Name: "Bakkerij franchise", City: "Utrecht"}); s != 0 || d != "franchise" {
		t.Fatalf("disqualifier: %d %q", s, d)
	}
	if s, _ := Fit(Profile{}, Company{}); s != 50 {
		t.Fatalf("empty profile scores %d, want neutral 50", s)
	}
}
