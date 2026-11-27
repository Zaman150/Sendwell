package models

import (
	"time"

	"github.com/google/uuid"
)

// IntegrationGoHighLevel names HighLevel (GoHighLevel) wherever a provider string is recorded.
const IntegrationGoHighLevel IntegrationProvider = "gohighlevel"

// GHLAuthType is how a workspace authenticates to HighLevel.
type GHLAuthType string

const (
	// GHLAuthPrivateToken is a location-level Private Integration Token.
	GHLAuthPrivateToken GHLAuthType = "private_token"
	// GHLAuthOAuth is reserved for a Marketplace app install; not issued yet.
	GHLAuthOAuth GHLAuthType = "oauth"
)

// GHLDefaultTags are added to every contact pushed to HighLevel unless the workspace says otherwise.
var GHLDefaultTags = []string{"sendwell", "interested"}

// GHLDefaultInterestedIntents are the reply intents that count as interested by default.
var GHLDefaultInterestedIntents = []string{"agreed", "wants_info", "wants_pricing", "scheduling"}

// GHLSettings is one workspace's HighLevel sync configuration, as stored.
type GHLSettings struct {
	OrganizationID    uuid.UUID
	LocationID        string
	AuthType          GHLAuthType
	TokenSealed       string
	PipelineID        string
	PipelineStageID   string
	Tags              []string
	InterestedIntents []string
	Enabled           bool
	InboundEnabled    bool
	InboundHookID     uuid.UUID
	InboundSealed     string
	InboundDigest     string
	DefaultCampaignID *uuid.UUID
	UpdatedByUserID   *uuid.UUID
	LastError         string
	LastPushedAt      *time.Time
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

// GHLSettingsView is what the dashboard sees; the token never leaves the server.
type GHLSettingsView struct {
	LocationID        string     `json:"location_id"`
	AuthType          string     `json:"auth_type"`
	HasToken          bool       `json:"has_token"`
	TokenHint         string     `json:"token_hint"`
	PipelineID        string     `json:"pipeline_id"`
	PipelineStageID   string     `json:"pipeline_stage_id"`
	Tags              []string   `json:"tags"`
	InterestedIntents []string   `json:"interested_intents"`
	Enabled           bool       `json:"enabled"`
	InboundEnabled    bool       `json:"inbound_enabled"`
	InboundURL        string     `json:"inbound_url"`
	InboundSecret     string     `json:"inbound_secret"`
	DefaultCampaignID *uuid.UUID `json:"default_campaign_id,omitempty"`
	LastError         string     `json:"last_error"`
	LastPushedAt      *time.Time `json:"last_pushed_at,omitempty"`
	UpdatedAt         *time.Time `json:"updated_at,omitempty"`
}

// GHLSettingsInput changes settings; nil fields are left as they are.
type GHLSettingsInput struct {
	LocationID          *string    `json:"location_id"`
	Token               *string    `json:"token"`
	PipelineID          *string    `json:"pipeline_id"`
	PipelineStageID     *string    `json:"pipeline_stage_id"`
	Tags                []string   `json:"tags"`
	InterestedIntents   []string   `json:"interested_intents"`
	Enabled             *bool      `json:"enabled"`
	InboundEnabled      *bool      `json:"inbound_enabled"`
	DefaultCampaignID   *uuid.UUID `json:"default_campaign_id"`
	ClearCampaign       bool       `json:"clear_campaign"`
	RotateInboundSecret bool       `json:"rotate_inbound_secret"`
}

// GHLTestInput tests a location and token before saving; empty fields use the stored ones.
type GHLTestInput struct {
	LocationID string `json:"location_id"`
	Token      string `json:"token"`
}

// GHLPipeline is a HighLevel opportunity pipeline and its stages.
type GHLPipeline struct {
	ID     string     `json:"id"`
	Name   string     `json:"name"`
	Stages []GHLStage `json:"stages"`
}

// GHLStage is one stage of a HighLevel pipeline.
type GHLStage struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Position int    `json:"position"`
}

// GHLPushStatus is where one interested reply's push to HighLevel stands.
type GHLPushStatus string

const (
	GHLPushPending GHLPushStatus = "pending"
	GHLPushPushed  GHLPushStatus = "pushed"
	GHLPushFailed  GHLPushStatus = "failed"
	GHLPushSkipped GHLPushStatus = "skipped"
)

// GHLPush records one contact and campaign pushed to HighLevel; there is at most one per pair.
type GHLPush struct {
	ID               uuid.UUID     `json:"id"`
	OrganizationID   uuid.UUID     `json:"organization_id"`
	ContactEmail     string        `json:"contact_email"`
	CampaignKey      string        `json:"-"`
	CampaignID       *uuid.UUID    `json:"campaign_id,omitempty"`
	ContactID        *uuid.UUID    `json:"contact_id,omitempty"`
	Intent           string        `json:"intent"`
	Status           GHLPushStatus `json:"status"`
	Attempts         int           `json:"attempts"`
	GHLContactID     string        `json:"ghl_contact_id"`
	GHLOpportunityID string        `json:"ghl_opportunity_id"`
	LastError        string        `json:"last_error"`
	NextAttemptAt    time.Time     `json:"next_attempt_at"`
	PushedAt         *time.Time    `json:"pushed_at,omitempty"`
	CreatedAt        time.Time     `json:"created_at"`
	UpdatedAt        time.Time     `json:"updated_at"`
}

// GHLInboundResult answers a HighLevel workflow webhook.
type GHLInboundResult struct {
	Status     string     `json:"status"`
	ContactID  *uuid.UUID `json:"contact_id,omitempty"`
	CampaignID *uuid.UUID `json:"campaign_id,omitempty"`
}

const (
	GHLInboundEnrolled   = "enrolled"
	GHLInboundSuppressed = "suppressed"
)
