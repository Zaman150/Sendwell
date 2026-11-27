package tasks

import (
	"context"

	"github.com/google/uuid"
	"github.com/rs/zerolog/log"

	"github.com/warmbly/warmbly/internal/app/compliance"
	"github.com/warmbly/warmbly/internal/errx"
	"github.com/warmbly/warmbly/internal/models"
	"github.com/warmbly/warmbly/internal/pkg/mailhtml"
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
	return appendFooter(bodyHTML, bodyPlain, settings, contactSource(contact))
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

// localizeOptOut swaps the default English opt-out copy for Dutch in a Dutch
// workspace. Wording a workspace wrote itself is left alone.
func (s *tasksService) localizeOptOut(ctx context.Context, orgID uuid.UUID, u models.UnsubscribeSettings) models.UnsubscribeSettings {
	if s.compliance == nil {
		return u
	}
	settings, xerr := s.compliance.Get(ctx, orgID)
	if xerr != nil || settings.Language != "nl" {
		return u
	}
	return dutchOptOut(u)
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
