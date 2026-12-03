package leadfinder

import (
	"context"
	"strings"

	"github.com/google/uuid"

	"github.com/warmbly/warmbly/internal/errx"
	"github.com/warmbly/warmbly/internal/models"
)

// Sendwell: a list the workspace already has (a CSV, a column of domains)
// becomes leads, so every enrichment runs on it like on a search.

// ImportMaxRows bounds one import.
const ImportMaxRows = 2000

// ImportRow is one company of an imported list. Name or website is required.
type ImportRow struct {
	Name    string `json:"name"`
	Website string `json:"website"`
	City    string `json:"city"`
	Country string `json:"country"`
	Phone   string `json:"phone"`
	Email   string `json:"email"`
}

// ImportRequest is a list to import, optionally enriched straight away.
type ImportRequest struct {
	Name   string      `json:"name"`
	Rows   []ImportRow `json:"rows"`
	Enrich bool        `json:"enrich"`
}

// ImportResult says what an import kept.
type ImportResult struct {
	Search   *models.LeadSearch        `json:"search"`
	Imported int                       `json:"imported"`
	Skipped  int                       `json:"skipped"`
	LeadIDs  []uuid.UUID               `json:"lead_ids"`
	Run      *models.LeadEnrichmentRun `json:"run,omitempty"`
}

// importLead turns a row into a lead, false when it names no company.
func importLead(r ImportRow) (models.Lead, bool) {
	website, domain := NormalizeWebsite(r.Website)
	email := cleanEmail(r.Email)
	if domain == "" && email != "" && !freeMailDomain(email) {
		// A company address names the company's domain.
		website, domain = NormalizeWebsite(email[strings.LastIndexByte(email, '@')+1:])
	}
	name := strings.Join(strings.Fields(r.Name), " ")
	if name == "" && domain != "" {
		label := domain
		if i := strings.IndexByte(label, '.'); i > 0 {
			label = label[:i]
		}
		name = titleWords(strings.NewReplacer("-", " ", "_", " ").Replace(label))
	}
	if name == "" {
		return models.Lead{}, false
	}
	city := strings.Join(strings.Fields(r.City), " ")
	country := CountryCode(r.Country)
	id := domain
	if id == "" {
		id = "name:" + folded(name) + "|" + folded(city) + "|" + strings.ToLower(country)
	}
	l := models.Lead{Provider: models.LeadProviderImport, ExternalID: id, Name: name, City: city, Country: country,
		Phone: strings.TrimSpace(r.Phone), Website: website, Domain: domain, Socials: map[string]string{}}
	if email != "" && strings.Contains(email, "@") {
		l.Email = email
		l.Emails = []models.LeadEmail{{Email: email, Source: "import", DomainMatch: domain != "" && emailDomainMatches(email, domain)}}
	}
	return sanitizeLead(l), true
}

// freeMailDomain reports a personal mailbox, whose domain is not the company's.
func freeMailDomain(email string) bool {
	switch strings.ToLower(email[strings.LastIndexByte(email, '@')+1:]) {
	case "gmail.com", "googlemail.com", "outlook.com", "hotmail.com", "live.com", "msn.com", "yahoo.com", "icloud.com",
		"me.com", "aol.com", "proton.me", "protonmail.com", "gmx.com", "gmx.de", "web.de", "ziggo.nl", "kpnmail.nl", "hotmail.nl":
		return true
	}
	return false
}

// ImportLeads stores a list as leads under one saved search, and starts an
// enrichment run over it when asked.
func (s *Service) ImportLeads(ctx context.Context, orgID, userID uuid.UUID, req ImportRequest) (*ImportResult, error) {
	if len(req.Rows) == 0 {
		return nil, errx.NewWithIdentifier(errx.BadRequest, "lead_import_empty", "The list has no rows")
	}
	if len(req.Rows) > ImportMaxRows {
		return nil, errx.NewWithIdentifier(errx.BadRequest, "lead_import_too_large", "Import at most 2,000 rows at a time")
	}
	res := &ImportResult{LeadIDs: []uuid.UUID{}}
	seen := map[string]bool{}
	leads := make([]models.Lead, 0, len(req.Rows))
	for _, r := range req.Rows {
		l, ok := importLead(r)
		if !ok || seen[l.ExternalID] {
			res.Skipped++
			continue
		}
		seen[l.ExternalID] = true
		leads = append(leads, l)
	}
	if len(leads) == 0 {
		return nil, errx.NewWithIdentifier(errx.BadRequest, "lead_import_empty", "No row names a company or a website")
	}
	uid := userID
	search := &models.LeadSearch{ID: uuid.New(), OrganizationID: orgID, CreatedByUserID: &uid,
		Name: truncate(firstNonEmpty(strings.TrimSpace(req.Name), "Imported list"), 120), Provider: models.LeadProviderImport,
		Area: WorldArea, Saved: true}
	if err := s.Repo.CreateSearch(ctx, search); err != nil {
		return nil, err
	}
	s.placeLeads(ctx, leads)
	ids, err := s.Repo.UpsertLeads(ctx, orgID, &search.ID, leads)
	if err != nil {
		return nil, err
	}
	// An import is one page: loading more from it says it has no more.
	search.PagesFetched = 1
	search.NextCursor = ""
	if err := s.Repo.RecordSearchPage(ctx, search); err != nil {
		return nil, err
	}
	res.Search, res.Imported, res.LeadIDs = search, len(ids), ids
	if req.Enrich {
		run, err := s.StartEnrichment(ctx, orgID, userID, ids, EnrichOptions{Verify: true, People: true, WebSearch: true})
		if err != nil {
			return nil, err
		}
		res.Run = run
	}
	return res, nil
}
