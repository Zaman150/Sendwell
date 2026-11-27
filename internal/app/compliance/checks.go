package compliance

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/rs/zerolog/log"

	"github.com/warmbly/warmbly/internal/errx"
	"github.com/warmbly/warmbly/internal/models"
	"github.com/warmbly/warmbly/internal/pkg/nlcompliance"
	"github.com/warmbly/warmbly/internal/repository"
)

// Launch refusal identifiers, documented in sendwell-docs/compliance.md.
const (
	CodeSenderIdentityMissing   = "sender_identity_missing"
	CodeOptOutRequired          = "opt_out_required"
	CodeListUnsubscribeRequired = "list_unsubscribe_required"
)

// leadSampleLimit bounds how many of a campaign's leads preflight reads.
const leadSampleLimit = 20000

// OutreachSettings reads the workspace's opt-out defaults.
type OutreachSettings interface {
	GetOutreachSettings(ctx context.Context, organizationID uuid.UUID) (*models.AdvancedOutreachSettings, error)
}

// LeadSource lists a campaign's leads for the lead checks.
type LeadSource interface {
	CampaignLeadIdentities(ctx context.Context, orgID, campaignID uuid.UUID, limit int) ([]repository.LeadIdentity, error)
}

// optOut is the opt-out a campaign's emails carry.
func optOut(ctx context.Context, outreach OutreachSettings, orgID uuid.UUID, c *models.Campaign) models.UnsubscribeSettings {
	base := models.DefaultAdvancedOutreachSettings().Unsubscribe
	if outreach != nil {
		if s, err := outreach.GetOutreachSettings(ctx, orgID); err == nil && s != nil {
			base = s.Unsubscribe
		}
	}
	return base.Effective(c.UnsubscribeMode)
}

// CampaignLaunchCheck refuses a launch without a complete sender identity, with
// the opt-out line off, or, for an EU-targeting workspace, without the
// List-Unsubscribe header.
func (s *Service) CampaignLaunchCheck(outreach OutreachSettings) func(ctx context.Context, orgID uuid.UUID, c *models.Campaign) *errx.Error {
	return func(ctx context.Context, orgID uuid.UUID, c *models.Campaign) *errx.Error {
		if c == nil {
			return nil
		}
		settings, xerr := s.Get(ctx, orgID)
		if xerr != nil {
			return xerr
		}
		if !Complete(settings) {
			return errx.NewWithIdentifier(errx.Unprocessable, CodeSenderIdentityMissing,
				"Add your company name, address, postcode, city and KvK number in Settings > Compliance before launching.")
		}
		if optOut(ctx, outreach, orgID, c).Mode == models.UnsubscribeModeOff {
			return errx.NewWithIdentifier(errx.Unprocessable, CodeOptOutRequired,
				"Every campaign email needs an opt-out. Turn the opt-out line back on in the campaign's settings.")
		}
		if settings.EUTargeting && !c.UnsubscribeHeader {
			return errx.NewWithIdentifier(errx.Unprocessable, CodeListUnsubscribeRequired,
				"This workspace emails people in the EU, so the List-Unsubscribe header must stay on. Turn it on in the campaign's settings.")
		}
		return nil
	}
}

// legalNote is shown in every preflight report.
const legalNote = "These checks are a starting point, not legal advice. Have a Dutch lawyer review how you collect leads and what you send."

// PreflightChecks adds the compliance checks to a campaign's preflight report.
func (s *Service) PreflightChecks(outreach OutreachSettings, leads LeadSource) func(ctx context.Context, orgID uuid.UUID, c *models.Campaign) ([]models.PreflightCheckResult, []string) {
	return func(ctx context.Context, orgID uuid.UUID, c *models.Campaign) ([]models.PreflightCheckResult, []string) {
		if c == nil {
			return nil, nil
		}
		var checks []models.PreflightCheckResult
		var recs []string
		settings, xerr := s.Get(ctx, orgID)
		if xerr == nil {
			identity := models.PreflightCheckResult{Key: "sender_identity", Passed: true, Severity: "error",
				Message: "Sender identity: " + IdentityLine(settings)}
			if !Complete(settings) {
				identity.Passed = false
				identity.Message = "The sender identity is incomplete, so the campaign cannot launch."
				identity.Remediation = "Fill in company name, address, postcode, city and KvK number in Settings > Compliance."
				recs = append(recs, "Complete the sender identity in Settings > Compliance.")
			}
			checks = append(checks, identity)
			if settings.DataSourceEnabled && settings.PrivacyPolicyURL == "" {
				checks = append(checks, models.PreflightCheckResult{Key: "privacy_policy", Passed: false, Severity: "warning",
					Message:     "The data-source line has no privacy policy link.",
					Remediation: "Add your privacy policy address in Settings > Compliance."})
				recs = append(recs, "Link your privacy policy from the data-source line.")
			}
		}

		opt := models.PreflightCheckResult{Key: "opt_out", Passed: true, Severity: "error", Message: "Every email offers an opt-out."}
		if optOut(ctx, outreach, orgID, c).Mode == models.UnsubscribeModeOff {
			opt.Passed = false
			opt.Message = "The opt-out line is off, so the campaign cannot launch."
			opt.Remediation = "Turn the opt-out line on in the campaign's settings."
			recs = append(recs, "Turn the opt-out line on.")
		}
		checks = append(checks, opt)

		if xerr == nil && settings.EUTargeting {
			lu := models.PreflightCheckResult{Key: "list_unsubscribe", Passed: true, Severity: "error",
				Message: "The List-Unsubscribe header (with one-click) is on."}
			if !c.UnsubscribeHeader {
				lu.Passed = false
				lu.Message = "The List-Unsubscribe header is off. EU recipients need it, so the campaign cannot launch."
				lu.Remediation = "Turn the List-Unsubscribe header on in the campaign's settings."
				recs = append(recs, "Turn the List-Unsubscribe header on.")
			}
			checks = append(checks, lu)
		}

		if leads != nil {
			list, err := leads.CampaignLeadIdentities(ctx, orgID, c.ID, leadSampleLimit)
			if err != nil {
				log.Warn().Err(err).Str("campaign_id", c.ID.String()).Msg("compliance: could not read leads for preflight")
			} else {
				checks, recs = leadChecks(list, checks, recs)
			}
		}

		checks = append(checks, models.PreflightCheckResult{Key: "legal_review", Passed: true, Severity: "info", Message: legalNote})
		return checks, recs
	}
}

func leadChecks(list []repository.LeadIdentity, checks []models.PreflightCheckResult, recs []string) ([]models.PreflightCheckResult, []string) {
	natural, named := 0, 0
	for _, l := range list {
		if _, ok := nlcompliance.NaturalPersonForm(l.Company, l.LegalForm); ok {
			natural++
			continue
		}
		if nlcompliance.NamedAddress(l.Email, l.FirstName, l.LastName) {
			named++
		}
	}
	np := models.PreflightCheckResult{Key: "natural_person_leads", Passed: natural == 0, Severity: "warning",
		Message: "No leads are an eenmanszaak, VOF, maatschap or CV."}
	if natural > 0 {
		np.Message = fmt.Sprintf("%d %s an eenmanszaak, VOF, maatschap or CV and will not be emailed.", natural, plural(natural, "lead is", "leads are"))
		np.Remediation = "Their owners are natural persons, and cold email to them needs prior consent."
	}
	checks = append(checks, np)
	na := models.PreflightCheckResult{Key: "named_addresses", Passed: named == 0, Severity: "warning",
		Message: "No leads use an address that names a person."}
	if named > 0 {
		na.Message = fmt.Sprintf("%d %s named addresses like first.last@.", named, plural(named, "lead uses", "leads use"))
		na.Remediation = "A named address is personal data. Check your basis for emailing these before the first step sends."
		recs = append(recs, "Check your legitimate interest for leads with named addresses.")
	}
	return append(checks, na), recs
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}
