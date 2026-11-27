package emailverify

import (
	"context"

	"github.com/google/uuid"
	"github.com/rs/zerolog/log"

	"github.com/warmbly/warmbly/internal/config"
	"github.com/warmbly/warmbly/internal/pkg/emailverify"
)

// Suppressor adds an address to the workspace's suppression list, leaving any
// entry already there (an unsubscribe, a bounce) as it is.
type Suppressor interface {
	SuppressUnverifiable(ctx context.Context, orgID uuid.UUID, email, reason string) error
}

// ProbeStatus is the in-house probe's live state.
type ProbeStatus interface {
	ProbeReady() bool
	SMTPPort() emailverify.PortState
}

// StaleLeads queues a check for campaign leads whose verdict is too old for
// their first email. Implemented by the contact repository.
type StaleLeads interface {
	RequestStaleLeadVerification(ctx context.Context, maxAgeDays, evidenceDays, limit int) (int, error)
}

// suppressInvalid suppresses an address the check itself found invalid. A
// verdict that came only from real mail (a bounce) is suppressed elsewhere.
func (s *service) suppressInvalid(ctx context.Context, orgID uuid.UUID, checked, stored emailverify.Result) {
	if s.suppress == nil || checked.Status != emailverify.StatusInvalid || stored.Status != emailverify.StatusInvalid {
		return
	}
	reason := "Failed verification"
	if checked.Reason != "" {
		reason += ": " + checked.Reason
	}
	if err := s.suppress.SuppressUnverifiable(ctx, orgID, checked.Email, reason); err != nil {
		log.Warn().Err(err).Str("organization_id", orgID.String()).Msg("verification: could not suppress an invalid address")
	}
}

// builtinState is whether the in-house probe runs, and why not when it does not.
func (s *service) builtinState() (bool, string) {
	if s.probe == nil {
		return s.builtinReady, ""
	}
	if !s.probe.ProbeReady() {
		return false, "The mailbox probe is off: EMAIL_VERIFY_HELO_HOST is not set to a public hostname."
	}
	if s.probe.SMTPPort().Blocked() {
		return false, "Outbound port 25 is blocked on this server, so only syntax, mail server and disposable domains are checked."
	}
	return true, ""
}

// queueStaleLeads asks for a fresh check on leads about to get their first
// email with a verdict older than RecheckDays. Routing holds those leads
// until the check lands.
func (s *service) queueStaleLeads(ctx context.Context, limit int) {
	stale, ok := s.repo.(StaleLeads)
	if !ok || s.recheckDays <= 0 {
		return
	}
	if _, err := stale.RequestStaleLeadVerification(ctx, s.recheckDays, config.VerificationEvidenceFreshDays, limit); err != nil {
		log.Warn().Err(err).Msg("verification: could not queue stale campaign leads")
	}
}

// SetSuppressor attaches the suppression list invalid addresses are added to.
func (s *service) SetSuppressor(sup Suppressor) { s.suppress = sup }
