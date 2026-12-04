package leadfinder

import (
	"context"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/warmbly/warmbly/internal/models"
	"github.com/warmbly/warmbly/internal/pkg/generation"
)

// Sendwell: owners of small local businesses are rarely on their website or
// LinkedIn, but business directories name them ("Mr. John Smith, Owner" on a
// BBB profile). This searches for the owner and reads the BBB profile.

var (
	// "John Smith, Owner", "Mr. John Smith, President", "Jane Doe - Founder".
	nameThenRole = regexp.MustCompile(`(?:\b(?:Mr|Mrs|Ms|Miss|Dr)\.?\s+)?(\p{Lu}[\p{L}'’-]+(?:\s+\p{Lu}\.)?(?:\s+\p{Lu}[\p{L}'’-]+){1,2})\s*[,(–-]\s*((?i:owner|co-?owner|president|founder|co-?founder|ceo|general manager|managing member|managing partner|principal|proprietor))\b`)
	honorific    = regexp.MustCompile(`^(?:Mr|Mrs|Ms|Miss|Dr)\.?\s+`)
	// notAName are words page furniture puts where a name would be.
	notAName = map[string]bool{"contact": true, "information": true, "business": true, "management": true, "hours": true, "services": true,
		"service": true, "company": true, "customer": true, "reviews": true, "details": true, "location": true, "about": true, "our": true,
		"the": true, "auto": true, "repair": true, "center": true, "team": true, "staff": true, "phone": true, "email": true, "website": true}
)

func looksLikeName(name string) bool {
	for _, w := range strings.Fields(strings.ToLower(name)) {
		if notAName[strings.Trim(w, ".,")] {
			return false
		}
	}
	return true
}

// ownerQueries are the searches that tend to name who runs a business.
func ownerQueries(l *models.Lead) []string {
	name := `"` + strings.TrimSpace(l.Name) + `"`
	where := strings.TrimSpace(firstNonEmpty(l.City, l.Region))
	qs := []string{strings.TrimSpace(name + " " + where + " owner")}
	// The BBB only covers the US and Canada.
	if c := strings.ToUpper(l.Country); c == "US" || c == "CA" || c == "" {
		qs = append(qs, strings.TrimSpace("site:bbb.org "+name+" "+where))
	}
	return qs
}

// ownersFromText finds "Name, Owner" and "Owner: Name" in text about the business.
func ownersFromText(text, link string) []FoundPerson {
	var out []FoundPerson
	seen := map[string]bool{}
	add := func(name, title string) {
		name = strings.TrimSpace(honorific.ReplaceAllString(strings.TrimSpace(name), ""))
		if !foundNameOK(name) || !looksLikeName(name) || seen[strings.ToLower(name)] || len(out) >= 5 {
			return
		}
		seen[strings.ToLower(name)] = true
		first, last, _ := strings.Cut(name, " ")
		out = append(out, FoundPerson{Name: name, First: first, Last: last, Title: title,
			Seniority: seniorityOf(title), Source: models.LeadPersonPage, URL: link})
	}
	for _, m := range nameThenRole.FindAllStringSubmatch(text, 5) {
		add(m[1], titleCase(strings.ToLower(m[2])))
	}
	for _, m := range roleThenName.FindAllStringSubmatch(text, 5) {
		add(m[2], roleLabel(m[1]))
	}
	return out
}

// searchOwners asks the web, then the business's BBB profile, who runs it.
func (s *Service) searchOwners(ctx context.Context, l *models.Lead, tools webTools, search func(query, key string) []generation.SearchResult) []FoundPerson {
	key := strings.Join(nameTokens(l.Name), " ")
	if key == "" {
		return nil
	}
	var out []FoundPerson
	var profiles []string
	queries := ownerQueries(l)
	keys := make([]string, len(queries))
	for i := range queries {
		keys[i] = ":owner" + string(rune('0'+i))
	}
	for _, results := range searchEach(search, queries, keys) {
		for _, r := range results {
			text := r.Title + " " + r.Snippet
			if strings.Contains(folded(text), key) {
				out = append(out, ownersFromText(text, r.URL)...)
			}
			// A LinkedIn profile that names the business: "Timothy Evans - Evans Motors llc | LinkedIn".
			out = append(out, peopleFromResults([]generation.SearchResult{r}, l)...)
			if u, err := url.Parse(r.URL); err == nil && strings.HasSuffix(u.Hostname(), "bbb.org") && strings.Contains(u.Path, "/profile/") && len(profiles) < 1 {
				profiles = append(profiles, r.URL)
			}
		}
	}
	out = likelyOwners(dedupeFound(out), l)
	// The profile page lists "Business Management"; a reader gets past its bot check.
	if len(out) == 0 && len(profiles) > 0 && tools.crawler != nil && tools.crawler.fallback != nil {
		rctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
		if p, err := tools.crawler.fallback.Read(rctx, profiles[0]); err == nil && p != nil {
			text := plainText(p.HTML)
			if i := strings.Index(text, "Business Management"); i >= 0 {
				text = text[i:min(len(text), i+600)]
			} else if i := strings.Index(text, "Principal Contacts"); i >= 0 {
				text = text[i:min(len(text), i+600)]
			}
			out = append(out, ownersFromText(text, profiles[0])...)
		}
	}
	return out
}

// searchEach runs independent queries side by side and returns their results in order.
func searchEach(search func(query, key string) []generation.SearchResult, queries, keys []string) [][]generation.SearchResult {
	out := make([][]generation.SearchResult, len(queries))
	var wg sync.WaitGroup
	for i := range queries {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			out[i] = search(queries[i], keys[i])
		}(i)
	}
	wg.Wait()
	return out
}

// registryNamesHead reports whether a register already named who runs the lead: a practice's
// authorised official with an owner or executive title, or the practitioner whose own listing it is.
func (s *Service) registryNamesHead(ctx context.Context, l *models.Lead) bool {
	known, err := s.Repo.PeopleForLeads(ctx, l.OrganizationID, []uuid.UUID{l.ID})
	if err != nil {
		return false
	}
	for _, p := range known[l.ID] {
		if p.Source != models.LeadPersonRegistry {
			continue
		}
		if p.Seniority == models.LeadSeniorityOwner || p.Seniority == models.LeadSeniorityExecutive || strings.EqualFold(p.Name, l.Name) {
			return true
		}
	}
	return false
}

// hasDecisionMaker reports whether someone found runs the business.
func hasDecisionMaker(people []FoundPerson) bool {
	for _, p := range people {
		if p.Seniority == models.LeadSeniorityOwner || p.Seniority == models.LeadSeniorityExecutive {
			return true
		}
	}
	return false
}

func dedupeFound(in []FoundPerson) []FoundPerson {
	seen := map[string]bool{}
	out := in[:0]
	for _, p := range in {
		k := strings.ToLower(p.Name)
		if !seen[k] {
			seen[k] = true
			out = append(out, p)
		}
	}
	return out
}

// likelyOwners marks someone with no title whose surname is in the business's
// name (Timothy Evans at Evans Motors) as its likely owner.
func likelyOwners(people []FoundPerson, l *models.Lead) []FoundPerson {
	words := map[string]bool{}
	for _, w := range nameTokens(l.Name) {
		words[w] = true
	}
	for i := range people {
		p := &people[i]
		if p.Title != "" || p.Last == "" {
			continue
		}
		if last := nameTokens(p.Last); len(last) > 0 && words[last[len(last)-1]] {
			p.Title, p.Seniority = "Likely owner", models.LeadSeniorityOwner
		}
	}
	return people
}
