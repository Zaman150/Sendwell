package repository

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// OutboxRepository holds the Approval Outbox switches and the review hold the
// pre-send checker uses.
type OutboxRepository struct{ db *pgxpool.Pool }

// NewOutboxRepository builds the repository.
func NewOutboxRepository(db *pgxpool.Pool) *OutboxRepository { return &OutboxRepository{db: db} }

// OutboxControls are a workspace's switches and the instance pause.
type OutboxControls struct {
	ApprovalDefault bool       `json:"approval_default"`
	PausedAt        *time.Time `json:"paused_at,omitempty"`
	PausedReason    string     `json:"paused_reason"`
	// InstancePausedAt is set while an operator paused sending on the whole instance.
	InstancePausedAt     *time.Time `json:"instance_paused_at,omitempty"`
	InstancePausedReason string     `json:"instance_paused_reason"`
}

// Controls reads a workspace's switches and the instance pause.
func (r *OutboxRepository) Controls(ctx context.Context, orgID uuid.UUID) (OutboxControls, error) {
	out := OutboxControls{ApprovalDefault: true}
	err := resultDB(ctx, r.db).QueryRow(ctx, `
		SELECT approval_default, paused_at, paused_reason FROM workspace_outreach_controls WHERE organization_id = $1`, orgID).
		Scan(&out.ApprovalDefault, &out.PausedAt, &out.PausedReason)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return out, err
	}
	out.InstancePausedAt, out.InstancePausedReason, err = r.InstancePause(ctx)
	return out, err
}

// SetApprovalDefault sets whether new campaigns start in approval mode.
func (r *OutboxRepository) SetApprovalDefault(ctx context.Context, orgID uuid.UUID, on bool) error {
	_, err := resultDB(ctx, r.db).Exec(ctx, `
		INSERT INTO workspace_outreach_controls (organization_id, approval_default) VALUES ($1, $2)
		ON CONFLICT (organization_id) DO UPDATE SET approval_default = EXCLUDED.approval_default, updated_at = now()`, orgID, on)
	return err
}

// SetWorkspacePause pauses or resumes all campaign sending for a workspace.
func (r *OutboxRepository) SetWorkspacePause(ctx context.Context, orgID, userID uuid.UUID, paused bool, reason string) error {
	_, err := resultDB(ctx, r.db).Exec(ctx, `
		INSERT INTO workspace_outreach_controls (organization_id, paused_at, paused_reason, paused_by)
		VALUES ($1, CASE WHEN $2 THEN now() END, CASE WHEN $2 THEN $3 ELSE '' END, CASE WHEN $2 THEN $4::uuid END)
		ON CONFLICT (organization_id) DO UPDATE SET
		    paused_at = CASE WHEN $2 THEN COALESCE(workspace_outreach_controls.paused_at, now()) END,
		    paused_reason = EXCLUDED.paused_reason, paused_by = EXCLUDED.paused_by, updated_at = now()`,
		orgID, paused, reason, nullUUID(userID))
	return err
}

// InstancePause reads the instance-wide pause.
func (r *OutboxRepository) InstancePause(ctx context.Context) (*time.Time, string, error) {
	var at *time.Time
	var reason string
	err := resultDB(ctx, r.db).QueryRow(ctx, `SELECT paused_at, paused_reason FROM sendwell_instance_controls WHERE id`).Scan(&at, &reason)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, "", nil
	}
	return at, reason, err
}

// SetInstancePause pauses or resumes campaign sending on the whole instance.
func (r *OutboxRepository) SetInstancePause(ctx context.Context, userID uuid.UUID, paused bool, reason string) error {
	_, err := resultDB(ctx, r.db).Exec(ctx, `
		INSERT INTO sendwell_instance_controls (id, paused_at, paused_reason, paused_by)
		VALUES (true, CASE WHEN $1 THEN now() END, CASE WHEN $1 THEN $2 ELSE '' END, CASE WHEN $1 THEN $3::uuid END)
		ON CONFLICT (id) DO UPDATE SET
		    paused_at = CASE WHEN $1 THEN COALESCE(sendwell_instance_controls.paused_at, now()) END,
		    paused_reason = EXCLUDED.paused_reason, paused_by = EXCLUDED.paused_by, updated_at = now()`,
		paused, reason, nullUUID(userID))
	return err
}

func nullUUID(id uuid.UUID) *uuid.UUID {
	if id == uuid.Nil {
		return nil
	}
	return &id
}

// SendingPaused reports whether campaign sending is paused for a workspace,
// by the workspace or by the instance, and why.
func (r *OutboxRepository) SendingPaused(ctx context.Context, orgID uuid.UUID) (bool, string, error) {
	var paused bool
	var reason string
	err := resultDB(ctx, r.db).QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM sendwell_instance_controls WHERE id AND paused_at IS NOT NULL)
		       OR EXISTS (SELECT 1 FROM workspace_outreach_controls WHERE organization_id = $1 AND paused_at IS NOT NULL),
		       COALESCE((SELECT 'instance' FROM sendwell_instance_controls WHERE id AND paused_at IS NOT NULL), 'workspace')`, orgID).
		Scan(&paused, &reason)
	return paused, reason, err
}

// HoldForReview sends a lead back to the review queue with a reason, whatever
// step it is on. Approving it in the Review tab releases it.
func (r *OutboxRepository) HoldForReview(ctx context.Context, campaignID, contactID uuid.UUID, reason string) error {
	_, err := resultDB(ctx, r.db).Exec(ctx, `
		UPDATE campaign_leads
		SET review_pending_at = COALESCE(review_pending_at, now()),
		    pause_source = CASE WHEN paused_at IS NULL THEN 'review' ELSE pause_source END,
		    pause_reason = CASE WHEN paused_at IS NULL THEN $3 ELSE pause_reason END,
		    paused_until = CASE WHEN paused_at IS NULL THEN NULL ELSE paused_until END,
		    paused_at = COALESCE(paused_at, now())
		WHERE campaign_id = $1 AND contact_id = $2`, campaignID, contactID, reason)
	return err
}

// OutboxQueue is one campaign's leads waiting for approval.
type OutboxQueue struct {
	CampaignID   uuid.UUID `json:"campaign_id"`
	CampaignName string    `json:"campaign_name"`
	Status       string    `json:"status"`
	Autopilot    bool      `json:"autopilot"`
	Waiting      int       `json:"waiting"`
	// Flagged are waiting leads the pre-send checker held, with a reason.
	Flagged int `json:"flagged"`
}

// Queue lists a workspace's campaigns with leads waiting for approval, plus
// every campaign still in approval mode.
func (r *OutboxRepository) Queue(ctx context.Context, orgID uuid.UUID) ([]OutboxQueue, error) {
	rows, err := resultDB(ctx, r.db).Query(ctx, `
		SELECT k.id, k.name, k.status, NOT k.review_leads,
		       COUNT(cl.contact_id) FILTER (WHERE cl.review_pending_at IS NOT NULL),
		       COUNT(cl.contact_id) FILTER (WHERE cl.review_pending_at IS NOT NULL AND cl.pause_source = 'review' AND COALESCE(cl.pause_reason, '') <> '')
		FROM campaigns k
		LEFT JOIN campaign_leads cl ON cl.campaign_id = k.id
		WHERE k.organization_id = $1
		GROUP BY k.id
		HAVING k.review_leads OR COUNT(cl.contact_id) FILTER (WHERE cl.review_pending_at IS NOT NULL) > 0
		ORDER BY 5 DESC, k.updated_at DESC
		LIMIT 200`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []OutboxQueue
	for rows.Next() {
		var q OutboxQueue
		if err := rows.Scan(&q.CampaignID, &q.CampaignName, &q.Status, &q.Autopilot, &q.Waiting, &q.Flagged); err != nil {
			return nil, err
		}
		out = append(out, q)
	}
	return out, rows.Err()
}

// PendingReplyDrafts counts AI reply drafts waiting for a member.
func (r *OutboxRepository) PendingReplyDrafts(ctx context.Context, orgID uuid.UUID) (int, error) {
	var n int
	err := resultDB(ctx, r.db).QueryRow(ctx, `SELECT COUNT(*) FROM ai_thread_drafts WHERE organization_id = $1 AND status = 'pending'`, orgID).Scan(&n)
	return n, err
}
