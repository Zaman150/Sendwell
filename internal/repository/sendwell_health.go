package repository

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// SenderHealthRepository stores hourly sender health snapshots.
type SenderHealthRepository struct{ db *pgxpool.Pool }

// NewSenderHealthRepository builds the repository.
func NewSenderHealthRepository(db *pgxpool.Pool) *SenderHealthRepository {
	return &SenderHealthRepository{db: db}
}

// SenderHealthState is a mailbox's last score and alert state.
type SenderHealthState struct {
	Score      *int
	AlertArmed bool
	// Peak is the highest score in the last seven days, nil when none.
	Peak *int
}

// OrganizationsWithMailboxes lists organizations that have a mailbox.
func (r *SenderHealthRepository) OrganizationsWithMailboxes(ctx context.Context) ([]uuid.UUID, error) {
	rows, err := resultDB(ctx, r.db).Query(ctx, `SELECT DISTINCT organization_id FROM email_accounts WHERE organization_id IS NOT NULL`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// State reads a mailbox's last snapshot and its seven-day peak.
func (r *SenderHealthRepository) State(ctx context.Context, accountID uuid.UUID) (SenderHealthState, error) {
	st := SenderHealthState{AlertArmed: true}
	err := resultDB(ctx, r.db).QueryRow(ctx, `
		SELECT h.score, COALESCE(h.alert_armed, true),
		       (SELECT MAX(score) FROM sender_health_history x
		        WHERE x.email_account_id = $1 AND x.measured_at > now() - interval '7 days')
		FROM (SELECT 1) one LEFT JOIN sender_health h ON h.email_account_id = $1`, accountID).Scan(&st.Score, &st.AlertArmed, &st.Peak)
	return st, err
}

// Record stores this hour's score and the alert state, and prunes history
// older than eight days.
func (r *SenderHealthRepository) Record(ctx context.Context, orgID, accountID uuid.UUID, at time.Time, score *int, sample int, armed, alerted bool) error {
	_, err := resultDB(ctx, r.db).Exec(ctx, `
		WITH h AS (
		    INSERT INTO sender_health_history (email_account_id, organization_id, measured_at, score, sample)
		    VALUES ($2, $1, $3, $4, $5) ON CONFLICT DO NOTHING
		), p AS (
		    DELETE FROM sender_health_history WHERE email_account_id = $2 AND measured_at < now() - interval '8 days'
		)
		INSERT INTO sender_health (email_account_id, organization_id, score, sample, measured_at, alert_armed, alerted_at)
		VALUES ($2, $1, $4, $5, $3, $6, CASE WHEN $7 THEN $3 END)
		ON CONFLICT (email_account_id) DO UPDATE SET score = EXCLUDED.score, sample = EXCLUDED.sample,
		    measured_at = EXCLUDED.measured_at, alert_armed = EXCLUDED.alert_armed,
		    alerted_at = COALESCE(EXCLUDED.alerted_at, sender_health.alerted_at)`,
		orgID, accountID, at, score, sample, armed, alerted)
	return err
}

// MailboxAddress is a mailbox's address, for the alert text.
func (r *SenderHealthRepository) MailboxAddress(ctx context.Context, accountID uuid.UUID) (string, error) {
	var email string
	err := resultDB(ctx, r.db).QueryRow(ctx, `SELECT email FROM email_accounts WHERE id = $1`, accountID).Scan(&email)
	return email, err
}
