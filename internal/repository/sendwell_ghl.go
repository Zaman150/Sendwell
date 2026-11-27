package repository

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/warmbly/warmbly/internal/models"
)

// GHLRepository stores HighLevel sync settings and the record of what was pushed.
type GHLRepository interface {
	GetSettings(ctx context.Context, orgID uuid.UUID) (*models.GHLSettings, error)
	// GetSettingsByHook finds the settings an inbound webhook names; nil when none does.
	GetSettingsByHook(ctx context.Context, hookID uuid.UUID) (*models.GHLSettings, error)
	SaveSettings(ctx context.Context, s *models.GHLSettings) error
	SetLastPush(ctx context.Context, orgID uuid.UUID, lastErr string, pushed bool) error

	// EnqueuePush records a push for the pair; false when the pair was already recorded.
	EnqueuePush(ctx context.Context, p *models.GHLPush) (bool, error)
	// ClaimPush holds one pending push for lease; nil when it is not due or another process holds it.
	ClaimPush(ctx context.Context, id uuid.UUID, lease time.Duration) (*models.GHLPush, error)
	// ClaimDuePushes holds up to limit due pending pushes for lease.
	ClaimDuePushes(ctx context.Context, limit int, lease time.Duration) ([]models.GHLPush, error)
	// SavePushProgress records the HighLevel ids written so far without releasing the claim.
	SavePushProgress(ctx context.Context, p *models.GHLPush) error
	// FinishPush records the outcome and releases the claim.
	FinishPush(ctx context.Context, p *models.GHLPush) error
	ListPushes(ctx context.Context, orgID uuid.UUID, limit int) ([]models.GHLPush, error)

	// ContactDetails is the name and company stored for a contact, by id then email.
	ContactDetails(ctx context.Context, orgID uuid.UUID, contactID *uuid.UUID, email string) (first, last, company string, err error)
	CampaignName(ctx context.Context, orgID, campaignID uuid.UUID) (string, error)
	CampaignInOrganization(ctx context.Context, orgID, campaignID uuid.UUID) (bool, error)
	Suppressed(ctx context.Context, orgID uuid.UUID, email string) (bool, error)
	// ActingUser is who an inbound enrolment acts as: the member who last saved the settings, else the owner.
	ActingUser(ctx context.Context, orgID uuid.UUID, preferred *uuid.UUID) (uuid.UUID, error)
}

type ghlRepository struct{ db *pgxpool.Pool }

func NewGHLRepository(db *pgxpool.Pool) GHLRepository { return &ghlRepository{db: db} }

const ghlSettingsCols = `organization_id, location_id, auth_type, COALESCE(token_encrypted, ''), pipeline_id, pipeline_stage_id,
	tags, interested_intents, enabled, inbound_enabled, inbound_hook_id, COALESCE(inbound_secret_encrypted, ''),
	COALESCE(inbound_secret_digest, ''), default_campaign_id, updated_by_user_id, last_error, last_pushed_at, created_at, updated_at`

func scanGHLSettings(row pgx.Row) (*models.GHLSettings, error) {
	var s models.GHLSettings
	var auth string
	if err := row.Scan(&s.OrganizationID, &s.LocationID, &auth, &s.TokenSealed, &s.PipelineID, &s.PipelineStageID,
		&s.Tags, &s.InterestedIntents, &s.Enabled, &s.InboundEnabled, &s.InboundHookID, &s.InboundSealed,
		&s.InboundDigest, &s.DefaultCampaignID, &s.UpdatedByUserID, &s.LastError, &s.LastPushedAt, &s.CreatedAt, &s.UpdatedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	s.AuthType = models.GHLAuthType(auth)
	return &s, nil
}

func (r *ghlRepository) GetSettings(ctx context.Context, orgID uuid.UUID) (*models.GHLSettings, error) {
	return scanGHLSettings(r.db.QueryRow(ctx, `SELECT `+ghlSettingsCols+` FROM ghl_settings WHERE organization_id = $1`, orgID))
}

func (r *ghlRepository) GetSettingsByHook(ctx context.Context, hookID uuid.UUID) (*models.GHLSettings, error) {
	return scanGHLSettings(r.db.QueryRow(ctx, `SELECT `+ghlSettingsCols+` FROM ghl_settings WHERE inbound_hook_id = $1`, hookID))
}

func (r *ghlRepository) SaveSettings(ctx context.Context, s *models.GHLSettings) error {
	saved, err := scanGHLSettings(r.db.QueryRow(ctx, `
		INSERT INTO ghl_settings (organization_id, location_id, auth_type, token_encrypted, pipeline_id, pipeline_stage_id,
			tags, interested_intents, enabled, inbound_enabled, inbound_secret_encrypted, inbound_secret_digest,
			default_campaign_id, updated_by_user_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
		ON CONFLICT (organization_id) DO UPDATE SET
			location_id = EXCLUDED.location_id, auth_type = EXCLUDED.auth_type, token_encrypted = EXCLUDED.token_encrypted,
			pipeline_id = EXCLUDED.pipeline_id, pipeline_stage_id = EXCLUDED.pipeline_stage_id, tags = EXCLUDED.tags,
			interested_intents = EXCLUDED.interested_intents, enabled = EXCLUDED.enabled, inbound_enabled = EXCLUDED.inbound_enabled,
			inbound_secret_encrypted = EXCLUDED.inbound_secret_encrypted, inbound_secret_digest = EXCLUDED.inbound_secret_digest,
			default_campaign_id = EXCLUDED.default_campaign_id, updated_by_user_id = EXCLUDED.updated_by_user_id, updated_at = now()
		RETURNING `+ghlSettingsCols,
		s.OrganizationID, s.LocationID, string(s.AuthType), nullIfEmpty(s.TokenSealed), s.PipelineID, s.PipelineStageID,
		s.Tags, s.InterestedIntents, s.Enabled, s.InboundEnabled, nullIfEmpty(s.InboundSealed), nullIfEmpty(s.InboundDigest),
		s.DefaultCampaignID, s.UpdatedByUserID))
	if err != nil {
		return err
	}
	*s = *saved
	return nil
}

func (r *ghlRepository) SetLastPush(ctx context.Context, orgID uuid.UUID, lastErr string, pushed bool) error {
	_, err := r.db.Exec(ctx, `
		UPDATE ghl_settings SET last_error = $2, last_pushed_at = CASE WHEN $3 THEN now() ELSE last_pushed_at END
		WHERE organization_id = $1`, orgID, lastErr, pushed)
	return err
}

const ghlPushCols = `id, organization_id, contact_email, campaign_key, campaign_id, contact_id, intent, status, attempts,
	ghl_contact_id, ghl_opportunity_id, last_error, next_attempt_at, pushed_at, created_at, updated_at`

func scanGHLPush(row pgx.Row) (*models.GHLPush, error) {
	var p models.GHLPush
	var status string
	if err := row.Scan(&p.ID, &p.OrganizationID, &p.ContactEmail, &p.CampaignKey, &p.CampaignID, &p.ContactID, &p.Intent,
		&status, &p.Attempts, &p.GHLContactID, &p.GHLOpportunityID, &p.LastError, &p.NextAttemptAt, &p.PushedAt,
		&p.CreatedAt, &p.UpdatedAt); err != nil {
		return nil, err
	}
	p.Status = models.GHLPushStatus(status)
	return &p, nil
}

func collectGHLPushes(rows pgx.Rows) ([]models.GHLPush, error) {
	defer rows.Close()
	out := []models.GHLPush{}
	for rows.Next() {
		p, err := scanGHLPush(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *p)
	}
	return out, rows.Err()
}

func (r *ghlRepository) EnqueuePush(ctx context.Context, p *models.GHLPush) (bool, error) {
	created, err := scanGHLPush(r.db.QueryRow(ctx, `
		INSERT INTO ghl_pushes (organization_id, contact_email, campaign_key, campaign_id, contact_id, intent)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (organization_id, contact_email, campaign_key) DO NOTHING
		RETURNING `+ghlPushCols,
		p.OrganizationID, strings.ToLower(p.ContactEmail), p.CampaignKey, p.CampaignID, p.ContactID, p.Intent))
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	*p = *created
	return true, nil
}

func (r *ghlRepository) ClaimPush(ctx context.Context, id uuid.UUID, lease time.Duration) (*models.GHLPush, error) {
	p, err := scanGHLPush(r.db.QueryRow(ctx, `
		UPDATE ghl_pushes SET claimed_until = now() + make_interval(secs => $2), updated_at = now()
		WHERE id = $1 AND status = 'pending' AND next_attempt_at <= now() AND (claimed_until IS NULL OR claimed_until < now())
		RETURNING `+ghlPushCols, id, lease.Seconds()))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return p, err
}

func (r *ghlRepository) ClaimDuePushes(ctx context.Context, limit int, lease time.Duration) ([]models.GHLPush, error) {
	rows, err := r.db.Query(ctx, `
		UPDATE ghl_pushes SET claimed_until = now() + make_interval(secs => $2), updated_at = now()
		WHERE id IN (
			SELECT id FROM ghl_pushes
			WHERE status = 'pending' AND next_attempt_at <= now() AND (claimed_until IS NULL OR claimed_until < now())
			ORDER BY next_attempt_at
			LIMIT $1
			FOR UPDATE SKIP LOCKED)
		RETURNING `+ghlPushCols, limit, lease.Seconds())
	if err != nil {
		return nil, err
	}
	return collectGHLPushes(rows)
}

func (r *ghlRepository) SavePushProgress(ctx context.Context, p *models.GHLPush) error {
	_, err := r.db.Exec(ctx, `
		UPDATE ghl_pushes SET ghl_contact_id = $3, ghl_opportunity_id = $4, updated_at = now()
		WHERE organization_id = $1 AND id = $2`, p.OrganizationID, p.ID, p.GHLContactID, p.GHLOpportunityID)
	return err
}

func (r *ghlRepository) FinishPush(ctx context.Context, p *models.GHLPush) error {
	_, err := r.db.Exec(ctx, `
		UPDATE ghl_pushes SET status = $3, attempts = $4, ghl_contact_id = $5, ghl_opportunity_id = $6, last_error = $7,
			next_attempt_at = $8, pushed_at = $9, claimed_until = NULL, updated_at = now()
		WHERE organization_id = $1 AND id = $2`,
		p.OrganizationID, p.ID, string(p.Status), p.Attempts, p.GHLContactID, p.GHLOpportunityID, p.LastError,
		p.NextAttemptAt, p.PushedAt)
	return err
}

func (r *ghlRepository) ListPushes(ctx context.Context, orgID uuid.UUID, limit int) ([]models.GHLPush, error) {
	rows, err := r.db.Query(ctx, `SELECT `+ghlPushCols+` FROM ghl_pushes WHERE organization_id = $1 ORDER BY created_at DESC LIMIT $2`, orgID, limit)
	if err != nil {
		return nil, err
	}
	return collectGHLPushes(rows)
}

func (r *ghlRepository) ContactDetails(ctx context.Context, orgID uuid.UUID, contactID *uuid.UUID, email string) (string, string, string, error) {
	var first, last, company string
	err := r.db.QueryRow(ctx, `
		SELECT first_name, last_name, company FROM contacts
		WHERE organization_id = $1 AND (id = $2 OR lower(email) = lower($3))
		ORDER BY (id = $2) DESC NULLS LAST
		LIMIT 1`, orgID, contactID, email).Scan(&first, &last, &company)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", "", nil
	}
	return first, last, company, err
}

func (r *ghlRepository) CampaignName(ctx context.Context, orgID, campaignID uuid.UUID) (string, error) {
	var name string
	err := r.db.QueryRow(ctx, `SELECT name FROM campaigns WHERE organization_id = $1 AND id = $2`, orgID, campaignID).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return name, err
}

func (r *ghlRepository) CampaignInOrganization(ctx context.Context, orgID, campaignID uuid.UUID) (bool, error) {
	var ok bool
	err := r.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM campaigns WHERE organization_id = $1 AND id = $2)`, orgID, campaignID).Scan(&ok)
	return ok, err
}

func (r *ghlRepository) Suppressed(ctx context.Context, orgID uuid.UUID, email string) (bool, error) {
	var out bool
	err := r.db.QueryRow(ctx, `SELECT recipient_suppressed($1, $2)`, orgID, strings.ToLower(email)).Scan(&out)
	return out, err
}

func (r *ghlRepository) ActingUser(ctx context.Context, orgID uuid.UUID, preferred *uuid.UUID) (uuid.UUID, error) {
	var uid uuid.UUID
	err := r.db.QueryRow(ctx, `
		SELECT COALESCE(
			(SELECT m.user_id FROM organization_members m WHERE m.organization_id = $1 AND m.user_id = $2),
			(SELECT owner_user_id FROM organizations WHERE id = $1))`, orgID, preferred).Scan(&uid)
	return uid, err
}
