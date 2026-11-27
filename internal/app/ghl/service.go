// Package ghl syncs a workspace with HighLevel (GoHighLevel): interested replies become
// HighLevel contacts and opportunities, and a HighLevel workflow webhook enrols contacts in a campaign.
package ghl

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/rs/zerolog/log"

	"github.com/warmbly/warmbly/internal/app/cipher"
	"github.com/warmbly/warmbly/internal/errx"
	"github.com/warmbly/warmbly/internal/models"
	"github.com/warmbly/warmbly/internal/repository"
)

// Sealer encrypts workspace secrets with the organization's DEK.
type Sealer interface {
	Seal(ctx context.Context, orgID uuid.UUID, plain string) (string, error)
	Open(ctx context.Context, orgID uuid.UUID, sealed string) (string, error)
}

type cipherSealer struct{ svc cipher.CipherService }

// CipherSealer seals through the per-organization DEK.
func CipherSealer(svc cipher.CipherService) Sealer { return cipherSealer{svc: svc} }

func (c cipherSealer) Seal(ctx context.Context, orgID uuid.UUID, plain string) (string, error) {
	ci, err := c.svc.Cipher(ctx, orgID)
	if err != nil {
		return "", err
	}
	return ci.Encrypt(ctx, plain)
}

func (c cipherSealer) Open(ctx context.Context, orgID uuid.UUID, sealed string) (string, error) {
	ci, err := c.svc.Cipher(ctx, orgID)
	if err != nil {
		return "", err
	}
	return ci.Decrypt(ctx, sealed)
}

// API is the slice of the HighLevel client the service uses.
type API interface {
	UpsertContact(ctx context.Context, ts TokenSource, in ContactInput) (string, bool, error)
	AddTags(ctx context.Context, ts TokenSource, locationID, contactID string, tags []string) error
	ListPipelines(ctx context.Context, ts TokenSource, locationID string) ([]models.GHLPipeline, error)
	CreateOpportunity(ctx context.Context, ts TokenSource, in OpportunityInput) (string, error)
}

// ContactWriter writes contacts and enrolments through the contact service; nativeactions.Adapter satisfies it.
type ContactWriter interface {
	UpsertContact(ctx context.Context, orgID, actorID uuid.UUID, in models.AddContact) (*models.Contact, error)
	AddToCampaign(ctx context.Context, orgID, actorID, contactID, campaignID uuid.UUID) error
}

// Deps are the Service's collaborators. Contacts may be nil where inbound enrolment is not served.
type Deps struct {
	Repo     repository.GHLRepository
	Sealer   Sealer
	API      API
	Contacts ContactWriter
	// PublicURL is the backend's public origin, for the inbound webhook URL.
	PublicURL string
}

// Service is the HighLevel sync.
type Service struct {
	repo      repository.GHLRepository
	sealer    Sealer
	api       API
	contacts  ContactWriter
	publicURL string
	now       func() time.Time
	// spawn runs a push off the caller's goroutine; tests run it inline.
	spawn func(func())
	slots chan struct{}
}

// New builds the service.
func New(d Deps) *Service {
	return &Service{
		repo: d.Repo, sealer: d.Sealer, api: d.API, contacts: d.Contacts,
		publicURL: strings.TrimRight(d.PublicURL, "/"), now: time.Now,
		spawn: func(f func()) { go f() }, slots: make(chan struct{}, 8),
	}
}

var (
	idPattern     = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
	intentPattern = regexp.MustCompile(`^[a-z][a-z_]{0,39}$`)

	errNotConnected = errx.NewWithIdentifier(errx.Unprocessable, "ghl_not_connected", "Add a HighLevel location id and Private Integration token first.")
	errIncomplete   = errx.NewWithIdentifier(errx.Unprocessable, "ghl_incomplete", "Choose a location, token, pipeline, stage and at least one reply intent before turning the sync on.")
	errBadToken     = errx.NewWithIdentifier(errx.Unprocessable, "ghl_unauthorized", "HighLevel refused the token. Use a Private Integration token for this location with the contacts and opportunities scopes.")
	errUnreachable  = errx.NewWithIdentifier(errx.Unprocessable, "ghl_unreachable", "HighLevel could not be reached. Try again in a minute.")
	errRateLimited  = errx.NewWithIdentifier(errx.TooManyRequests, "ghl_rate_limited", "HighLevel is rate limiting this location. Try again in a minute.")
	errCampaign     = errx.NewWithIdentifier(errx.Unprocessable, "ghl_campaign_not_found", "That campaign is not in this workspace.")
)

const (
	maxTags    = 20
	maxTagLen  = 64
	maxIntents = 20
)

// InboundPath is where HighLevel workflows post; the hook id follows it.
const InboundPath = "/api/v1/integrations/inbound/gohighlevel/"

func defaults(orgID uuid.UUID) *models.GHLSettings {
	return &models.GHLSettings{
		OrganizationID: orgID, AuthType: models.GHLAuthPrivateToken,
		Tags:              slices.Clone(models.GHLDefaultTags),
		InterestedIntents: slices.Clone(models.GHLDefaultInterestedIntents),
	}
}

func (s *Service) load(ctx context.Context, orgID uuid.UUID) (*models.GHLSettings, *errx.Error) {
	row, err := s.repo.GetSettings(ctx, orgID)
	if err != nil {
		log.Error().Err(err).Str("org_id", orgID.String()).Msg("ghl: load settings")
		return nil, errx.New(errx.Internal, "failed to load HighLevel settings")
	}
	return row, nil
}

// Settings returns the workspace's settings, or the defaults when it has none.
func (s *Service) Settings(ctx context.Context, orgID uuid.UUID) (*models.GHLSettingsView, *errx.Error) {
	row, xerr := s.load(ctx, orgID)
	if xerr != nil {
		return nil, xerr
	}
	if row == nil {
		return s.view(ctx, defaults(orgID), false), nil
	}
	return s.view(ctx, row, true), nil
}

func (s *Service) view(ctx context.Context, row *models.GHLSettings, stored bool) *models.GHLSettingsView {
	v := &models.GHLSettingsView{
		LocationID: row.LocationID, AuthType: string(row.AuthType), HasToken: row.TokenSealed != "",
		PipelineID: row.PipelineID, PipelineStageID: row.PipelineStageID,
		Tags: nonNil(row.Tags), InterestedIntents: nonNil(row.InterestedIntents),
		Enabled: row.Enabled, InboundEnabled: row.InboundEnabled, DefaultCampaignID: row.DefaultCampaignID,
		LastError: row.LastError, LastPushedAt: row.LastPushedAt,
	}
	if !stored {
		return v
	}
	v.UpdatedAt = &row.UpdatedAt
	if row.TokenSealed != "" {
		if tok, err := s.sealer.Open(ctx, row.OrganizationID, row.TokenSealed); err == nil {
			v.TokenHint = tokenHint(tok)
		}
	}
	if row.InboundSealed != "" {
		if secret, err := s.sealer.Open(ctx, row.OrganizationID, row.InboundSealed); err == nil {
			v.InboundSecret = secret
		} else {
			log.Warn().Err(err).Str("org_id", row.OrganizationID.String()).Msg("ghl: open inbound secret")
		}
		v.InboundURL = s.publicURL + InboundPath + row.InboundHookID.String()
	}
	return v
}

func nonNil(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}

func tokenHint(tok string) string {
	if len(tok) <= 4 {
		return ""
	}
	return "..." + tok[len(tok)-4:]
}

// Update applies in to the workspace's settings; a first save mints the inbound secret.
func (s *Service) Update(ctx context.Context, orgID, userID uuid.UUID, in *models.GHLSettingsInput) (*models.GHLSettingsView, *errx.Error) {
	if in == nil {
		return nil, errx.New(errx.BadRequest, "invalid request body")
	}
	row, xerr := s.load(ctx, orgID)
	if xerr != nil {
		return nil, xerr
	}
	if row == nil {
		row = defaults(orgID)
	}
	if xerr := s.apply(ctx, row, in); xerr != nil {
		return nil, xerr
	}
	if row.InboundSealed == "" || in.RotateInboundSecret {
		secret, err := newSecret()
		if err != nil {
			return nil, errx.New(errx.Internal, "failed to create the inbound secret")
		}
		sealed, err := s.sealer.Seal(ctx, orgID, secret)
		if err != nil {
			log.Error().Err(err).Str("org_id", orgID.String()).Msg("ghl: seal inbound secret")
			return nil, errx.New(errx.Internal, "failed to store HighLevel settings")
		}
		row.InboundSealed, row.InboundDigest = sealed, repository.InboundSecretDigest(secret)
	}
	row.UpdatedByUserID = &userID
	if err := s.repo.SaveSettings(ctx, row); err != nil {
		log.Error().Err(err).Str("org_id", orgID.String()).Msg("ghl: save settings")
		return nil, errx.New(errx.Internal, "failed to store HighLevel settings")
	}
	return s.view(ctx, row, true), nil
}

func (s *Service) apply(ctx context.Context, row *models.GHLSettings, in *models.GHLSettingsInput) *errx.Error {
	if in.LocationID != nil {
		v := strings.TrimSpace(*in.LocationID)
		if v != "" && !idPattern.MatchString(v) {
			return errx.New(errx.BadRequest, "location_id is not a HighLevel location id")
		}
		row.LocationID = v
	}
	if in.Token != nil {
		tok := strings.TrimSpace(*in.Token)
		switch {
		case tok == "":
			row.TokenSealed = ""
		case len(tok) < 8 || len(tok) > 4096 || strings.ContainsAny(tok, " \t\r\n"):
			return errx.New(errx.BadRequest, "token is not a HighLevel Private Integration token")
		default:
			sealed, err := s.sealer.Seal(ctx, row.OrganizationID, tok)
			if err != nil {
				log.Error().Err(err).Str("org_id", row.OrganizationID.String()).Msg("ghl: seal token")
				return errx.New(errx.Internal, "failed to store HighLevel settings")
			}
			row.TokenSealed = sealed
			row.AuthType = models.GHLAuthPrivateToken
		}
	}
	for _, f := range []struct {
		in  *string
		out *string
		key string
	}{{in.PipelineID, &row.PipelineID, "pipeline_id"}, {in.PipelineStageID, &row.PipelineStageID, "pipeline_stage_id"}} {
		if f.in == nil {
			continue
		}
		v := strings.TrimSpace(*f.in)
		if v != "" && !idPattern.MatchString(v) {
			return errx.New(errx.BadRequest, f.key+" is not a HighLevel id")
		}
		*f.out = v
	}
	if in.Tags != nil {
		tags, xerr := normalizeTags(in.Tags)
		if xerr != nil {
			return xerr
		}
		row.Tags = tags
	}
	if in.InterestedIntents != nil {
		intents, xerr := normalizeIntents(in.InterestedIntents)
		if xerr != nil {
			return xerr
		}
		row.InterestedIntents = intents
	}
	if in.ClearCampaign {
		row.DefaultCampaignID = nil
	} else if in.DefaultCampaignID != nil {
		ok, err := s.repo.CampaignInOrganization(ctx, row.OrganizationID, *in.DefaultCampaignID)
		if err != nil {
			return errx.New(errx.Internal, "failed to check the campaign")
		}
		if !ok {
			return errCampaign
		}
		id := *in.DefaultCampaignID
		row.DefaultCampaignID = &id
	}
	if in.Enabled != nil {
		row.Enabled = *in.Enabled
	}
	if in.InboundEnabled != nil {
		row.InboundEnabled = *in.InboundEnabled
	}
	if row.Enabled && !pushReady(row) {
		return errIncomplete
	}
	return nil
}

// pushReady reports whether the settings name everything a push needs.
func pushReady(row *models.GHLSettings) bool {
	return row.LocationID != "" && row.TokenSealed != "" && row.PipelineID != "" && row.PipelineStageID != "" &&
		len(row.InterestedIntents) > 0
}

func normalizeTags(in []string) ([]string, *errx.Error) {
	out := []string{}
	for _, t := range in {
		t = strings.ToLower(strings.TrimSpace(t))
		if t == "" || slices.Contains(out, t) {
			continue
		}
		if len(t) > maxTagLen {
			return nil, errx.New(errx.BadRequest, "a tag is longer than 64 characters")
		}
		out = append(out, t)
	}
	if len(out) > maxTags {
		return nil, errx.New(errx.BadRequest, "at most 20 tags")
	}
	return out, nil
}

func normalizeIntents(in []string) ([]string, *errx.Error) {
	out := []string{}
	for _, t := range in {
		t = strings.ToLower(strings.TrimSpace(t))
		if t == "" || slices.Contains(out, t) {
			continue
		}
		if !intentPattern.MatchString(t) {
			return nil, errx.New(errx.BadRequest, "interested_intents holds a value that is not an intent")
		}
		out = append(out, t)
	}
	if len(out) > maxIntents {
		return nil, errx.New(errx.BadRequest, "at most 20 intents")
	}
	return out, nil
}

func newSecret() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// credentials resolves the location and token to call with, preferring the ones given.
func (s *Service) credentials(ctx context.Context, orgID uuid.UUID, row *models.GHLSettings, locationID, token string) (string, TokenSource, *errx.Error) {
	locationID, token = strings.TrimSpace(locationID), strings.TrimSpace(token)
	if row != nil {
		if locationID == "" {
			locationID = row.LocationID
		}
		if token == "" && row.TokenSealed != "" {
			plain, err := s.sealer.Open(ctx, orgID, row.TokenSealed)
			if err != nil {
				log.Error().Err(err).Str("org_id", orgID.String()).Msg("ghl: open token")
				return "", nil, errx.New(errx.Internal, "failed to read the HighLevel token")
			}
			token = plain
		}
	}
	if locationID == "" || token == "" {
		return "", nil, errNotConnected
	}
	if !idPattern.MatchString(locationID) {
		return "", nil, errx.New(errx.BadRequest, "location_id is not a HighLevel location id")
	}
	return locationID, StaticToken(token), nil
}

// Test lists the pipelines with the given or stored credentials, proving the token reads the location.
func (s *Service) Test(ctx context.Context, orgID uuid.UUID, in *models.GHLTestInput) ([]models.GHLPipeline, *errx.Error) {
	row, xerr := s.load(ctx, orgID)
	if xerr != nil {
		return nil, xerr
	}
	if in == nil {
		in = &models.GHLTestInput{}
	}
	loc, ts, xerr := s.credentials(ctx, orgID, row, in.LocationID, in.Token)
	if xerr != nil {
		return nil, xerr
	}
	out, err := s.api.ListPipelines(ctx, ts, loc)
	if err != nil {
		return nil, publicAPIError(err)
	}
	return out, nil
}

// Pipelines lists the pipelines of the stored location.
func (s *Service) Pipelines(ctx context.Context, orgID uuid.UUID) ([]models.GHLPipeline, *errx.Error) {
	return s.Test(ctx, orgID, nil)
}

// Pushes lists the most recent pushes.
func (s *Service) Pushes(ctx context.Context, orgID uuid.UUID, limit int) ([]models.GHLPush, *errx.Error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	out, err := s.repo.ListPushes(ctx, orgID, limit)
	if err != nil {
		return nil, errx.New(errx.Internal, "failed to list HighLevel pushes")
	}
	return out, nil
}

// publicAPIError turns a client error into one the dashboard can show.
func publicAPIError(err error) *errx.Error {
	var api *APIError
	var rl *RateLimitError
	switch {
	case errors.As(err, &rl):
		return errRateLimited
	case errors.As(err, &api) && (api.Status == http.StatusUnauthorized || api.Status == http.StatusForbidden):
		return errBadToken
	case errors.As(err, &api) && api.Status < 500:
		return errx.NewWithIdentifier(errx.Unprocessable, "ghl_rejected", "HighLevel refused the request: "+api.Message)
	default:
		return errUnreachable
	}
}
