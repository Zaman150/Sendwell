package leadfinder

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"github.com/warmbly/warmbly/internal/models"
	"github.com/warmbly/warmbly/internal/pkg/buyingsignals"
	"github.com/warmbly/warmbly/internal/pkg/techdetect"
)

// ProfileSource is the workspace's ideal customer profile as the fit score reads it.
type ProfileSource func(ctx context.Context, orgID uuid.UUID) (buyingsignals.Profile, bool)

// AdsChecker says whether a company has ads live (the Meta Ad Library).
// ok is false when it could not tell.
type AdsChecker interface {
	AdsRunning(ctx context.Context, company, country string) (running, ok bool)
}

// shopifyMaxBody bounds a Shopify JSON answer.
const shopifyMaxBody = 4 << 20

// shopifyCatalog reads a Shopify store's product count (/meta.json) and its
// prices (/products.json, the first 250 products). size is -1 when unknown.
func (c *Crawler) shopifyCatalog(ctx context.Context, site string) (size int, prices []float64) {
	size = -1
	base, err := url.Parse(site)
	if err != nil || base.Host == "" {
		return size, nil
	}
	base.Path, base.RawQuery, base.Fragment = "", "", ""
	rules := c.robots(ctx, base)
	get := func(path string, into any) bool {
		u := *base
		u.Path = path
		if path == "/products.json" {
			u.RawQuery = "limit=250"
		}
		if rules != nil && !rules.allowed(&u) {
			return false
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
		if err != nil {
			return false
		}
		req.Header.Set("User-Agent", c.userAgent)
		req.Header.Set("Accept", "application/json")
		resp, err := c.client.Do(req)
		if err != nil {
			return false
		}
		defer func() { _ = resp.Body.Close() }()
		if resp.StatusCode != http.StatusOK {
			return false
		}
		return json.NewDecoder(io.LimitReader(resp.Body, shopifyMaxBody)).Decode(into) == nil
	}
	var meta struct {
		Count *int `json:"published_products_count"`
	}
	if get("/meta.json", &meta) && meta.Count != nil {
		size = *meta.Count
	}
	var products struct {
		Products []struct {
			Variants []struct {
				Price string `json:"price"`
			} `json:"variants"`
		} `json:"products"`
	}
	if get("/products.json", &products) {
		for _, p := range products.Products {
			if len(p.Variants) == 0 {
				continue
			}
			if v, err := strconv.ParseFloat(p.Variants[0].Price, 64); err == nil && v > 0 {
				prices = append(prices, v)
			}
		}
		if size < 0 && len(products.Products) < 250 {
			size = len(products.Products)
		}
	}
	return size, prices
}

func median(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	s := append([]float64(nil), xs...)
	sort.Float64s(s)
	if len(s)%2 == 1 {
		return s[len(s)/2]
	}
	return (s[len(s)/2-1] + s[len(s)/2]) / 2
}

// hiringPage is the first page or link that points at a jobs page.
func hiringPage(pages []ReadPage) bool {
	for _, p := range pages {
		if buyingsignals.IsHiringLink(p.URL) {
			return true
		}
		for _, l := range p.Links {
			if buyingsignals.IsHiringLink(l) {
				return true
			}
		}
	}
	return false
}

// applyBuyingSignals adds the catalog, hiring, ads and fit score facts to a
// lead after its site was read.
func (s *Service) applyBuyingSignals(ctx context.Context, crawler *Crawler, l *models.Lead, res *CrawlResult) {
	// DNS shows the mailbox provider and sending tools even when the site turns readers away.
	fromDNS := dnsTech(ctx, l.Domain)
	if !res.Site.Reachable {
		l.Site.Tech = techdetect.Merge(techLimit, l.Site.Tech, fromDNS)
		s.applyFirmographics(ctx, l, res, nil)
		return
	}
	l.Site.Tech = techdetect.Merge(techLimit, detectTech(res.HomeHTML), fromDNS)
	f := buyingsignals.Facts{Platform: l.Site.Platform, SiteSignals: l.Site.Signals, CatalogSize: -1,
		Hiring: hiringPage(res.Pages) || l.Provider == models.LeadProviderJobs, ReviewCount: l.ReviewCount}
	f.Tech = l.Site.Tech
	// The company's own feed is its recent news, and a funding round when a post announces one.
	l.Site.News = crawler.readNews(ctx, firstNonEmpty(l.Site.FinalURL, l.Website), res.HomeHTML, l.Site.Platform)
	f.RecentNews, f.RaisedFunding = newsSignals(l.Site.News, crawler.now())
	// Open roles on a public job board are the hiring signal with evidence behind it.
	l.Site.OpenRoles, l.Site.JobBoard = nil, ""
	if b, ok := findBoard(res); ok {
		if roles := atsRoles(ctx, b); len(roles) > 0 {
			l.Site.OpenRoles, l.Site.JobBoard = roles, b.kind
			f.Hiring = true
		}
	}
	if strings.EqualFold(l.Site.Platform, "Shopify") {
		size, prices := crawler.shopifyCatalog(ctx, firstNonEmpty(l.Site.FinalURL, l.Website))
		f.CatalogSize, f.MedianPrice = size, median(prices)
		if len(prices) > 0 {
			lo, hi := prices[0], prices[0]
			for _, p := range prices {
				lo, hi = min(lo, p), max(hi, p)
			}
			l.Site.PriceMin, l.Site.PriceMax = lo, hi
		}
	}
	if s.Ads != nil && l.Name != "" {
		if running, ok := s.Ads.AdsRunning(ctx, l.Name, l.Country); ok {
			f.AdsRunning = &running
			l.Site.AdsRunning = &running
		}
	}
	var kvk *KvKProfile
	if s.KvK != nil && (l.Country == "" || strings.EqualFold(l.Country, "NL") || strings.HasSuffix(l.Domain, ".nl")) {
		if p, ok := s.KvK.Lookup(ctx, l.Name, l.City); ok {
			kvk = &p
			l.Site.KvKNumber, l.Site.LegalForm = p.Number, p.LegalForm
		}
	}
	l.Site.CatalogSize = f.CatalogSize
	l.Site.MedianPrice = f.MedianPrice
	l.Site.Hiring = f.Hiring
	l.Site.BuyingSignals = buyingsignals.Detect(f)
	if s.Profile != nil {
		if p, ok := s.Profile(ctx, l.OrganizationID); ok {
			var text strings.Builder
			for _, pg := range res.Pages {
				text.WriteString(pg.Title + " " + pg.Text + " ")
				if text.Len() > 20000 {
					break
				}
			}
			score, disq := buyingsignals.Fit(p, buyingsignals.Company{Name: l.Name, Category: l.Category, City: l.City,
				Region: l.Region, Country: l.Country, Text: text.String(), Signals: l.Site.BuyingSignals})
			l.Site.FitScore = &score
			l.Site.FitDisqualifier = disq
		}
	}
	s.applyFirmographics(ctx, l, res, kvk)
}
