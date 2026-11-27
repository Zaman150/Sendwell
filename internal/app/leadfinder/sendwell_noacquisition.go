package leadfinder

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"github.com/rs/zerolog/log"

	"github.com/warmbly/warmbly/internal/models"
	"github.com/warmbly/warmbly/internal/pkg/nlcompliance"
)

// SignalNoAcquisition marks a site that says it wants no sales approaches.
const SignalNoAcquisition = "no_acquisition"

// DomainSuppressor suppresses a whole domain for a workspace, keeping an existing entry.
type DomainSuppressor interface {
	SuppressDomainOnce(ctx context.Context, orgID uuid.UUID, domain, reason, source string, campaignID *uuid.UUID) (bool, error)
}

// noAcquisitionPage is the first page whose visible text refuses sales approaches.
func noAcquisitionPage(pages []*page) string {
	for _, p := range pages {
		if p == nil {
			continue
		}
		if nlcompliance.RefusesAcquisition(strings.Join(p.segments, " ")) {
			return p.url.String()
		}
	}
	return ""
}

// suppressNoAcquisition suppresses the lead's domain for its workspace when its
// site refused sales approaches.
func (s *Service) suppressNoAcquisition(ctx context.Context, l *models.Lead) {
	if s.Suppress == nil || l.Site.NoAcquisitionURL == "" {
		return
	}
	domain := l.Domain
	if domain == "" {
		return
	}
	if nlcompliance.SharedMailDomain(domain) {
		return
	}
	reason := "The website says it wants no sales approaches (acquisitie): " + l.Site.NoAcquisitionURL
	if _, err := s.Suppress.SuppressDomainOnce(ctx, l.OrganizationID, domain, reason, "no_acquisition", nil); err != nil {
		log.Warn().Err(err).Str("lead_id", l.ID.String()).Msg("lead finder: could not suppress a no-acquisition domain")
	}
}
