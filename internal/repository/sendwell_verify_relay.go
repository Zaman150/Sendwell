package repository

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// RelayEmail is one lead address a verify relay is asked to check.
type RelayEmail struct {
	OrganizationID uuid.UUID `json:"organization_id"`
	LeadID         uuid.UUID `json:"lead_id"`
	Email          string    `json:"email"`
}

// RelayPendingEmails lists lead addresses never checked, or left unknown by the
// server's own check, that no relay has settled yet, newest leads first, with a
// lead's addresses together. With recheck, addresses an earlier check skipped as
// undisclosed are offered again, and so are those a relay could not settle when
// their lead was last written before the given time (the start of that run).
func (r *leadFinderRepository) RelayPendingEmails(ctx context.Context, limit int, recheck bool, before *time.Time) ([]RelayEmail, error) {
	const pending = `COALESCE(e->>'status', '') IN ('', 'unknown')
		  AND (COALESCE(e->>'sub_status', '') <> 'relay_unknown' OR ($2 AND l.updated_at < $3::timestamptz))
		  AND ($2 OR COALESCE(e->>'sub_status', '') <> 'undisclosed')`
	rows, err := r.db.Query(ctx, `
		WITH picked AS (
			SELECT l.id FROM leads l
			WHERE EXISTS (SELECT 1 FROM jsonb_array_elements(COALESCE(l.emails, '[]'::jsonb)) e WHERE `+pending+`)
			ORDER BY l.updated_at DESC
			LIMIT $1
		)
		SELECT l.organization_id, l.id, e->>'email'
		FROM leads l JOIN picked USING (id), jsonb_array_elements(COALESCE(l.emails, '[]'::jsonb)) e
		WHERE `+pending+`
		ORDER BY l.updated_at DESC, l.id`, limit, recheck, before)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []RelayEmail{}
	for rows.Next() {
		var e RelayEmail
		if err := rows.Scan(&e.OrganizationID, &e.LeadID, &e.Email); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// UpdateLeadEmails stores a lead's addresses and its primary one.
func (r *leadFinderRepository) UpdateLeadEmails(ctx context.Context, orgID, id uuid.UUID, email string, emails any) error {
	_, err := r.db.Exec(ctx, `UPDATE leads SET email = $3, emails = $4, updated_at = NOW() WHERE organization_id = $1 AND id = $2`,
		orgID, id, email, jsonOr(emails, "[]"))
	if err != nil {
		return err
	}
	_, err = r.db.Exec(ctx, `UPDATE leads SET score = `+leadScoreSQL+` WHERE id = $1`, id)
	return err
}
