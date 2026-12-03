package models

import "time"

// ICPProfile is a workspace's ideal customer profile: what it sells, who buys,
// where, who to rule out, which buying signals count, and the limits generated
// copy is checked against before it is sent.
type ICPProfile struct {
	WebsiteURL       string   `json:"website_url"`
	WhatWeSell       string   `json:"what_we_sell"`
	WhoBuys          string   `json:"who_buys"`
	Industries       []string `json:"industries"`
	Regions          []string `json:"regions"`
	Disqualifiers    []string `json:"disqualifiers"`
	Signals          []string `json:"signals"`
	PeoplePerCompany int      `json:"people_per_company"`
	// DecisionMakers are found first: role keys (owner, executive, manager) or title words.
	DecisionMakers []string `json:"decision_makers"`
	// ExcludeTitles are title words that rule a person out ("intern", "assistant").
	ExcludeTitles []string `json:"exclude_titles"`
	// AIColumns are the lead finder's AI columns: a question asked of every company.
	AIColumns []ICPAIColumn `json:"ai_columns"`
	// Companies is the company side of the profile: size, revenue, type, age, tech.
	Companies     ICPCompanyFilter `json:"companies"`
	BannedPhrases []string         `json:"banned_phrases"`
	MaxWords      int              `json:"max_words"`
	MaxLinks      int              `json:"max_links"`
	LearnedAt     *time.Time       `json:"learned_at,omitempty"`
	UpdatedAt     *time.Time       `json:"updated_at,omitempty"`
}

// Company types a profile can ask for, the way Clay names them.
const (
	CompanyTypePrivate      = "private"
	CompanyTypePublic       = "public"
	CompanyTypePartnership  = "partnership"
	CompanyTypeSelfEmployed = "self_employed"
	CompanyTypeNonprofit    = "nonprofit"
	CompanyTypeEducational  = "educational"
	CompanyTypeGovernment   = "government"
)

// CompanyTypes is every company type, in display order.
var CompanyTypes = []string{CompanyTypePrivate, CompanyTypePublic, CompanyTypePartnership, CompanyTypeSelfEmployed,
	CompanyTypeNonprofit, CompanyTypeEducational, CompanyTypeGovernment}

// ICPCompanyFilter narrows found companies by what is known about them. A zero
// bound is no bound; revenue is US dollars a year.
type ICPCompanyFilter struct {
	EmployeesMin int      `json:"employees_min,omitempty"`
	EmployeesMax int      `json:"employees_max,omitempty"`
	RevenueMin   int64    `json:"revenue_min,omitempty"`
	RevenueMax   int64    `json:"revenue_max,omitempty"`
	CompanyTypes []string `json:"company_types,omitempty"`
	FoundedMin   int      `json:"founded_min,omitempty"`
	FoundedMax   int      `json:"founded_max,omitempty"`
	Technologies []string `json:"technologies,omitempty"`
	// ExcludeUnknown counts a company whose facts could not be found as outside.
	ExcludeUnknown bool `json:"exclude_unknown,omitempty"`
}

// Active reports whether any company filter is set.
func (f ICPCompanyFilter) Active() bool {
	return f.EmployeesMin > 0 || f.EmployeesMax > 0 || f.RevenueMin > 0 || f.RevenueMax > 0 ||
		len(f.CompanyTypes) > 0 || f.FoundedMin > 0 || f.FoundedMax > 0 || len(f.Technologies) > 0
}

// AI column answer formats.
const (
	AIColumnText   = "text"
	AIColumnYesNo  = "yes_no"
	AIColumnNumber = "number"
)

// ICPAIColumn is a question the lead finder asks the AI about each company,
// answered from its website.
type ICPAIColumn struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Prompt string `json:"prompt"`
	Format string `json:"format"`
	// Kind is "ai" (the default) for a question the AI answers, or "formula"
	// for a value the table computes from the lead's fields.
	Kind    string `json:"kind,omitempty"`
	Formula string `json:"formula,omitempty"`
	// RunIf is a condition over the lead's fields; an AI column skips rows where it is false.
	RunIf string `json:"run_if,omitempty"`
}

// AI column kinds.
const (
	ColumnKindAI      = "ai"
	ColumnKindFormula = "formula"
)
