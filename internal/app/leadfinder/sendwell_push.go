package leadfinder

import (
	"context"
	"sort"
	"strings"

	"github.com/google/uuid"

	"github.com/warmbly/warmbly/internal/models"
)

// supabaseStatus maps a confidence label to the email_status the Supabase
// import reads; guesses and invalid addresses are never pushed.
func supabaseStatus(confidence string, acceptsAll bool) string {
	switch confidence {
	case ConfidenceVerified:
		return "valid"
	case ConfidenceRisky:
		if acceptsAll {
			return "catch-all"
		}
		return "unknown"
	}
	return ""
}

func socialsText(m map[string]string) string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var out []string
	for _, k := range keys {
		if m[k] != "" {
			out = append(out, m[k])
		}
	}
	return strings.Join(out, " ")
}

// PushRows turns the selected leads and their people into rows in the shape
// the Supabase import reads (name, company, domain, email, email_status,
// phone, socials, linkedin_url, source, scraped_at). Guessed and invalid
// addresses are left out and counted in skipped.
func (s *Service) PushRows(ctx context.Context, orgID uuid.UUID, sel *models.LeadSelection) (rows []map[string]any, skipped int, err error) {
	ids, err := s.Resolve(ctx, orgID, sel)
	if err != nil {
		return nil, 0, err
	}
	seen := map[string]bool{}
	add := func(r map[string]any) {
		email := strings.ToLower(r["email"].(string))
		if seen[email] {
			return
		}
		seen[email] = true
		r["email"] = email
		rows = append(rows, r)
	}
	for start := 0; start < len(ids); start += 500 {
		batch := ids[start:min(start+500, len(ids))]
		leads, err := s.Repo.LeadsByIDs(ctx, orgID, batch)
		if err != nil {
			return nil, 0, err
		}
		people, err := s.Repo.PeopleForLeads(ctx, orgID, batch)
		if err != nil {
			return nil, 0, err
		}
		for i := range leads {
			l := &leads[i]
			found := ""
			if l.EnrichedAt != nil {
				found = stamp(l.EnrichedAt)
			}
			for _, p := range people[l.ID] {
				if p.Email == "" {
					continue
				}
				status := supabaseStatus(EmailConfidence(p.EmailStatus, p.EmailSource == models.LeadEmailPattern), l.Site.AcceptsAll)
				if status == "" {
					skipped++
					continue
				}
				add(map[string]any{"name": strings.TrimSpace(p.FirstName + " " + p.LastName), "company": l.Name, "domain": l.Domain,
					"email": p.Email, "email_status": status, "phone": firstNonEmpty(p.Phone, l.Phone), "socials": socialsText(l.Socials),
					"linkedin_url": p.LinkedInURL, "source": firstNonEmpty(p.SourceURL, leadSource(l)), "scraped_at": nilIfEmpty(found)})
			}
			if l.Email != "" {
				st := ""
				if e := primaryEmail(l); e != nil {
					st = e.Status
				}
				status := supabaseStatus(EmailConfidence(st, false), l.Site.AcceptsAll)
				if status == "" {
					skipped++
					continue
				}
				add(map[string]any{"name": l.Name, "company": l.Name, "domain": l.Domain, "email": l.Email, "email_status": status,
					"phone": l.Phone, "socials": socialsText(l.Socials), "linkedin_url": l.Socials["linkedin"],
					"source": leadSource(l), "scraped_at": nilIfEmpty(found)})
			}
		}
	}
	return rows, skipped, nil
}

func nilIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}
