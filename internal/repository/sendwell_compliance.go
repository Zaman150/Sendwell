package repository

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/warmbly/warmbly/internal/models"
)

// ComplianceRepository stores each workspace's sender identity.
type ComplianceRepository struct{ db *pgxpool.Pool }

// NewComplianceRepository builds the repository.
func NewComplianceRepository(db *pgxpool.Pool) *ComplianceRepository {
	return &ComplianceRepository{db: db}
}

// Get returns the workspace's settings, or nil when none were saved.
func (r *ComplianceRepository) Get(ctx context.Context, orgID uuid.UUID) (*models.ComplianceSettings, error) {
	var s models.ComplianceSettings
	err := resultDB(ctx, r.db).QueryRow(ctx, `
		SELECT company_name, legal_form, address_line, postcode, city, country, kvk_number, vat_number,
		       language, data_source_enabled, data_source_text, privacy_policy_url, eu_targeting, updated_at
		FROM organization_compliance WHERE organization_id = $1`, orgID).Scan(
		&s.CompanyName, &s.LegalForm, &s.AddressLine, &s.Postcode, &s.City, &s.Country, &s.KvKNumber, &s.VATNumber,
		&s.Language, &s.DataSourceEnabled, &s.DataSourceText, &s.PrivacyPolicyURL, &s.EUTargeting, &s.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &s, nil
}

// Save writes the workspace's settings.
func (r *ComplianceRepository) Save(ctx context.Context, orgID, userID uuid.UUID, s models.ComplianceSettings) error {
	var by *uuid.UUID
	if userID != uuid.Nil {
		by = &userID
	}
	_, err := resultDB(ctx, r.db).Exec(ctx, `
		INSERT INTO organization_compliance (organization_id, company_name, legal_form, address_line, postcode, city, country,
		    kvk_number, vat_number, language, data_source_enabled, data_source_text, privacy_policy_url, eu_targeting, updated_by_user_id, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $14, $15, $13, now())
		ON CONFLICT (organization_id) DO UPDATE SET
		    company_name = EXCLUDED.company_name, legal_form = EXCLUDED.legal_form, address_line = EXCLUDED.address_line,
		    postcode = EXCLUDED.postcode, city = EXCLUDED.city, country = EXCLUDED.country, kvk_number = EXCLUDED.kvk_number,
		    vat_number = EXCLUDED.vat_number, language = EXCLUDED.language, data_source_enabled = EXCLUDED.data_source_enabled,
		    data_source_text = EXCLUDED.data_source_text, privacy_policy_url = EXCLUDED.privacy_policy_url,
		    eu_targeting = EXCLUDED.eu_targeting, updated_by_user_id = EXCLUDED.updated_by_user_id, updated_at = now()`,
		orgID, s.CompanyName, s.LegalForm, s.AddressLine, s.Postcode, s.City, s.Country, s.KvKNumber, s.VATNumber,
		s.Language, s.DataSourceEnabled, s.DataSourceText, by, s.PrivacyPolicyURL, s.EUTargeting)
	return err
}

// LeadIdentity is what the compliance checks read about one campaign lead.
type LeadIdentity struct {
	Email, FirstName, LastName, Company, LegalForm string
}

// CampaignLeadIdentities lists up to limit leads of one of the workspace's campaigns.
func (r *ComplianceRepository) CampaignLeadIdentities(ctx context.Context, orgID, campaignID uuid.UUID, limit int) ([]LeadIdentity, error) {
	rows, err := resultDB(ctx, r.db).Query(ctx, `
		SELECT c.email, c.first_name, c.last_name, c.company, COALESCE(c.custom_fields->>'legal_form', '')
		FROM campaign_leads cl
		JOIN campaigns k ON k.id = cl.campaign_id AND k.organization_id = $1
		JOIN contacts c ON c.id = cl.contact_id
		WHERE cl.campaign_id = $2
		LIMIT $3`, orgID, campaignID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []LeadIdentity
	for rows.Next() {
		var l LeadIdentity
		if err := rows.Scan(&l.Email, &l.FirstName, &l.LastName, &l.Company, &l.LegalForm); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}
