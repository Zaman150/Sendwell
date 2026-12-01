package leadfinder

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/rs/zerolog/log"

	"github.com/warmbly/warmbly/internal/app/credits"
	"github.com/warmbly/warmbly/internal/errx"
	"github.com/warmbly/warmbly/internal/models"
	"github.com/warmbly/warmbly/internal/pkg/generation"
)

// SearchPlan is a lead finder search worked out from a description of the
// list someone wants. Nothing runs from it: the dashboard fills the search
// form with it for the member to review.
type SearchPlan struct {
	// Query is the words to search for; Category one of the finder's categories, or empty.
	Query    string `json:"query"`
	Category string `json:"category"`
	// Locations are places to search, by name; empty searches without a place.
	Locations []string `json:"locations"`
	// Country keeps a search without a place to one country (ISO code).
	Country string `json:"country"`
	// Hiring looks for companies with open jobs for the query instead.
	Hiring bool `json:"hiring"`
	// CompanyQuery is the kind of company when Query is a job title (hiring),
	// for instances without a job-board source.
	CompanyQuery string `json:"company_query"`
	// Companies are the company filters to set.
	Companies models.ICPCompanyFilter `json:"companies"`
	// DecisionMakers are roles (owner, executive, manager) or title words to find first.
	DecisionMakers []string `json:"decision_makers"`
	ExcludeTitles  []string `json:"exclude_titles"`
	// Summary says in one sentence what the search will find.
	Summary string `json:"summary"`
}

// planPromptMax bounds a description.
const planPromptMax = 1000

const planSystem = `You turn a description of the list of B2B leads someone wants into a search for a lead finder. Answer with one JSON object and nothing else, with these keys:
"query": a short phrase for the kind of business, an industry or words in the name, in the language the businesses' websites use when the description says where (e.g. "vegan bakery", "makelaar"). For a hiring search, the job title they hire for. Never empty: when the description names only a technology or a size, use the kind of business that fits (e.g. "webshop" for Shopify stores).
"category": one id from the category list below when one fits exactly, else "".
"locations": cities, towns or regions named in the description, each as "Place, Country", at most 5; [] when none is named.
"country": the ISO 3166-1 alpha-2 code when the description names only a country, else "".
"hiring": true only when the description asks for companies that are hiring or have open jobs.
"company_query": the kind of company in the same language rules as "query" (e.g. "SaaS", "software"); for a hiring search this is the company type while "query" is the job title. Never empty.
"companies": {"employees_min": n, "employees_max": n, "revenue_min": n, "revenue_max": n, "company_types": [...], "founded_min": year, "founded_max": year, "technologies": [...]}, using 0 or [] for anything not asked for. Revenue is US dollars a year. company_types use only: private, public, partnership, self_employed, nonprofit, educational, government. technologies are product names such as Shopify, WooCommerce, Klaviyo.
"decision_makers": the people to reach, as "owner", "executive" or "manager", or short title words such as "marketing"; [] when none is named.
"exclude_titles": title words to leave out when the description asks; else [].
"summary": one plain sentence describing the list, in the description's language.
Only use what the description says or clearly implies. Do not invent filters.

Categories (id: label):
`

// PlanSearch works out a search from a description of the leads someone wants.
func (s *Service) PlanSearch(ctx context.Context, orgID uuid.UUID, prompt string) (*SearchPlan, error) {
	if s.AI == nil {
		return nil, ErrNoAIProvider
	}
	prompt = strings.TrimSpace(prompt)
	if prompt == "" {
		return nil, errx.NewWithIdentifier(errx.BadRequest, "empty_prompt", "Describe the leads you want.")
	}
	if len([]rune(prompt)) > planPromptMax {
		return nil, errx.NewWithIdentifier(errx.BadRequest, "prompt_too_long", "Keep the description under 1,000 characters.")
	}
	model := s.AI.ModelForTier(true)
	bill := s.AICredits != nil && !s.AICredits.Unmetered() && !s.AI.IsLocal()
	if bill {
		if err := s.AICredits.Reserve(ctx, orgID, s.AICredits.Quote(ctx, credits.AIUsage(model, 3000, 400))); err != nil {
			return nil, creditErr(err)
		}
	}
	var cats strings.Builder
	for _, c := range Categories {
		fmt.Fprintf(&cats, "%s: %s\n", c.ID, c.Label)
	}
	actx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	res, err := s.AI.Complete(actx, generation.CompletionRequest{
		System: planSystem + cats.String(), Prompt: prompt, Model: model, MaxTokens: 500, Temperature: generation.Deterministic(),
	})
	if err != nil || res == nil {
		log.Warn().Err(err).Str("provider", s.AI.Name()).Str("model", model).Msg("leadfinder: search plan failed")
		return nil, errx.NewWithIdentifier(errx.ServiceUnavailable, "ai_failed", "The AI did not answer; try again or fill the search in by hand.")
	}
	if bill {
		if _, err := s.AICredits.Charge(context.WithoutCancel(ctx), orgID, credits.AIUsage(model, res.InputTokens, res.OutputTokens),
			"lead_search_plan", "lead_search_plan:"+uuid.NewString()); err != nil {
			log.Warn().Err(err).Msg("leadfinder: could not charge a search plan")
		}
	}
	plan, err := parsePlan(res.Text)
	if err != nil {
		return nil, errx.NewWithIdentifier(errx.ServiceUnavailable, "ai_unreadable", "The AI's answer could not be read; try again or fill the search in by hand.")
	}
	return plan, nil
}

// parsePlan reads the first JSON object in the model's answer and keeps it to
// what the finder can use.
func parsePlan(text string) (*SearchPlan, error) {
	start, end := strings.Index(text, "{"), strings.LastIndex(text, "}")
	if start < 0 || end <= start {
		return nil, fmt.Errorf("no JSON object")
	}
	var p SearchPlan
	if err := json.Unmarshal([]byte(text[start:end+1]), &p); err != nil {
		return nil, err
	}
	p.Query = clipText(p.Query, 120)
	p.CompanyQuery = clipText(p.CompanyQuery, 120)
	// A search needs words or a category; a plan naming only technologies uses the first.
	if p.Query == "" && p.Category == "" {
		p.Query = firstNonEmpty(p.CompanyQuery, firstOf(p.Companies.Technologies), "companies")
	}
	if p.CompanyQuery == "" && !p.Hiring {
		p.CompanyQuery = p.Query
	}
	if p.Category != "" && CategoryByID(p.Category) == nil {
		p.Category = ""
	}
	locs := []string{}
	for _, l := range p.Locations {
		if l = clipText(l, 120); l != "" && len(locs) < 5 && !slices.Contains(locs, l) {
			locs = append(locs, l)
		}
	}
	p.Locations = locs
	p.Country = CountryCode(p.Country)
	if len(p.Locations) > 0 {
		p.Country = ""
	}
	c := &p.Companies
	c.EmployeesMin, c.EmployeesMax = max(c.EmployeesMin, 0), max(c.EmployeesMax, 0)
	if c.EmployeesMax > 0 && c.EmployeesMin > c.EmployeesMax {
		c.EmployeesMin, c.EmployeesMax = c.EmployeesMax, c.EmployeesMin
	}
	c.RevenueMin, c.RevenueMax = max(c.RevenueMin, 0), max(c.RevenueMax, 0)
	if c.RevenueMax > 0 && c.RevenueMin > c.RevenueMax {
		c.RevenueMin, c.RevenueMax = c.RevenueMax, c.RevenueMin
	}
	year := time.Now().Year()
	okYear := func(y int) int {
		if y < 1600 || y > year {
			return 0
		}
		return y
	}
	c.FoundedMin, c.FoundedMax = okYear(c.FoundedMin), okYear(c.FoundedMax)
	if c.FoundedMax > 0 && c.FoundedMin > c.FoundedMax {
		c.FoundedMin, c.FoundedMax = c.FoundedMax, c.FoundedMin
	}
	var types []string
	for _, t := range c.CompanyTypes {
		if slices.Contains(models.CompanyTypes, t) && !slices.Contains(types, t) {
			types = append(types, t)
		}
	}
	if types == nil {
		types = []string{}
	}
	c.CompanyTypes = types
	c.Technologies = cleanWords(c.Technologies, 20, 40, false)
	c.ExcludeUnknown = false
	p.DecisionMakers = cleanWords(p.DecisionMakers, 12, 40, true)
	p.ExcludeTitles = cleanWords(p.ExcludeTitles, 12, 40, true)
	p.Summary = clipText(p.Summary, 300)
	return &p, nil
}

func cleanWords(in []string, most, size int, lower bool) []string {
	out := []string{}
	for _, w := range in {
		w = clipText(w, size)
		if lower {
			w = strings.ToLower(w)
		}
		if w != "" && !slices.ContainsFunc(out, func(o string) bool { return strings.EqualFold(o, w) }) && len(out) < most {
			out = append(out, w)
		}
	}
	return out
}

func firstOf(list []string) string {
	if len(list) == 0 {
		return ""
	}
	return strings.TrimSpace(list[0])
}
