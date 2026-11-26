package repository

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/warmbly/warmbly/internal/models"
)

// SupabaseLeadSourceRepository stores Supabase lead sync sources and answers the checks a run makes.
type SupabaseLeadSourceRepository interface {
	Create(ctx context.Context, src *models.SupabaseLeadSource) error
	List(ctx context.Context, orgID uuid.UUID) ([]models.SupabaseLeadSource, error)
	Get(ctx context.Context, orgID, id uuid.UUID) (*models.SupabaseLeadSource, error)
	// Update saves src; resetCursor makes the next run read the table from the start.
	Update(ctx context.Context, src *models.SupabaseLeadSource, resetCursor bool) error
	Delete(ctx context.Context, orgID, id uuid.UUID) (bool, error)
	// ClaimDue marks up to limit due sources running and returns them; a run stuck past stale is taken over.
	ClaimDue(ctx context.Context, limit int, stale time.Duration) ([]models.SupabaseLeadSource, error)
	// Claim marks one source running now, whatever its schedule; false when another run holds it.
	Claim(ctx context.Context, orgID, id uuid.UUID, stale time.Duration) (*models.SupabaseLeadSource, bool, error)
	Finish(ctx context.Context, id uuid.UUID, cursor *time.Time, result *models.SupabaseSyncResult, runErr string) error
	// ImportingUser is who a run imports as: the source's creator, else the workspace owner.
	ImportingUser(ctx context.Context, src *models.SupabaseLeadSource) (uuid.UUID, error)
	SuppressedEmails(ctx context.Context, orgID uuid.UUID, emails []string) (map[string]bool, error)
	// KnownPeople returns the domain|name keys among keys that already belong to a contact.
	KnownPeople(ctx context.Context, orgID uuid.UUID, keys []string) (map[string]bool, error)
	CampaignInOrganization(ctx context.Context, orgID, campaignID uuid.UUID) (bool, error)
}

type supabaseLeadSourceRepository struct{ db *pgxpool.Pool }

func NewSupabaseLeadSourceRepository(db *pgxpool.Pool) SupabaseLeadSourceRepository {
	return &supabaseLeadSourceRepository{db: db}
}

const supabaseSourceCols = `id, organization_id, created_by_user_id, label, table_name, columns, include_catch_all, include_unknown,
	target_campaign_id, category_ids, interval_minutes, enabled, cursor_scraped_at, status, next_run_at,
	last_synced_at, last_error, last_result, created_at, updated_at`

func scanSupabaseSource(row pgx.Row) (*models.SupabaseLeadSource, error) {
	var s models.SupabaseLeadSource
	var columns, result []byte
	if err := row.Scan(&s.ID, &s.OrganizationID, &s.CreatedByUserID, &s.Label, &s.TableName, &columns, &s.IncludeCatchAll, &s.IncludeUnknown,
		&s.TargetCampaignID, &s.CategoryIDs, &s.IntervalMinutes, &s.Enabled, &s.CursorScrapedAt, &s.Status, &s.NextRunAt,
		&s.LastSyncedAt, &s.LastError, &result, &s.CreatedAt, &s.UpdatedAt); err != nil {
		return nil, err
	}
	if len(columns) > 0 {
		_ = json.Unmarshal(columns, &s.Columns)
	}
	if len(result) > 0 {
		s.LastResult = &models.SupabaseSyncResult{}
		if err := json.Unmarshal(result, s.LastResult); err != nil {
			s.LastResult = nil
		}
	}
	if s.CategoryIDs == nil {
		s.CategoryIDs = []string{}
	}
	return &s, nil
}

func collectSupabaseSources(rows pgx.Rows) ([]models.SupabaseLeadSource, error) {
	defer rows.Close()
	out := []models.SupabaseLeadSource{}
	for rows.Next() {
		s, err := scanSupabaseSource(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *s)
	}
	return out, rows.Err()
}

func (r *supabaseLeadSourceRepository) Create(ctx context.Context, src *models.SupabaseLeadSource) error {
	columns, err := json.Marshal(src.Columns)
	if err != nil {
		return err
	}
	created, err := scanSupabaseSource(r.db.QueryRow(ctx, `
		INSERT INTO supabase_lead_sources (organization_id, created_by_user_id, label, table_name, columns, include_catch_all,
			include_unknown, target_campaign_id, category_ids, interval_minutes, enabled)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		RETURNING `+supabaseSourceCols,
		src.OrganizationID, src.CreatedByUserID, src.Label, src.TableName, columns, src.IncludeCatchAll,
		src.IncludeUnknown, src.TargetCampaignID, src.CategoryIDs, src.IntervalMinutes, src.Enabled))
	if err != nil {
		return err
	}
	*src = *created
	return nil
}

func (r *supabaseLeadSourceRepository) List(ctx context.Context, orgID uuid.UUID) ([]models.SupabaseLeadSource, error) {
	rows, err := r.db.Query(ctx, `SELECT `+supabaseSourceCols+` FROM supabase_lead_sources WHERE organization_id = $1 ORDER BY created_at DESC`, orgID)
	if err != nil {
		return nil, err
	}
	return collectSupabaseSources(rows)
}

func (r *supabaseLeadSourceRepository) Get(ctx context.Context, orgID, id uuid.UUID) (*models.SupabaseLeadSource, error) {
	s, err := scanSupabaseSource(r.db.QueryRow(ctx, `SELECT `+supabaseSourceCols+` FROM supabase_lead_sources WHERE organization_id = $1 AND id = $2`, orgID, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return s, err
}

func (r *supabaseLeadSourceRepository) Update(ctx context.Context, src *models.SupabaseLeadSource, resetCursor bool) error {
	columns, err := json.Marshal(src.Columns)
	if err != nil {
		return err
	}
	updated, err := scanSupabaseSource(r.db.QueryRow(ctx, `
		UPDATE supabase_lead_sources
		SET label = $3, table_name = $4, columns = $5, include_catch_all = $6, include_unknown = $7,
		    target_campaign_id = $8, category_ids = $9, interval_minutes = $10, enabled = $11, updated_at = NOW(),
		    cursor_scraped_at = CASE WHEN $12 THEN NULL ELSE cursor_scraped_at END
		WHERE organization_id = $1 AND id = $2
		RETURNING `+supabaseSourceCols,
		src.OrganizationID, src.ID, src.Label, src.TableName, columns, src.IncludeCatchAll, src.IncludeUnknown,
		src.TargetCampaignID, src.CategoryIDs, src.IntervalMinutes, src.Enabled, resetCursor))
	if err != nil {
		return err
	}
	*src = *updated
	return nil
}

func (r *supabaseLeadSourceRepository) Delete(ctx context.Context, orgID, id uuid.UUID) (bool, error) {
	tag, err := r.db.Exec(ctx, `DELETE FROM supabase_lead_sources WHERE organization_id = $1 AND id = $2`, orgID, id)
	return tag.RowsAffected() > 0, err
}

func (r *supabaseLeadSourceRepository) ClaimDue(ctx context.Context, limit int, stale time.Duration) ([]models.SupabaseLeadSource, error) {
	rows, err := r.db.Query(ctx, `
		UPDATE supabase_lead_sources SET status = 'running', running_since = NOW(), updated_at = NOW()
		WHERE id IN (
			SELECT id FROM supabase_lead_sources
			WHERE enabled AND next_run_at <= NOW()
			  AND (status <> 'running' OR running_since < NOW() - make_interval(secs => $2))
			ORDER BY next_run_at
			LIMIT $1
			FOR UPDATE SKIP LOCKED
		)
		RETURNING `+supabaseSourceCols, limit, stale.Seconds())
	if err != nil {
		return nil, err
	}
	return collectSupabaseSources(rows)
}

func (r *supabaseLeadSourceRepository) Claim(ctx context.Context, orgID, id uuid.UUID, stale time.Duration) (*models.SupabaseLeadSource, bool, error) {
	s, err := scanSupabaseSource(r.db.QueryRow(ctx, `
		UPDATE supabase_lead_sources SET status = 'running', running_since = NOW(), updated_at = NOW()
		WHERE organization_id = $1 AND id = $2
		  AND (status <> 'running' OR running_since < NOW() - make_interval(secs => $3))
		RETURNING `+supabaseSourceCols, orgID, id, stale.Seconds()))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return s, true, nil
}

func (r *supabaseLeadSourceRepository) Finish(ctx context.Context, id uuid.UUID, cursor *time.Time, result *models.SupabaseSyncResult, runErr string) error {
	var resultJSON []byte
	if result != nil {
		b, err := json.Marshal(result)
		if err != nil {
			return err
		}
		resultJSON = b
	}
	status := models.SupabaseSyncIdle
	if runErr != "" {
		status = models.SupabaseSyncError
	}
	_, err := r.db.Exec(ctx, `
		UPDATE supabase_lead_sources
		SET status = $2, running_since = NULL, last_error = $3,
		    cursor_scraped_at = COALESCE($4, cursor_scraped_at),
		    last_result = COALESCE($5, last_result),
		    last_synced_at = CASE WHEN $3 = '' THEN NOW() ELSE last_synced_at END,
		    next_run_at = NOW() + make_interval(mins => interval_minutes),
		    updated_at = NOW()
		WHERE id = $1`, id, status, runErr, cursor, resultJSON)
	return err
}

func (r *supabaseLeadSourceRepository) ImportingUser(ctx context.Context, src *models.SupabaseLeadSource) (uuid.UUID, error) {
	var uid uuid.UUID
	err := r.db.QueryRow(ctx, `
		SELECT COALESCE(
			(SELECT m.user_id FROM organization_members m WHERE m.organization_id = $1 AND m.user_id = $2),
			(SELECT owner_user_id FROM organizations WHERE id = $1))`, src.OrganizationID, src.CreatedByUserID).Scan(&uid)
	return uid, err
}

func (r *supabaseLeadSourceRepository) SuppressedEmails(ctx context.Context, orgID uuid.UUID, emails []string) (map[string]bool, error) {
	out := map[string]bool{}
	if len(emails) == 0 {
		return out, nil
	}
	rows, err := r.db.Query(ctx, `SELECT addr FROM UNNEST($2::text[]) AS a(addr) WHERE recipient_suppressed($1, addr)`, orgID, emails)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var addr string
		if err := rows.Scan(&addr); err != nil {
			return nil, err
		}
		out[strings.ToLower(addr)] = true
	}
	return out, rows.Err()
}

func (r *supabaseLeadSourceRepository) KnownPeople(ctx context.Context, orgID uuid.UUID, keys []string) (map[string]bool, error) {
	out := map[string]bool{}
	if len(keys) == 0 {
		return out, nil
	}
	rows, err := r.db.Query(ctx, `
		SELECT k FROM UNNEST($2::text[]) AS a(k)
		WHERE EXISTS (
			SELECT 1 FROM contacts c
			WHERE c.organization_id = $1
			  AND lower(split_part(c.email, '@', 2)) || '|' || lower(btrim(concat_ws(' ', c.first_name, c.last_name))) = a.k
		)`, orgID, keys)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			return nil, err
		}
		out[k] = true
	}
	return out, rows.Err()
}

func (r *supabaseLeadSourceRepository) CampaignInOrganization(ctx context.Context, orgID, campaignID uuid.UUID) (bool, error) {
	var ok bool
	err := r.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM campaigns WHERE organization_id = $1 AND id = $2)`, orgID, campaignID).Scan(&ok)
	return ok, err
}
