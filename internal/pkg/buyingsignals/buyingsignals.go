// Package buyingsignals turns what a site read found into buying signals and a
// fit score against a workspace's ideal customer profile. Deterministic: no
// model calls, so the same site always scores the same.
package buyingsignals

import (
	"regexp"
	"sort"
	"strings"
)

// Def is one signal a workspace can choose to count.
type Def struct {
	Key         string `json:"key"`
	Label       string `json:"label"`
	Description string `json:"description"`
}

// Catalog is every signal, in display order.
var Catalog = []Def{
	{"shopify", "Shopify store", "The site runs on Shopify."},
	{"woocommerce", "WooCommerce store", "The site sells through WooCommerce."},
	{"wordpress", "WordPress site", "The site is built on WordPress."},
	{"wix", "Wix or Squarespace site", "The site is built with a hosted site builder."},
	{"large_catalog", "Large catalog", "The store lists 100 products or more."},
	{"small_catalog", "Small catalog", "The store lists 25 products or fewer."},
	{"low_prices", "Low prices", "Typical product price under 30."},
	{"high_prices", "High prices", "Typical product price of 150 or more."},
	{"ads_running", "Running ads", "Ads are live in the Meta Ad Library."},
	{"hiring", "Hiring", "The site has a jobs or careers page."},
	{"recent_news", "Recent news", "Posted on its own blog or news feed in the last 90 days."},
	{"raised_funding", "Raised funding", "Announced a funding round on its own news feed in the last year."},
	{"no_online_booking", "No online booking", "No booking or scheduling tool on the site."},
	{"missing_reviews", "Few reviews", "Fewer than 5 reviews on the map listing."},
	{"outdated_site", "Outdated site", "Old copyright year, no HTTPS or not mobile friendly."},
	{"no_analytics", "No analytics", "No analytics or ad pixel on the site."},
}

// Known reports whether key is a signal in the catalog.
func Known(key string) bool {
	for _, d := range Catalog {
		if d.Key == key {
			return true
		}
	}
	return false
}

// Facts is what a site read and the listing found about one company.
type Facts struct {
	Platform string
	// Tech is technologies detected on the home page (techdetect names).
	Tech []string
	// SiteSignals are the lead finder's site labels ("Online booking", "No HTTPS").
	SiteSignals []string
	// CatalogSize is the number of products a store lists; -1 when unknown.
	CatalogSize int
	// MedianPrice is the store's typical price; 0 when unknown.
	MedianPrice float64
	Hiring      bool
	// RecentNews and RaisedFunding come from the company's own news feed.
	RecentNews    bool
	RaisedFunding bool
	// ReviewCount is nil when the listing carries no reviews field.
	ReviewCount *int
	// AdsRunning is nil when the Ad Library was not asked.
	AdsRunning *bool
}

func has(xs []string, prefix string) bool {
	for _, x := range xs {
		if strings.HasPrefix(strings.ToLower(x), strings.ToLower(prefix)) {
			return true
		}
	}
	return false
}

// Detect lists the catalog signals the facts show, sorted.
func Detect(f Facts) []string {
	set := map[string]bool{}
	platform := strings.ToLower(f.Platform)
	tech := strings.ToLower(strings.Join(f.Tech, ","))
	switch {
	case platform == "shopify" || strings.Contains(tech, "shopify"):
		set["shopify"] = true
	case strings.Contains(tech, "woocommerce") || platform == "woocommerce":
		set["woocommerce"] = true
	}
	if platform == "wordpress" || strings.Contains(tech, "wordpress") {
		set["wordpress"] = true
	}
	if platform == "wix" || platform == "squarespace" || strings.Contains(tech, "wix") || strings.Contains(tech, "squarespace") {
		set["wix"] = true
	}
	if f.CatalogSize >= 100 {
		set["large_catalog"] = true
	} else if f.CatalogSize > 0 && f.CatalogSize <= 25 {
		set["small_catalog"] = true
	}
	if f.MedianPrice > 0 && f.MedianPrice < 30 {
		set["low_prices"] = true
	} else if f.MedianPrice >= 150 {
		set["high_prices"] = true
	}
	if f.AdsRunning != nil && *f.AdsRunning {
		set["ads_running"] = true
	}
	if f.Hiring {
		set["hiring"] = true
	}
	if f.RecentNews {
		set["recent_news"] = true
	}
	if f.RaisedFunding {
		set["raised_funding"] = true
	}
	if len(f.SiteSignals) > 0 && !has(f.SiteSignals, "Online booking") {
		set["no_online_booking"] = true
	}
	if f.ReviewCount != nil && *f.ReviewCount < 5 {
		set["missing_reviews"] = true
	}
	if has(f.SiteSignals, "Outdated footer") || has(f.SiteSignals, "No HTTPS") || has(f.SiteSignals, "Not mobile friendly") {
		set["outdated_site"] = true
	}
	if has(f.SiteSignals, "No analytics") {
		set["no_analytics"] = true
	}
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// hiringPath finds a careers page by its address or link text.
var hiringPath = regexp.MustCompile(`(?i)(vacature|werken-bij|werkenbij|werken bij|careers?|jobs?|join-us|kom-werken|stage|we-are-hiring|personeel-gezocht)`)

// IsHiringLink reports whether a link (its address or text) points at a jobs page.
func IsHiringLink(s string) bool { return hiringPath.MatchString(s) }

// Profile is the part of an ideal customer profile the fit score reads.
type Profile struct {
	Industries, Regions, Disqualifiers, Signals []string
}

// Company is what the fit score reads about one company.
type Company struct {
	Name, Category, City, Region, Country, Text string
	Signals                                     []string
}

// Fit scores a company 0 to 100 against a profile: industry match up to 30,
// region match up to 20, and the share of the profile's chosen signals the
// company shows up to 50. A disqualifier match scores 0. disq names it.
func Fit(p Profile, c Company) (score int, disq string) {
	hay := strings.ToLower(strings.Join([]string{c.Name, c.Category, c.Text}, " "))
	for _, d := range p.Disqualifiers {
		if d = strings.ToLower(strings.TrimSpace(d)); d != "" && strings.Contains(hay, d) {
			return 0, d
		}
	}
	industry := 15
	if len(p.Industries) > 0 {
		industry = 0
		for _, i := range p.Industries {
			if i = strings.ToLower(strings.TrimSpace(i)); i != "" && strings.Contains(hay, i) {
				industry = 30
				break
			}
		}
	}
	place := strings.ToLower(strings.Join([]string{c.City, c.Region, c.Country}, " "))
	region := 10
	if len(p.Regions) > 0 {
		region = 0
		for _, r := range p.Regions {
			if r = strings.ToLower(strings.TrimSpace(r)); r != "" && strings.Contains(place, r) {
				region = 20
				break
			}
		}
	}
	signals := 25
	if len(p.Signals) > 0 {
		hit := 0
		for _, want := range p.Signals {
			for _, got := range c.Signals {
				if want == got {
					hit++
					break
				}
			}
		}
		signals = 50 * hit / len(p.Signals)
	}
	return industry + region + signals, ""
}
