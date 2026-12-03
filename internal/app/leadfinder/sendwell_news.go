package leadfinder

import (
	"context"
	"encoding/xml"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/warmbly/warmbly/internal/models"
)

// Sendwell: a company's recent news from the feed its own site publishes (its
// blog or press page as RSS or Atom), so no news service is needed. Funding
// announcements among those posts are a buying signal of their own.

const (
	// newsKeep is how many recent posts a lead keeps.
	newsKeep = 5
	// newsMaxAge is how old a post may be and still count.
	newsMaxAge = 365 * 24 * time.Hour
	// newsRecent is how fresh a post must be for the recent news signal.
	newsRecent = 90 * 24 * time.Hour
)

var (
	feedLink = regexp.MustCompile(`(?is)<link\b[^>]*\btype=["']application/(?:rss|atom)\+xml["'][^>]*>`)
	hrefAttr = regexp.MustCompile(`(?is)\bhref=["']([^"']+)["']`)
	// fundingWords name a funding round in a headline, in English, Dutch and German.
	fundingWords = regexp.MustCompile(`(?i)\b(raise[sd]?|raising|funding round|series [a-e]\b|seed round|pre-seed|investment round|secures? \S+ (?:million|m|bn)|financieringsronde|investering(?:sronde)?|kapitaalinjectie|finanzierungsrunde|investitionsrunde)`)
	// newsSection is a link to the site's own blog, news or press section.
	newsSection = regexp.MustCompile(`(?i)\bhref=["']((?:https?://[^"'/]+)?\.?/(?:[a-z]{2}(?:-[a-z]{2})?/)?(?:blog|news|newsroom|press|insights|nieuws|actueel|aktuelles))(?:[/?#][^"']*)?["']`)
	// commentFeed is a feed of comments rather than posts.
	commentFeed = regexp.MustCompile(`(?i)/comments/feed|comments-rss`)
)

// feedURLs are the feeds a home page links to, absolute, best first, and the
// WordPress default when the site runs WordPress and names none.
func feedURLs(home, html, platform string) []string {
	base, err := url.Parse(home)
	if err != nil || base.Host == "" {
		return nil
	}
	var out []string
	add := func(raw string) {
		u, err := base.Parse(strings.TrimSpace(raw))
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || commentFeed.MatchString(u.Path) {
			return
		}
		// Only the company's own feeds; a feed on another host is someone else's news.
		if registrable(u.Hostname()) != registrable(base.Hostname()) {
			return
		}
		if s := u.String(); !containsStr(out, s) && len(out) < 3 {
			out = append(out, s)
		}
	}
	for _, tag := range feedLink.FindAllString(html, 10) {
		if m := hrefAttr.FindStringSubmatch(tag); m != nil {
			add(m[1])
		}
	}
	if len(out) == 0 && strings.EqualFold(platform, "WordPress") {
		add("/feed/")
	}
	// No feed named: try the usual feed paths under the blog or news section the home page links to.
	if len(out) == 0 {
		if m := newsSection.FindStringSubmatch(html); m != nil {
			section := strings.TrimSuffix(m[1], "/")
			for _, suffix := range []string{"/rss.xml", "/feed", "/feed.xml"} {
				add(section + suffix)
			}
		}
	}
	return out
}

// feedDoc reads both RSS 2.0 and Atom.
type feedDoc struct {
	Items []struct {
		Title   string `xml:"title"`
		Link    string `xml:"link"`
		PubDate string `xml:"pubDate"`
		Date    string `xml:"date"`
	} `xml:"channel>item"`
	Entries []struct {
		Title string `xml:"title"`
		Links []struct {
			Href string `xml:"href,attr"`
			Rel  string `xml:"rel,attr"`
		} `xml:"link"`
		Updated   string `xml:"updated"`
		Published string `xml:"published"`
	} `xml:"entry"`
}

var feedDateLayouts = []string{time.RFC1123Z, time.RFC1123, time.RFC3339, "Mon, 2 Jan 2006 15:04:05 -0700", "Mon, 2 Jan 2006 15:04:05 MST", "2006-01-02T15:04:05Z07:00", "2006-01-02"}

func parseFeedDate(s string) time.Time {
	s = strings.TrimSpace(s)
	for _, l := range feedDateLayouts {
		if t, err := time.Parse(l, s); err == nil {
			return t
		}
	}
	return time.Time{}
}

// parseFeed returns a feed's dated posts, newest first.
func parseFeed(body []byte) []models.LeadNews {
	var d feedDoc
	if err := xml.Unmarshal(body, &d); err != nil {
		return nil
	}
	var out []models.LeadNews
	add := func(title, link, date string) {
		title = strings.Join(strings.Fields(title), " ")
		t := parseFeedDate(date)
		if title == "" || t.IsZero() {
			return
		}
		out = append(out, models.LeadNews{Title: truncate(title, 200), URL: strings.TrimSpace(link), Date: t.UTC()})
	}
	for _, it := range d.Items {
		add(it.Title, it.Link, firstNonEmpty(it.PubDate, it.Date))
	}
	for _, e := range d.Entries {
		link := ""
		for _, l := range e.Links {
			if l.Rel == "" || l.Rel == "alternate" {
				link = l.Href
				break
			}
		}
		add(e.Title, link, firstNonEmpty(e.Published, e.Updated))
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Date.After(out[j].Date) })
	return out
}

// readNews fetches the company's own feeds and keeps the recent posts.
func (c *Crawler) readNews(ctx context.Context, home, html, platform string) []models.LeadNews {
	now := c.now()
	for _, f := range feedURLs(home, html, platform) {
		fctx, cancel := context.WithTimeout(ctx, 8*time.Second)
		req, err := http.NewRequestWithContext(fctx, http.MethodGet, f, nil)
		if err != nil {
			cancel()
			continue
		}
		req.Header.Set("User-Agent", c.userAgent)
		req.Header.Set("Accept", "application/rss+xml, application/atom+xml, application/xml;q=0.9, text/xml;q=0.8")
		resp, err := c.client.Do(req)
		if err != nil {
			cancel()
			continue
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
		_ = resp.Body.Close()
		cancel()
		if resp.StatusCode != http.StatusOK {
			continue
		}
		var keep []models.LeadNews
		for _, n := range parseFeed(body) {
			if now.Sub(n.Date) <= newsMaxAge && n.Date.Before(now.Add(24*time.Hour)) {
				keep = append(keep, n)
			}
			if len(keep) == newsKeep {
				break
			}
		}
		if len(keep) > 0 {
			return keep
		}
	}
	return nil
}

// newsSignals says whether the posts are recent and whether one announces funding.
func newsSignals(news []models.LeadNews, now time.Time) (recent, funding bool) {
	for _, n := range news {
		if now.Sub(n.Date) <= newsRecent {
			recent = true
		}
		if fundingWords.MatchString(n.Title) {
			funding = true
		}
	}
	return recent, funding
}
