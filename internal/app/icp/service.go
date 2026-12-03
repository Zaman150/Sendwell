// Package icp is a workspace's ideal customer profile: edited by hand or
// drafted from the workspace's own website through the configured AI
// provider. Saving it also fills the product description and ICP notes every
// AI prompt already reads, so writing and research use it without new wiring.
package icp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/warmbly/warmbly/internal/app/leadfinder"
	"github.com/warmbly/warmbly/internal/errx"
	"github.com/warmbly/warmbly/internal/models"
	"github.com/warmbly/warmbly/internal/pkg/buyingsignals"
	"github.com/warmbly/warmbly/internal/pkg/generation"
)

// Store persists profiles. Implemented by repository.ICPRepository.
type Store interface {
	Get(ctx context.Context, orgID uuid.UUID) (*models.ICPProfile, error)
	Save(ctx context.Context, orgID, userID uuid.UUID, p models.ICPProfile, learned bool) error
}

// OrgNotes writes the free-text fields AI prompts read.
type OrgNotes interface {
	Update(ctx context.Context, orgID uuid.UUID, req *models.UpdateOrganizationRequest) (*models.Organization, *errx.Error)
}

// SiteReader reads a website's pages.
type SiteReader interface {
	ReadSite(ctx context.Context, website string) ([]leadfinder.ReadPage, error)
}

// Service reads, saves and drafts profiles.
type Service struct {
	Store  Store
	Notes  OrgNotes
	Reader SiteReader
	AI     generation.Provider
	// Rematch re-reads found companies against changed company filters. Optional.
	Rematch func(ctx context.Context, orgID uuid.UUID)
}

// Defaults is a profile nothing was saved for.
func Defaults() models.ICPProfile {
	return models.ICPProfile{PeoplePerCompany: 2, MaxWords: 160, MaxLinks: 2,
		Industries: []string{}, Regions: []string{}, Disqualifiers: []string{}, Signals: []string{}, BannedPhrases: []string{}, DecisionMakers: []string{}, ExcludeTitles: []string{}, AIColumns: []models.ICPAIColumn{}}
}

// Get returns the workspace's profile, or the defaults.
func (s *Service) Get(ctx context.Context, orgID uuid.UUID) (models.ICPProfile, *errx.Error) {
	p, err := s.Store.Get(ctx, orgID)
	if err != nil {
		return models.ICPProfile{}, errx.InternalError()
	}
	if p == nil {
		return Defaults(), nil
	}
	return *p, nil
}

// Save validates and stores a profile, then refreshes the AI prompt fields.
func (s *Service) Save(ctx context.Context, orgID, userID uuid.UUID, in models.ICPProfile) (models.ICPProfile, *errx.Error) {
	p, xerr := Validate(in)
	if xerr != nil {
		return models.ICPProfile{}, xerr
	}
	before, _ := s.Store.Get(ctx, orgID)
	if err := s.Store.Save(ctx, orgID, userID, p, false); err != nil {
		return models.ICPProfile{}, errx.InternalError()
	}
	if s.Rematch != nil && ((before == nil && p.Companies.Active()) || (before != nil && !reflect.DeepEqual(before.Companies, p.Companies))) {
		go func() {
			rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Minute)
			defer cancel()
			s.Rematch(rctx, orgID)
		}()
	}
	if s.Notes != nil {
		sell, notes := p.WhatWeSell, Notes(p)
		if _, xerr := s.Notes.Update(ctx, orgID, &models.UpdateOrganizationRequest{ProductDescription: &sell, ICPNotes: &notes}); xerr != nil {
			return models.ICPProfile{}, xerr
		}
	}
	return s.Get(ctx, orgID)
}

func cleanList(in []string, maxItems, maxLen int) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, v := range in {
		v = strings.Join(strings.Fields(v), " ")
		if r := []rune(v); len(r) > maxLen {
			v = string(r[:maxLen])
		}
		k := strings.ToLower(v)
		if v == "" || seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, v)
		if len(out) == maxItems {
			break
		}
	}
	return out
}

func clip(s string, max int) string {
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > max {
		s = string(r[:max])
	}
	return s
}

// Validate trims a profile and keeps its numbers in range.
func Validate(in models.ICPProfile) (models.ICPProfile, *errx.Error) {
	p := in
	p.WebsiteURL = clip(in.WebsiteURL, 300)
	if p.WebsiteURL != "" {
		if !strings.Contains(p.WebsiteURL, "://") {
			p.WebsiteURL = "https://" + p.WebsiteURL
		}
		if u, err := url.Parse(p.WebsiteURL); err != nil || u.Host == "" {
			return p, errx.NewWithIdentifier(errx.BadRequest, "invalid_website_url", "the website must be a web address, like kindwell.nl")
		}
	}
	p.WhatWeSell = clip(in.WhatWeSell, 2000)
	p.WhoBuys = clip(in.WhoBuys, 2000)
	p.Industries = cleanList(in.Industries, 30, 80)
	p.Regions = cleanList(in.Regions, 30, 80)
	p.Disqualifiers = cleanList(in.Disqualifiers, 30, 120)
	p.BannedPhrases = cleanList(in.BannedPhrases, 100, 120)
	p.DecisionMakers = cleanList(in.DecisionMakers, 12, 40)
	p.ExcludeTitles = cleanList(in.ExcludeTitles, 12, 40)
	c, xerr := validCompanies(in.Companies)
	if xerr != nil {
		return p, xerr
	}
	p.Companies = c
	cols, xerr := validAIColumns(in.AIColumns)
	if xerr != nil {
		return p, xerr
	}
	p.AIColumns = cols
	var signals []string
	for _, k := range cleanList(in.Signals, len(buyingsignals.Catalog), 40) {
		if buyingsignals.Known(k) {
			signals = append(signals, k)
		}
	}
	if signals == nil {
		signals = []string{}
	}
	p.Signals = signals
	switch {
	case p.PeoplePerCompany == 0:
		p.PeoplePerCompany = 2
	case p.PeoplePerCompany < 1 || p.PeoplePerCompany > 10:
		return p, errx.NewWithIdentifier(errx.BadRequest, "invalid_people_per_company", "people per company is 1 to 10")
	}
	if p.MaxWords == 0 {
		p.MaxWords = 160
	}
	if p.MaxWords < 20 || p.MaxWords > 1000 {
		return p, errx.NewWithIdentifier(errx.BadRequest, "invalid_max_words", "the word limit is 20 to 1000")
	}
	if p.MaxLinks < 0 || p.MaxLinks > 20 {
		return p, errx.NewWithIdentifier(errx.BadRequest, "invalid_max_links", "the link limit is 0 to 20")
	}
	return p, nil
}

// validCompanies keeps the company filters in range and drops unknown types.
func validCompanies(in models.ICPCompanyFilter) (models.ICPCompanyFilter, *errx.Error) {
	c := in
	bad := func(id, msg string) (models.ICPCompanyFilter, *errx.Error) {
		return c, errx.NewWithIdentifier(errx.BadRequest, id, msg)
	}
	if c.EmployeesMin < 0 || c.EmployeesMax < 0 || c.EmployeesMin > 10_000_000 || c.EmployeesMax > 10_000_000 ||
		(c.EmployeesMax > 0 && c.EmployeesMin > c.EmployeesMax) {
		return bad("invalid_employees", "the employee range must run from a lower number to a higher one")
	}
	if c.RevenueMin < 0 || c.RevenueMax < 0 || (c.RevenueMax > 0 && c.RevenueMin > c.RevenueMax) {
		return bad("invalid_revenue", "the revenue range must run from a lower amount to a higher one")
	}
	if (c.FoundedMin != 0 && (c.FoundedMin < 1600 || c.FoundedMin > 2100)) || (c.FoundedMax != 0 && (c.FoundedMax < 1600 || c.FoundedMax > 2100)) ||
		(c.FoundedMax > 0 && c.FoundedMin > c.FoundedMax) {
		return bad("invalid_founded", "the founded years must be real years, earliest first")
	}
	var types []string
	for _, t := range cleanList(in.CompanyTypes, len(models.CompanyTypes), 20) {
		if slices.Contains(models.CompanyTypes, t) {
			types = append(types, t)
		}
	}
	c.CompanyTypes = types
	c.Technologies = cleanList(in.Technologies, 20, 40)
	if len(c.Technologies) == 0 {
		c.Technologies = nil
	}
	return c, nil
}

// maxAIColumns bounds a workspace's AI columns.
const maxAIColumns = 10

// validAIColumns trims the AI columns and gives a new one its id.
func validAIColumns(in []models.ICPAIColumn) ([]models.ICPAIColumn, *errx.Error) {
	out := []models.ICPAIColumn{}
	seen := map[string]bool{}
	for _, c := range in {
		c.Name, c.Prompt = clip(c.Name, 40), clip(c.Prompt, 1000)
		c.Formula, c.RunIf = clip(c.Formula, 500), clip(c.RunIf, 500)
		switch c.Kind {
		case "", models.ColumnKindAI:
			c.Kind, c.Formula = "", ""
			if c.Name == "" || c.Prompt == "" {
				return nil, errx.NewWithIdentifier(errx.BadRequest, "invalid_ai_column", "an AI column needs a name and a question")
			}
		case models.ColumnKindFormula:
			c.Prompt, c.RunIf = "", ""
			if c.Name == "" || c.Formula == "" {
				return nil, errx.NewWithIdentifier(errx.BadRequest, "invalid_ai_column", "a formula column needs a name and a formula")
			}
		default:
			return nil, errx.NewWithIdentifier(errx.BadRequest, "invalid_ai_column", "a column is an AI question or a formula")
		}
		switch c.Format {
		case "":
			c.Format = models.AIColumnText
		case models.AIColumnText, models.AIColumnYesNo, models.AIColumnNumber:
		default:
			return nil, errx.NewWithIdentifier(errx.BadRequest, "invalid_ai_column", "an AI column's answer is text, yes or no, or a number")
		}
		if _, err := uuid.Parse(c.ID); err != nil {
			c.ID = uuid.NewString()
		}
		if seen[c.ID] {
			continue
		}
		seen[c.ID] = true
		out = append(out, c)
	}
	if len(out) > maxAIColumns {
		return nil, errx.NewWithIdentifier(errx.BadRequest, "too_many_ai_columns", "a workspace can have up to 10 AI columns")
	}
	return out, nil
}

// Notes is the profile as the ICP notes AI prompts read.
func Notes(p models.ICPProfile) string {
	var b strings.Builder
	line := func(label, v string) {
		if v != "" {
			b.WriteString(label + ": " + v + "\n")
		}
	}
	line("Who buys", p.WhoBuys)
	line("Industries", strings.Join(p.Industries, ", "))
	line("Regions", strings.Join(p.Regions, ", "))
	line("Not a fit", strings.Join(p.Disqualifiers, ", "))
	c := p.Companies
	if c.EmployeesMin > 0 || c.EmployeesMax > 0 {
		line("Company size", rangeText(int64(c.EmployeesMin), int64(c.EmployeesMax), "")+" employees")
	}
	if c.RevenueMin > 0 || c.RevenueMax > 0 {
		line("Annual revenue", rangeText(c.RevenueMin, c.RevenueMax, "$"))
	}
	line("Company types", strings.ReplaceAll(strings.Join(c.CompanyTypes, ", "), "_", " "))
	return strings.TrimSpace(b.String())
}

func rangeText(lo, hi int64, unit string) string {
	switch {
	case hi == 0:
		return fmt.Sprintf("%s%d+", unit, lo)
	case lo == 0:
		return fmt.Sprintf("up to %s%d", unit, hi)
	}
	return fmt.Sprintf("%s%d to %s%d", unit, lo, unit, hi)
}

// Draft is what learning from a website proposes; nothing is saved until a member saves it.
type Draft struct {
	WhatWeSell    string   `json:"what_we_sell"`
	WhoBuys       string   `json:"who_buys"`
	Industries    []string `json:"industries"`
	Regions       []string `json:"regions"`
	Disqualifiers []string `json:"disqualifiers"`
	// Pages are the pages read.
	Pages []string `json:"pages"`
}

// learnTextMax bounds the site text sent to the model.
const learnTextMax = 24000

const learnSystem = `You read a company's own website and describe its ideal customer for a B2B outreach team.
Answer with one JSON object and nothing else, with these keys:
"what_we_sell": two or three plain sentences on what the company offers.
"who_buys": two or three plain sentences on which businesses buy it and why.
"industries": up to 8 short industry names its buyers work in.
"regions": up to 6 countries, provinces or cities it serves, if the site says so.
"disqualifiers": up to 6 short descriptions of businesses that would not buy.
Use only what the site says or clearly implies. Write in the site's language. Leave a list empty rather than guess.`

// ErrNoAI is returned when the instance has no AI provider configured.
var ErrNoAI = errx.NewWithIdentifier(errx.BadRequest, "ai_not_configured",
	"no AI provider is set up on this instance (AI_PROVIDER), so the profile cannot be drafted; fill it in by hand")

// Learn reads a website and drafts a profile from it.
func (s *Service) Learn(ctx context.Context, website string) (*Draft, *errx.Error) {
	if s.AI == nil || s.Reader == nil {
		return nil, ErrNoAI
	}
	p, xerr := Validate(models.ICPProfile{WebsiteURL: website})
	if xerr != nil {
		return nil, xerr
	}
	if p.WebsiteURL == "" {
		return nil, errx.NewWithIdentifier(errx.BadRequest, "invalid_website_url", "add the website to learn from")
	}
	pages, err := s.Reader.ReadSite(ctx, p.WebsiteURL)
	if err != nil {
		return nil, errx.NewWithIdentifier(errx.BadRequest, "site_unreadable", "the website could not be read")
	}
	var b strings.Builder
	draft := &Draft{}
	for _, pg := range pages {
		if b.Len() >= learnTextMax {
			break
		}
		draft.Pages = append(draft.Pages, pg.URL)
		fmt.Fprintf(&b, "## %s (%s)\n%s\n\n", pg.Title, pg.URL, pg.Text)
	}
	text := b.String()
	if len(text) > learnTextMax {
		text = text[:learnTextMax]
	}
	res, err := s.AI.Complete(ctx, generation.CompletionRequest{
		System: learnSystem, Prompt: text, Model: s.AI.ModelForTier(true),
		Temperature: generation.Deterministic(), MaxTokens: 900,
	})
	if err != nil || res == nil {
		return nil, errx.NewWithIdentifier(errx.ServiceUnavailable, "ai_failed", "the AI provider did not answer; try again or fill the profile in by hand")
	}
	if err := parseDraft(res.Text, draft); err != nil {
		return nil, errx.NewWithIdentifier(errx.ServiceUnavailable, "ai_unreadable", "the AI answer could not be read; try again or fill the profile in by hand")
	}
	return draft, nil
}

// parseDraft reads the first JSON object in the model's answer.
func parseDraft(text string, d *Draft) error {
	start, end := strings.Index(text, "{"), strings.LastIndex(text, "}")
	if start < 0 || end <= start {
		return fmt.Errorf("no JSON object")
	}
	pages := d.Pages
	if err := json.Unmarshal([]byte(text[start:end+1]), d); err != nil {
		return err
	}
	d.Pages = pages
	d.WhatWeSell, d.WhoBuys = clip(d.WhatWeSell, 2000), clip(d.WhoBuys, 2000)
	d.Industries, d.Regions, d.Disqualifiers = cleanList(d.Industries, 30, 80), cleanList(d.Regions, 30, 80), cleanList(d.Disqualifiers, 30, 120)
	return nil
}
