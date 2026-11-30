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
	DecisionMakers []string   `json:"decision_makers"`
	BannedPhrases  []string   `json:"banned_phrases"`
	MaxWords       int        `json:"max_words"`
	MaxLinks       int        `json:"max_links"`
	LearnedAt      *time.Time `json:"learned_at,omitempty"`
	UpdatedAt      *time.Time `json:"updated_at,omitempty"`
}
