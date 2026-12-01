package leadfinder

import (
	"context"

	"github.com/google/uuid"
	"github.com/rs/zerolog/log"

	"github.com/warmbly/warmbly/internal/models"
	"github.com/warmbly/warmbly/internal/pkg/emailverify"
)

// emailFromPeople gives a lead with no usable business address the best
// address worked out for one of its people, so Work email is filled whenever
// a decision maker's address is known.
func (s *Service) emailFromPeople(ctx context.Context, run *models.LeadEnrichmentRun, l *models.Lead) {
	if l.Email != "" {
		return
	}
	all, err := s.Repo.PeopleForLeads(ctx, run.OrganizationID, []uuid.UUID{l.ID})
	if err != nil {
		log.Warn().Err(err).Msg("leadfinder: could not read a lead's people")
		return
	}
	var best *models.LeadPerson
	for i := range all[l.ID] {
		p := &all[l.ID][i]
		if p.Email == "" || p.EmailStatus == "suppressed" || p.EmailStatus == string(emailverify.StatusInvalid) {
			continue
		}
		if best == nil || p.EmailConfidence > best.EmailConfidence {
			best = p
		}
	}
	if best == nil {
		return
	}
	status := best.EmailStatus
	if status == models.LeadPersonStatusGuessed {
		status = ""
	}
	for _, e := range l.Emails {
		if e.Email == best.Email {
			l.Email = best.Email
			return
		}
	}
	l.Emails = append(l.Emails, models.LeadEmail{Email: best.Email, Source: "pattern", DomainMatch: emailDomainMatches(best.Email, l.Domain), Status: status})
	l.Email = best.Email
}
