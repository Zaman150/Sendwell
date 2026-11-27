package ghl

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net/mail"
	"strings"

	"github.com/google/uuid"
	"github.com/rs/zerolog/log"

	"github.com/warmbly/warmbly/internal/errx"
	"github.com/warmbly/warmbly/internal/models"
	"github.com/warmbly/warmbly/internal/repository"
)

// MaxInboundBody bounds a workflow webhook body.
const MaxInboundBody = 64 << 10

var (
	// ErrInboundUnauthorized answers an unknown hook and a wrong secret alike.
	ErrInboundUnauthorized = errx.NewWithIdentifier(errx.Unauthorized, "ghl_inbound_unauthorized", "Unknown HighLevel webhook or wrong secret.")
	errInboundOff          = errx.NewWithIdentifier(errx.Forbidden, "ghl_inbound_off", "Inbound enrolment from HighLevel is turned off for this workspace.")
	errInboundEmail        = errx.NewWithIdentifier(errx.BadRequest, "ghl_inbound_email", "The webhook did not carry a valid email address.")
	errInboundCampaign     = errx.NewWithIdentifier(errx.Unprocessable, "ghl_inbound_campaign", "Name a campaign_id from this workspace or set a default campaign.")
	errInboundUnavailable  = errx.NewWithIdentifier(errx.ServiceUnavailable, "ghl_inbound_unavailable", "Contact writes are not available on this instance.")
)

// InboundPayload is the contact a HighLevel workflow sends.
type InboundPayload struct {
	Email      string
	FirstName  string
	LastName   string
	Company    string
	Phone      string
	CampaignID string
	// Secret is the webhook secret when the workflow could only put it in the body.
	Secret string
}

// ParseInbound reads a workflow webhook body. It accepts HighLevel's standard webhook keys and
// camelCase ones, at the top level or under customData.
func ParseInbound(body []byte) (InboundPayload, error) {
	var root map[string]any
	if err := json.Unmarshal(body, &root); err != nil {
		return InboundPayload{}, err
	}
	scopes := []map[string]any{root}
	for _, k := range []string{"customData", "custom_data"} {
		if m, ok := root[k].(map[string]any); ok {
			scopes = append(scopes, m)
		}
	}
	if m, ok := root["contact"].(map[string]any); ok {
		scopes = append(scopes, m)
	}
	pick := func(keys ...string) string {
		for _, m := range scopes {
			for _, k := range keys {
				if v, ok := m[k].(string); ok && strings.TrimSpace(v) != "" {
					return strings.TrimSpace(v)
				}
			}
		}
		return ""
	}
	p := InboundPayload{
		Email:      pick("email", "Email"),
		FirstName:  pick("first_name", "firstName"),
		LastName:   pick("last_name", "lastName"),
		Company:    pick("company", "company_name", "companyName"),
		Phone:      pick("phone"),
		CampaignID: pick("campaign_id", "campaignId", "sendwell_campaign_id"),
		Secret:     pick("secret", "sendwell_secret"),
	}
	if p.FirstName == "" && p.LastName == "" {
		if full := pick("full_name", "name"); full != "" {
			first, last, _ := strings.Cut(full, " ")
			p.FirstName, p.LastName = first, strings.TrimSpace(last)
		}
	}
	return p, nil
}

// SecretMatches compares a presented secret with the stored digest in constant time.
func SecretMatches(presented, digest string) bool {
	if presented == "" || digest == "" {
		return false
	}
	got := repository.InboundSecretDigest(presented)
	return subtle.ConstantTimeCompare([]byte(got), []byte(digest)) == 1
}

func cleanEmail(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	addr, err := mail.ParseAddress(raw)
	if err != nil || addr.Name != "" || !strings.EqualFold(addr.Address, raw) || len(raw) > 254 {
		return "", false
	}
	return strings.ToLower(addr.Address), true
}

func clip(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

// Inbound enrols the webhook's contact in a campaign of the workspace the hook belongs to.
// A suppressed address is reported and never enrolled.
func (s *Service) Inbound(ctx context.Context, hookID uuid.UUID, secret string, in InboundPayload) (*models.GHLInboundResult, *errx.Error) {
	row, err := s.repo.GetSettingsByHook(ctx, hookID)
	if err != nil {
		log.Error().Err(err).Msg("ghl: load inbound hook")
		return nil, errx.New(errx.Internal, "failed to load the webhook")
	}
	if secret == "" {
		secret = in.Secret
	}
	digest := ""
	if row != nil {
		digest = row.InboundDigest
	}
	if !SecretMatches(secret, digest) {
		return nil, ErrInboundUnauthorized
	}
	if !row.InboundEnabled {
		return nil, errInboundOff
	}
	if s.contacts == nil {
		return nil, errInboundUnavailable
	}
	email, ok := cleanEmail(in.Email)
	if !ok {
		return nil, errInboundEmail
	}
	orgID := row.OrganizationID
	campaignID := row.DefaultCampaignID
	if in.CampaignID != "" {
		id, err := uuid.Parse(in.CampaignID)
		if err != nil {
			return nil, errInboundCampaign
		}
		owned, err := s.repo.CampaignInOrganization(ctx, orgID, id)
		if err != nil {
			return nil, errx.New(errx.Internal, "failed to check the campaign")
		}
		if !owned {
			return nil, errInboundCampaign
		}
		campaignID = &id
	}
	if campaignID == nil {
		return nil, errInboundCampaign
	}
	suppressed, err := s.repo.Suppressed(ctx, orgID, email)
	if err != nil {
		log.Error().Err(err).Str("org_id", orgID.String()).Msg("ghl: suppression check")
		return nil, errx.New(errx.Internal, "failed to check suppression")
	}
	if suppressed {
		return &models.GHLInboundResult{Status: models.GHLInboundSuppressed}, nil
	}
	actor, err := s.repo.ActingUser(ctx, orgID, row.UpdatedByUserID)
	if err != nil || actor == uuid.Nil {
		log.Error().Err(err).Str("org_id", orgID.String()).Msg("ghl: resolve acting user")
		return nil, errx.New(errx.Internal, "failed to enrol the contact")
	}
	contact, err := s.contacts.UpsertContact(ctx, orgID, actor, models.AddContact{
		Email: email, FirstName: clip(in.FirstName, 100), LastName: clip(in.LastName, 100),
		Company: clip(in.Company, 200), Phone: clip(in.Phone, 40),
		Source: models.ContactSourceCRMSync, SourceDetail: string(models.IntegrationGoHighLevel),
	})
	if err != nil {
		return nil, writeError(err, orgID, "upsert contact")
	}
	if err := s.contacts.AddToCampaign(ctx, orgID, actor, contact.ID, *campaignID); err != nil {
		return nil, writeError(err, orgID, "add to campaign")
	}
	id := contact.ID
	return &models.GHLInboundResult{Status: models.GHLInboundEnrolled, ContactID: &id, CampaignID: campaignID}, nil
}

// writeError keeps a refusal the contact service meant for the caller and hides anything else.
func writeError(err error, orgID uuid.UUID, step string) *errx.Error {
	var xe *errx.Error
	if errors.As(err, &xe) && xe.Code < errx.Internal {
		return xe
	}
	log.Error().Err(err).Str("org_id", orgID.String()).Msg("ghl: inbound " + step)
	return errx.New(errx.Internal, "failed to enrol the contact")
}
