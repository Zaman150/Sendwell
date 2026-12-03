package leadfinder

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/warmbly/warmbly/internal/models"
)

// MetaGraphBase is Meta's Graph API.
const MetaGraphBase = "https://graph.facebook.com/v21.0"

// Where an address from a business profile came from.
const (
	emailSourceFacebook  = "facebook"
	emailSourceInstagram = "instagram"
)

// metaGraph is a rate-limited Graph API client: one request a second.
type metaGraph struct {
	Token  string
	Base   string
	Client *http.Client

	mu   sync.Mutex
	next time.Time
}

func newMetaGraph(token string) *metaGraph {
	token = strings.TrimSpace(token)
	if token == "" {
		return nil
	}
	return &metaGraph{Token: token, Base: MetaGraphBase, Client: &http.Client{Timeout: 10 * time.Second}}
}

func (g *metaGraph) get(ctx context.Context, path string, q url.Values, into any) bool {
	g.mu.Lock()
	at := g.next
	if now := time.Now(); at.Before(now) {
		at = now
	}
	g.next = at.Add(time.Second)
	g.mu.Unlock()
	select {
	case <-ctx.Done():
		return false
	case <-time.After(time.Until(at)):
	}
	if q == nil {
		q = url.Values{}
	}
	q.Set("access_token", g.Token)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, g.Base+path+"?"+q.Encode(), nil)
	if err != nil {
		return false
	}
	resp, err := g.Client.Do(req)
	if err != nil {
		return false
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return false
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(into) == nil
}

// FacebookPages reads public business pages through the Graph API, which
// needs an app with Page Public Metadata Access. Off without a token.
type FacebookPages struct{ g *metaGraph }

// NewFacebookPages returns nil without a token.
func NewFacebookPages(token string) *FacebookPages {
	g := newMetaGraph(token)
	if g == nil {
		return nil
	}
	return &FacebookPages{g: g}
}

// InstagramBusiness reads public business and creator profiles through the
// Instagram Graph API's Business Discovery, which asks on behalf of the
// operator's own Instagram business account. Off without both settings.
type InstagramBusiness struct {
	g         *metaGraph
	accountID string
}

// NewInstagramBusiness returns nil unless the token and account id are set.
func NewInstagramBusiness(token, accountID string) *InstagramBusiness {
	g := newMetaGraph(token)
	accountID = strings.TrimSpace(accountID)
	if g == nil || accountID == "" {
		return nil
	}
	return &InstagramBusiness{g: g, accountID: accountID}
}

var (
	fbReserved = map[string]bool{"sharer": true, "sharer.php": true, "share": true, "dialog": true, "plugins": true, "tr": true,
		"login": true, "groups": true, "events": true, "watch": true, "photo": true, "photo.php": true, "story.php": true, "hashtag": true, "people": true}
	fbNumericID = regexp.MustCompile(`^\d{5,20}$`)
	fbName      = regexp.MustCompile(`^[A-Za-z0-9.\-]{2,80}$`)
	igName      = regexp.MustCompile(`^[A-Za-z0-9._]{1,30}$`)
)

// facebookPageID is the page username or id in a Facebook URL; empty when the
// URL is not a page (a group, a person's profile by id, a share link).
func facebookPageID(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || !strings.HasSuffix(strings.ToLower(u.Hostname()), "facebook.com") {
		return ""
	}
	parts := strings.FieldsFunc(u.Path, func(r rune) bool { return r == '/' })
	if len(parts) == 0 {
		return ""
	}
	if strings.EqualFold(parts[0], "pages") {
		// /pages/Name/123456 or /pages/category/Name-123456
		last := parts[len(parts)-1]
		if i := strings.LastIndex(last, "-"); i >= 0 && fbNumericID.MatchString(last[i+1:]) {
			return last[i+1:]
		}
		if fbNumericID.MatchString(last) {
			return last
		}
		return ""
	}
	if strings.EqualFold(parts[0], "profile.php") {
		// A person's profile; pages are not addressed this way.
		return ""
	}
	if fbReserved[strings.ToLower(parts[0])] || !fbName.MatchString(parts[0]) {
		return ""
	}
	return parts[0]
}

// instagramUsername is the username in an Instagram profile URL.
func instagramUsername(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || !strings.HasSuffix(strings.ToLower(u.Hostname()), "instagram.com") {
		return ""
	}
	parts := strings.FieldsFunc(u.Path, func(r rune) bool { return r == '/' })
	if len(parts) == 0 {
		return ""
	}
	switch strings.ToLower(parts[0]) {
	case "p", "reel", "reels", "explore", "stories", "tv", "accounts":
		return ""
	}
	if !igName.MatchString(parts[0]) {
		return ""
	}
	return strings.ToLower(parts[0])
}

// Page reads a public business page. ok is false when it could not.
func (f *FacebookPages) Page(ctx context.Context, pageURL string) (models.LeadSocialProfile, bool) {
	id := facebookPageID(pageURL)
	if f == nil || id == "" {
		return models.LeadSocialProfile{}, false
	}
	var p struct {
		Name      string   `json:"name"`
		Category  string   `json:"category"`
		About     string   `json:"about"`
		Emails    []string `json:"emails"`
		Phone     string   `json:"phone"`
		Website   string   `json:"website"`
		FanCount  int      `json:"fan_count"`
		Followers int      `json:"followers_count"`
		Link      string   `json:"link"`
	}
	q := url.Values{"fields": {"name,category,about,emails,phone,website,fan_count,followers_count,link"}}
	if !f.g.get(ctx, "/"+url.PathEscape(id), q, &p) || p.Name == "" {
		return models.LeadSocialProfile{}, false
	}
	now := time.Now()
	out := models.LeadSocialProfile{URL: firstNonEmpty(p.Link, pageURL), Name: p.Name, Category: p.Category, About: clipText(p.About, 500),
		Phone: p.Phone, Website: firstWord(p.Website), Followers: max(p.Followers, p.FanCount), CheckedAt: &now}
	for _, e := range p.Emails {
		if e = acceptEmail(e); e != "" {
			out.Email = e
			break
		}
	}
	return out, true
}

// Rating reads a page's star rating and how many ratings it rests on. It is a
// request of its own: a token without access to ratings fails only this one.
func (f *FacebookPages) Rating(ctx context.Context, pageURL string) (float64, *int, bool) {
	id := facebookPageID(pageURL)
	if f == nil || id == "" {
		return 0, nil, false
	}
	var p struct {
		Rating *float64 `json:"overall_star_rating"`
		Count  *int     `json:"rating_count"`
	}
	q := url.Values{"fields": {"overall_star_rating,rating_count"}}
	if !f.g.get(ctx, "/"+url.PathEscape(id), q, &p) || p.Rating == nil || *p.Rating <= 0 || *p.Rating > 5 {
		return 0, nil, false
	}
	return *p.Rating, p.Count, true
}

// Profile reads a public Instagram business or creator profile. ok is false
// when it could not (a personal account is not visible to Business Discovery).
func (ig *InstagramBusiness) Profile(ctx context.Context, profileURL string) (models.LeadSocialProfile, bool) {
	name := instagramUsername(profileURL)
	if ig == nil || name == "" {
		return models.LeadSocialProfile{}, false
	}
	var p struct {
		BusinessDiscovery struct {
			Username  string `json:"username"`
			Name      string `json:"name"`
			Biography string `json:"biography"`
			Website   string `json:"website"`
			Followers int    `json:"followers_count"`
			Media     int    `json:"media_count"`
		} `json:"business_discovery"`
	}
	q := url.Values{"fields": {"business_discovery.username(" + name + "){username,name,biography,website,followers_count,media_count}"}}
	if !ig.g.get(ctx, "/"+url.PathEscape(ig.accountID), q, &p) || p.BusinessDiscovery.Username == "" {
		return models.LeadSocialProfile{}, false
	}
	b := p.BusinessDiscovery
	now := time.Now()
	out := models.LeadSocialProfile{URL: "https://www.instagram.com/" + b.Username + "/", Name: b.Name, About: clipText(b.Biography, 500),
		Website: firstWord(b.Website), Followers: b.Followers, Posts: b.Media, CheckedAt: &now}
	// Many brands put their address in the bio.
	bio := obfuscDot.ReplaceAllString(obfuscAt.ReplaceAllString(b.Biography, "@"), ".")
	for _, m := range emailInText.FindAllString(bio, 5) {
		if e := acceptEmail(m); e != "" {
			out.Email = e
			break
		}
	}
	return out, true
}

func clipText(s string, n int) string {
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

func firstWord(s string) string {
	if f := strings.Fields(s); len(f) > 0 {
		return f[0]
	}
	return ""
}

// applySocialProfiles reads the lead's Facebook page and Instagram profile
// when configured, keeps what they say on the lead, fills a missing phone or
// website, and returns any address they publish.
func (s *Service) applySocialProfiles(ctx context.Context, l *models.Lead) []FoundEmail {
	var found []FoundEmail
	add := func(p models.LeadSocialProfile, source string) {
		if p.Email != "" {
			found = append(found, FoundEmail{Email: p.Email, URL: p.URL, Source: source})
		}
		if l.Phone == "" && p.Phone != "" {
			l.Phone = p.Phone
		}
		if l.Website == "" && p.Website != "" {
			if u, err := url.Parse(normalizeSiteURL(p.Website)); err == nil && u.Host != "" {
				host := strings.ToLower(u.Hostname())
				if !strings.Contains(host, "facebook.com") && !strings.Contains(host, "instagram.com") && !strings.Contains(host, "linktr.ee") {
					l.Website = u.String()
					l.Domain = strings.TrimPrefix(host, "www.")
				}
			}
		}
	}
	if s.Facebook != nil && l.Socials["facebook"] != "" {
		if p, ok := s.Facebook.Page(ctx, l.Socials["facebook"]); ok {
			l.Site.Facebook = &p
			add(p, emailSourceFacebook)
		}
	}
	if s.Instagram != nil && l.Socials["instagram"] != "" {
		if p, ok := s.Instagram.Profile(ctx, l.Socials["instagram"]); ok {
			l.Site.Instagram = &p
			add(p, emailSourceInstagram)
		}
	}
	return found
}

func normalizeSiteURL(s string) string {
	s = strings.TrimSpace(s)
	if s != "" && !strings.Contains(s, "://") {
		s = "https://" + s
	}
	return s
}
