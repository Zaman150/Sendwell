package leadfinder

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/warmbly/warmbly/internal/models"
	"github.com/warmbly/warmbly/internal/pkg/buyingsignals"
)

func shopServer(t *testing.T, robots string) *Crawler {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/robots.txt":
			_, _ = w.Write([]byte(robots))
		case "/meta.json":
			_, _ = w.Write([]byte(`{"name":"Shop","published_products_count":312}`))
		case "/products.json":
			_, _ = w.Write([]byte(`{"products":[{"variants":[{"price":"10.00"}]},{"variants":[{"price":"20.00"}]},{"variants":[{"price":"90.00"}]}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	c := NewCrawler("test")
	c.client = &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, network, srv.Listener.Addr().String())
		},
	}}
	return c
}

func TestShopifyCatalog(t *testing.T) {
	c := shopServer(t, "")
	size, prices := c.shopifyCatalog(context.Background(), "http://shop.example/")
	if size != 312 || !reflect.DeepEqual(prices, []float64{10, 20, 90}) || median(prices) != 20 {
		t.Fatalf("size %d prices %v", size, prices)
	}
}

func TestShopifyCatalogRespectsRobots(t *testing.T) {
	c := shopServer(t, "User-agent: *\nDisallow: /meta.json\nDisallow: /products.json\n")
	if size, prices := c.shopifyCatalog(context.Background(), "http://shop.example/"); size != -1 || prices != nil {
		t.Fatalf("read past robots.txt: %d %v", size, prices)
	}
}

type ads bool

func (a ads) AdsRunning(context.Context, string, string) (bool, bool) { return bool(a), true }

func TestApplyBuyingSignals(t *testing.T) {
	c := shopServer(t, "")
	five := 2
	s := &Service{Deps: Deps{Ads: ads(true), Profile: func(context.Context, uuid.UUID) (buyingsignals.Profile, bool) {
		return buyingsignals.Profile{Industries: []string{"bakkerij"}, Signals: []string{"shopify", "hiring"}}, true
	}}}
	l := &models.Lead{Name: "Bakkerij Jansen", Website: "http://shop.example/", ReviewCount: &five,
		Site: models.LeadSite{Platform: "Shopify", Signals: []string{"Online booking"}}}
	res := &CrawlResult{Site: models.LeadSite{Reachable: true}, Pages: []ReadPage{{URL: "http://shop.example/", Links: []string{"/werken-bij"}}}}
	s.applyBuyingSignals(context.Background(), c, l, res)
	want := []string{"ads_running", "hiring", "large_catalog", "low_prices", "missing_reviews", "shopify"}
	if !reflect.DeepEqual(l.Site.BuyingSignals, want) {
		t.Fatalf("signals %v", l.Site.BuyingSignals)
	}
	if l.Site.FitScore == nil || *l.Site.FitScore != 90 || l.Site.PriceMax != 90 || l.Site.CatalogSize != 312 {
		t.Fatalf("fit %v site %+v", l.Site.FitScore, l.Site)
	}
}

func TestAdLibrary(t *testing.T) {
	var gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.RawQuery
		_, _ = w.Write([]byte(`{"data":[{"page_name":"Bakkerij Jansen"},{"page_name":"Other"}]}`))
	}))
	defer srv.Close()
	a := NewAdLibrary("tok")
	a.Endpoint = srv.URL
	running, ok := a.AdsRunning(context.Background(), "Bakkerij Jansen B.V.", "")
	if !running || !ok {
		t.Fatalf("running %v ok %v", running, ok)
	}
	if !strings.Contains(gotQuery, "ad_reached_countries=%5B%22NL%22%5D") || !strings.Contains(gotQuery, "ad_active_status=ACTIVE") {
		t.Fatalf("query %s", gotQuery)
	}
	if running, ok := a.AdsRunning(context.Background(), "Slagerij De Boer", "NL"); running || !ok {
		t.Fatal("matched an unrelated page")
	}
	if NewAdLibrary(" ") != nil {
		t.Fatal("empty token turned the check on")
	}
}

func TestDetectTech(t *testing.T) {
	got := detectTech(`<html><head><script src="https://cdn.shopify.com/s/files/1/theme.js"></script><meta name="generator" content="WordPress 6.4"></head><body></body></html>`)
	if !strings.Contains(strings.Join(got, ","), "WordPress") {
		t.Fatalf("tech %v", got)
	}
	if detectTech("") != nil {
		t.Fatal("empty page detected technology")
	}
}
