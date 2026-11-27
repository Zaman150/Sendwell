package tasks

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/rs/zerolog/log"

	"github.com/warmbly/warmbly/internal/app/compliance"
	"github.com/warmbly/warmbly/internal/errx"
	"github.com/warmbly/warmbly/internal/models"
	"github.com/warmbly/warmbly/internal/pkg/mailhtml"
	"github.com/warmbly/warmbly/internal/pkg/presend"
	"github.com/warmbly/warmbly/internal/repository"
)

// ComplianceSource reads a workspace's sender identity.
type ComplianceSource interface {
	Get(ctx context.Context, orgID uuid.UUID) (models.ComplianceSettings, *errx.Error)
}

func (s *tasksService) SetCompliance(c ComplianceSource) { s.compliance = c }

// contactSource is where the contact's details were found, for the data-source line.
func contactSource(c *models.Contact) string {
	if c == nil {
		return ""
	}
	for _, k := range []string{"source", "source_url", "bron"} {
		if v := c.CustomFields[k]; v != "" {
			return v
		}
	}
	return ""
}

// appendIdentity adds the sender identity and data-source lines after the
// signature, above the opt-out line.
func (s *tasksService) appendIdentity(ctx context.Context, orgID uuid.UUID, contact *models.Contact, bodyHTML, bodyPlain string) (string, string) {
	if s.compliance == nil {
		return bodyHTML, bodyPlain
	}
	settings, xerr := s.compliance.Get(ctx, orgID)
	if xerr != nil {
		log.Warn().Str("organization_id", orgID.String()).Msg("compliance: could not read the sender identity; sending without it")
		return bodyHTML, bodyPlain
	}
	return appendFooter(bodyHTML, bodyPlain, compliance.ForRecipient(settings, recipientLanguage(settings, contact)), contactSource(contact))
}

func appendFooter(bodyHTML, bodyPlain string, settings models.ComplianceSettings, source string) (string, string) {
	htmlPart, plainPart := compliance.Footer(settings, source)
	if htmlPart == "" {
		return bodyHTML, bodyPlain
	}
	if bodyHTML != "" {
		bodyHTML = mailhtml.AppendToContent(bodyHTML, htmlPart)
	}
	if bodyPlain != "" {
		bodyPlain += "\n\n" + plainPart
	}
	return bodyHTML, bodyPlain
}

// footerFor is the identity footer for previews and test sends.
func (s *tasksService) footerFor(ctx context.Context, orgID uuid.UUID, contact *models.Contact) func(h, p string) (string, string) {
	return func(h, p string) (string, string) { return s.appendIdentity(ctx, orgID, contact, h, p) }
}

// Dutch wording for the opt-out line, used while the workspace keeps the
// English defaults and its footer language is Dutch.
const (
	optOutTextNL      = "Niet relevant? Laat het me weten, dan mail ik u niet meer."
	optOutLinkIntroNL = "Niet de juiste persoon of geen interesse?"
	optOutLinkTextNL  = "Afmelden"
)

// resolveOptOutFor is the opt-out for one recipient: an EU-targeting workspace
// sends a campaign that inherits its mode with an unsubscribe link, and the
// default wording reads in the recipient's language. Wording a workspace wrote
// itself is left alone.
func (s *tasksService) resolveOptOutFor(ctx context.Context, orgID uuid.UUID, campaign *models.Campaign, contact *models.Contact) models.UnsubscribeSettings {
	u := s.resolveOptOut(ctx, orgID, campaign)
	if s.compliance == nil {
		return u
	}
	settings, xerr := s.compliance.Get(ctx, orgID)
	if xerr != nil {
		return u
	}
	return euOptOut(u, settings, campaign.UnsubscribeMode, recipientLanguage(settings, contact))
}

func euOptOut(u models.UnsubscribeSettings, settings models.ComplianceSettings, campaignMode, lang string) models.UnsubscribeSettings {
	inherits := campaignMode == "" || campaignMode == string(models.UnsubscribeModeInherit)
	if settings.EUTargeting && inherits && u.Mode == models.UnsubscribeModeText {
		u.Mode = models.UnsubscribeModeLink
	}
	if lang == "nl" {
		return dutchOptOut(u)
	}
	return u
}

// recipientLanguage is the footer language for a contact.
func recipientLanguage(settings models.ComplianceSettings, contact *models.Contact) string {
	if contact == nil {
		return settings.Language
	}
	return compliance.RecipientLanguage(settings, contact.Email, contact.CustomFields["language"])
}

func dutchOptOut(u models.UnsubscribeSettings) models.UnsubscribeSettings {
	if u.Text == models.DefaultUnsubscribeText {
		u.Text = optOutTextNL
	}
	if u.LinkIntro == models.DefaultUnsubscribeLinkIntro {
		u.LinkIntro = optOutLinkIntroNL
	}
	if u.LinkText == models.DefaultUnsubscribeLinkText {
		u.LinkText = optOutLinkTextNL
	}
	return u
}

// OutboxGate is the Approval Outbox's pause switches and review hold.
type OutboxGate interface {
	SendingPaused(ctx context.Context, orgID uuid.UUID) (bool, string, error)
	HoldForReview(ctx context.Context, campaignID, contactID uuid.UUID, reason string) error
}

// SendRules reads the workspace's limits for generated copy.
type SendRules interface {
	Get(ctx context.Context, orgID uuid.UUID) (models.ICPProfile, *errx.Error)
}

// SetOutbox wires the pause switches, the review hold and the copy limits.
func (s *tasksService) SetOutbox(o OutboxGate, rules SendRules) {
	s.outbox = o
	s.sendRules = rules
}

// pausedRecheck is how often a paused campaign looks again.
const pausedRecheck = 5 * time.Minute

// sendingPaused parks the pass while campaign sending is paused for the
// workspace or the instance. A read failure sends nothing either: a pause that
// cannot be read is treated as on, and checked again shortly.
func (s *tasksService) sendingPaused(ctx context.Context, orgID, campaignID uuid.UUID, task *Task) bool {
	if s.outbox == nil || task == nil {
		return false
	}
	paused, scope, err := s.outbox.SendingPaused(ctx, orgID)
	if err == nil && !paused {
		return false
	}
	// Complete this pass and book a fresh one, the way the daily limit does: a
	// pass handed back as pending reads as a failure and backs off further.
	if cerr := s.createCampaignTask(ctx, campaignID, task.EmailAccountID, time.Now().Add(pausedRecheck)); cerr != nil {
		log.Warn().Err(cerr).Str("campaign_id", campaignID.String()).Msg("outbox: could not schedule a paused campaign's next pass")
	}
	_ = s.taskRepo.UpdateTaskStatus(ctx, task.ID, "completed")
	if err == nil && s.campaignLogRepo != nil {
		now := time.Now().UTC()
		day := now.Format("2006-01-02")
		_, _ = s.campaignLogRepo.CreateLogOnce(ctx, &repository.CampaignLogEntry{CampaignID: campaignID, EventType: "sending_paused",
			Message:  "Sending is paused for the " + scope + "; nothing is sent until it is resumed",
			Metadata: map[string]interface{}{"scope": scope, "day": day}}, "day", day, now.Truncate(24*time.Hour))
	}
	return true
}

// preSendCheck runs the deterministic checker on the copy as it will go out.
// A failing email is not sent: the lead goes back to the review queue with
// the reasons, and the pass moves on.
func (s *tasksService) preSendCheck(ctx context.Context, orgID uuid.UUID, campaign *models.Campaign, contact *models.Contact, account *models.Email, subject, bodyHTML, bodyPlain, unsubURL string) []presend.Finding {
	if s.sendRules == nil {
		return nil
	}
	rules, xerr := s.sendRules.Get(ctx, orgID)
	if xerr != nil {
		return nil
	}
	in := presend.Input{Subject: subject, HTML: bodyHTML, Plain: bodyPlain,
		VerificationStatus: contact.VerificationStatus, EmailConfidence: contact.CustomFields["email_confidence"],
		BannedPhrases: rules.BannedPhrases, MaxWords: rules.MaxWords, MaxLinks: rules.MaxLinks,
		IgnoreLinks: []string{unsubURL}}
	owned := []string{hostOf(rules.WebsiteURL)}
	if account != nil {
		owned = append(owned, domainOf(account.Email), domainOf(account.SendFrom()))
	}
	if s.compliance != nil {
		if c, xerr := s.compliance.Get(ctx, orgID); xerr == nil {
			in.CheckFooter, in.FooterReady = true, compliance.Complete(c)
			owned = append(owned, hostOf(c.PrivacyPolicyURL))
		}
	}
	in.OwnedDomains = owned
	if campaign.TrackingDomain != "" {
		in.OwnedDomains = append(in.OwnedDomains, hostOf(campaign.TrackingDomain))
	}
	return presend.Check(in)
}

func domainOf(email string) string {
	if at := strings.LastIndex(email, "@"); at >= 0 {
		return strings.ToLower(email[at+1:])
	}
	return ""
}

func hostOf(raw string) string {
	if raw == "" {
		return ""
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return strings.ToLower(u.Hostname())
}

// holdForPreSend sends the lead back to review with the checker's reasons.
func (s *tasksService) holdForPreSend(ctx context.Context, campaign *models.Campaign, contact *models.Contact, findings []presend.Finding) {
	reason := "Pre-send check: " + presend.Summary(findings)
	if err := s.outbox.HoldForReview(ctx, campaign.ID, contact.ID, reason); err != nil {
		log.Warn().Err(err).Str("campaign_id", campaign.ID.String()).Msg("outbox: could not hold a lead for review")
	}
	if s.campaignLogRepo != nil {
		s.campaignLogRepo.CreateLog(ctx, &repository.CampaignLogEntry{CampaignID: campaign.ID, EventType: "presend_held",
			Message:  fmt.Sprintf("Held %s for review: %s", contactLabel(contact), presend.Summary(findings)),
			Metadata: map[string]interface{}{"contact_id": contact.ID.String()}})
	}
}

// SendRulesFunc adapts a function to SendRules.
type SendRulesFunc func(ctx context.Context, orgID uuid.UUID) (models.ICPProfile, *errx.Error)

// Get calls the function.
func (f SendRulesFunc) Get(ctx context.Context, orgID uuid.UUID) (models.ICPProfile, *errx.Error) {
	return f(ctx, orgID)
}

// openPixelAllowed keeps the open pixel out of a contact's first email: a
// tracking image in a cold first touch hurts placement, and a follow-up's open
// is what the campaign reads anyway.
func openPixelAllowed(firstEmail bool) bool { return !firstEmail }
