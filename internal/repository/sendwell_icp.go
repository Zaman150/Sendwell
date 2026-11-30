package repository

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/warmbly/warmbly/internal/models"
)

// ICPRepository stores each workspace's ideal customer profile.
type ICPRepository struct{ db *pgxpool.Pool }

// NewICPRepository builds the repository.
func NewICPRepository(db *pgxpool.Pool) *ICPRepository { return &ICPRepository{db: db} }

// Get returns the workspace's profile, or nil when none was saved.
func (r *ICPRepository) Get(ctx context.Context, orgID uuid.UUID) (*models.ICPProfile, error) {
	var p models.ICPProfile
	err := resultDB(ctx, r.db).QueryRow(ctx, `
		SELECT website_url, what_we_sell, who_buys, industries, regions, disqualifiers, signals,
		       people_per_company, decision_makers, exclude_titles, company_filter, ai_columns, banned_phrases, max_words, max_links, learned_at, updated_at
		FROM workspace_icp WHERE organization_id = $1`, orgID).Scan(
		&p.WebsiteURL, &p.WhatWeSell, &p.WhoBuys, &p.Industries, &p.Regions, &p.Disqualifiers, &p.Signals,
		&p.PeoplePerCompany, &p.DecisionMakers, &p.ExcludeTitles, &p.Companies, &p.AIColumns, &p.BannedPhrases, &p.MaxWords, &p.MaxLinks, &p.LearnedAt, &p.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

// Save writes the profile. learned marks it as drafted from the website.
func (r *ICPRepository) Save(ctx context.Context, orgID, userID uuid.UUID, p models.ICPProfile, learned bool) error {
	var by *uuid.UUID
	if userID != uuid.Nil {
		by = &userID
	}
	_, err := resultDB(ctx, r.db).Exec(ctx, `
		INSERT INTO workspace_icp (organization_id, website_url, what_we_sell, who_buys, industries, regions, disqualifiers,
		    signals, people_per_company, banned_phrases, max_words, max_links, learned_at, updated_by_user_id, updated_at, decision_makers, exclude_titles, company_filter, ai_columns)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, CASE WHEN $13 THEN now() END, $14, now(), $15, $16, $17, $18)
		ON CONFLICT (organization_id) DO UPDATE SET
		    website_url = EXCLUDED.website_url, what_we_sell = EXCLUDED.what_we_sell, who_buys = EXCLUDED.who_buys,
		    industries = EXCLUDED.industries, regions = EXCLUDED.regions, disqualifiers = EXCLUDED.disqualifiers,
		    signals = EXCLUDED.signals, people_per_company = EXCLUDED.people_per_company, decision_makers = EXCLUDED.decision_makers,
		    exclude_titles = EXCLUDED.exclude_titles, company_filter = EXCLUDED.company_filter, ai_columns = EXCLUDED.ai_columns,
		    banned_phrases = EXCLUDED.banned_phrases, max_words = EXCLUDED.max_words, max_links = EXCLUDED.max_links,
		    learned_at = COALESCE(EXCLUDED.learned_at, workspace_icp.learned_at),
		    updated_by_user_id = EXCLUDED.updated_by_user_id, updated_at = now()`,
		orgID, p.WebsiteURL, p.WhatWeSell, p.WhoBuys, nonNil(p.Industries), nonNil(p.Regions), nonNil(p.Disqualifiers),
		nonNil(p.Signals), p.PeoplePerCompany, nonNil(p.BannedPhrases), p.MaxWords, p.MaxLinks, learned, by, nonNil(p.DecisionMakers),
		nonNil(p.ExcludeTitles), p.Companies, aiColumns(p.AIColumns))
	return err
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func aiColumns(c []models.ICPAIColumn) []models.ICPAIColumn {
	if c == nil {
		return []models.ICPAIColumn{}
	}
	return c
}
