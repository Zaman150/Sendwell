package advanced

import (
	"context"

	"github.com/google/uuid"
	"github.com/rs/zerolog/log"

	"github.com/warmbly/warmbly/internal/models"
	"github.com/warmbly/warmbly/internal/pkg/nlcompliance"
)

// domainSuppressor is the repository's insert-if-absent domain suppression.
type domainSuppressor interface {
	SuppressDomainOnce(ctx context.Context, orgID uuid.UUID, domain, reason, source string, campaignID *uuid.UUID) (bool, error)
}

// suppressNoAcquisition suppresses the sender's whole domain when a message
// from a contact, or in one of our threads, says the organization does not
// want sales approaches ("Acquisitie wordt niet op prijs gesteld"). An
// auto-reply or signature counts: it states the organization's policy. A
// consumer mail domain is never suppressed whole.
func (s *service) suppressNoAcquisition(ctx context.Context, orgID uuid.UUID, sender, text string, campaignID *uuid.UUID) bool {
	if !nlcompliance.RefusesAcquisition(text) {
		return false
	}
	domain := nlcompliance.AddressDomain(sender)
	if nlcompliance.SharedMailDomain(domain) {
		return false
	}
	sup, ok := s.repo.(domainSuppressor)
	if !ok {
		return false
	}
	added, err := sup.SuppressDomainOnce(ctx, orgID, domain, "The organization does not want sales approaches (acquisitie)", "no_acquisition", campaignID)
	if err != nil {
		log.Warn().Err(err).Str("organization_id", orgID.String()).Msg("no-acquisition: could not suppress the domain")
		return false
	}
	return added
}

// PreflightExtra adds checks to a campaign's preflight report.
type PreflightExtra func(ctx context.Context, orgID uuid.UUID, c *models.Campaign) ([]models.PreflightCheckResult, []string)

// WirePreflightExtra adds Sendwell's compliance checks to preflight.
func (s *service) WirePreflightExtra(fn PreflightExtra) { s.preflightExtra = fn }
