package repository

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/warmbly/warmbly/internal/config"
	"github.com/warmbly/warmbly/internal/pkg/nlcompliance"
)

// RequestStaleLeadVerification queues a check for leads of active campaigns
// that have not been emailed yet and whose verdict is older than maxAgeDays,
// so their first email waits for a fresh one. Manual verdicts and addresses
// real mail reached within evidenceDays are left alone. Returns rows queued.
func (r *contactRepository) RequestStaleLeadVerification(ctx context.Context, maxAgeDays, evidenceDays, limit int) (int, error) {
	if maxAgeDays <= 0 || limit <= 0 {
		return 0, nil
	}
	cmd, err := resultDB(ctx, r.DB).Exec(ctx, `
		UPDATE contacts
		SET verification_requested_at = NOW()
		WHERE id IN (
			SELECT DISTINCT c.id
			FROM campaign_leads cl
			JOIN campaigns k ON k.id = cl.campaign_id AND k.status = 'active'
			JOIN contacts c ON c.id = cl.contact_id
			WHERE c.organization_id = k.organization_id
			  AND c.verification_requested_at IS NULL
			  AND c.verification_source <> 'manual'
			  AND (c.verification_checked_at IS NULL OR c.verification_checked_at < NOW() - make_interval(days => $1))
			  AND (c.verification_evidence_at IS NULL OR c.verification_evidence_at < NOW() - make_interval(days => $2))
			  AND NOT EXISTS (
			    SELECT 1 FROM campaign_contact_progress p
			    WHERE p.campaign_id = cl.campaign_id AND p.contact_id = cl.contact_id
			      AND (p.sent_at IS NOT NULL OR p.dispatched_at IS NOT NULL)
			  )
			LIMIT $3
		)
		  AND verification_requested_at IS NULL`, maxAgeDays, evidenceDays, limit)
	if err != nil {
		return 0, err
	}
	return int(cmd.RowsAffected()), nil
}

// FirstSendVerification is what routing reads to tell whether a lead's
// verdict is fresh enough for its first email.
type FirstSendVerification struct {
	CheckedAt   *time.Time
	RequestedAt *time.Time
	Source      string
	EvidenceAt  *time.Time
}

// AwaitsRecheck reports whether a lead's first email must wait for a fresh
// check: one is already queued, or the verdict is older than maxAge. A manual
// verdict, or real mail reaching the address within evidenceFresh, stands.
func (v FirstSendVerification) AwaitsRecheck(now time.Time, maxAge, evidenceFresh time.Duration) bool {
	if maxAge <= 0 {
		return false
	}
	if v.RequestedAt != nil {
		return true
	}
	if strings.EqualFold(v.Source, "manual") {
		return false
	}
	if v.EvidenceAt != nil && now.Sub(*v.EvidenceAt) < evidenceFresh {
		return false
	}
	return v.CheckedAt == nil || now.Sub(*v.CheckedAt) > maxAge
}

// SuppressUnverifiable adds an address that failed verification to the
// workspace's suppression list. An existing entry is kept as it is.
func (r *advancedOutreachRepository) SuppressUnverifiable(ctx context.Context, orgID uuid.UUID, email, reason string) error {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" {
		return nil
	}
	_, err := resultDB(ctx, r.db).Exec(ctx, `
		INSERT INTO suppressed_recipients (organization_id, email, kind, reason, source, metadata, created_at, updated_at)
		VALUES ($1, $2, 'email', $3, 'verification', '{}'::jsonb, NOW(), NOW())
		ON CONFLICT (organization_id, email) DO NOTHING`, orgID, email, reason)
	return err
}

// verifyRecheckWait is how soon routing looks again at a lead whose first
// email waits for a fresh check; the verifier passes every minute.
const verifyRecheckWait = 2 * time.Minute

// awaitFreshVerdict holds a lead's first email until its address verdict is
// newer than verifyMaxAge. Only an email step waits; a hold with no end
// already keeps the step back.
func (cr *campaignRouter) awaitFreshVerdict(out *ContactRoute, in routeInput) {
	if out.Target == nil || !out.IsNewLead || !cr.isEmailStep(*out.Target) {
		return
	}
	if out.Hold != nil && out.Hold.Until == nil {
		return
	}
	if !in.verify.AwaitsRecheck(cr.now, cr.verifyMaxAge, time.Duration(config.VerificationEvidenceFreshDays)*24*time.Hour) {
		return
	}
	out.AwaitingVerification = true
	at := cr.now.Add(verifyRecheckWait)
	if out.DueAt == nil || out.DueAt.Before(at) {
		out.DueAt = &at
	}
}

// blockNaturalPerson ends the email flow for a contact whose business is an
// eenmanszaak, VOF, maatschap or CV: its owners are natural persons, and cold
// email to them needs prior consent. Steps that are not email are left alone.
func (cr *campaignRouter) blockNaturalPerson(out *ContactRoute, in routeInput) bool {
	if out.Target == nil || !cr.isEmailStep(*out.Target) {
		return false
	}
	form, ok := nlcompliance.NaturalPersonForm(in.company, in.legalForm)
	if !ok {
		return false
	}
	out.BlockedLegalForm = form
	out.Target, out.DueAt = nil, nil
	return true
}

// SuppressDomainOnce suppresses a whole domain, leaving an existing entry for
// it as it is. Returns whether a new entry was written.
func (r *advancedOutreachRepository) SuppressDomainOnce(ctx context.Context, orgID uuid.UUID, domain, reason, source string, campaignID *uuid.UUID) (bool, error) {
	domain = strings.ToLower(strings.TrimSpace(domain))
	if domain == "" {
		return false, nil
	}
	cmd, err := resultDB(ctx, r.db).Exec(ctx, `
		INSERT INTO suppressed_recipients (organization_id, email, kind, reason, source, campaign_id, metadata, created_at, updated_at)
		VALUES ($1, $2, 'domain', $3, $4, $5, '{}'::jsonb, NOW(), NOW())
		ON CONFLICT (organization_id, email) DO NOTHING`, orgID, domain, reason, source, campaignID)
	if err != nil {
		return false, err
	}
	return cmd.RowsAffected() > 0, nil
}

// blockGuessed ends the email flow for an address the lead finder only
// guessed from a pattern, until a check proves it valid.
func (cr *campaignRouter) blockGuessed(out *ContactRoute, in routeInput) bool {
	if out.Target == nil || !cr.isEmailStep(*out.Target) {
		return false
	}
	if in.emailConfidence != "guess" || in.verificationStatus == "valid" {
		return false
	}
	out.BlockedGuess = true
	out.Target, out.DueAt = nil, nil
	return true
}
