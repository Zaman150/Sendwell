-- Sendwell: HighLevel (GoHighLevel) two-way sync. Interested replies become
-- HighLevel contacts and opportunities; a HighLevel workflow webhook enrols
-- contacts into a campaign.
CREATE TABLE ghl_settings (
    organization_id          uuid PRIMARY KEY REFERENCES organizations (id) ON DELETE CASCADE,
    location_id              text NOT NULL DEFAULT '',
    auth_type                text NOT NULL DEFAULT 'private_token' CHECK (auth_type IN ('private_token', 'oauth')),
    -- Sealed with the organization DEK.
    token_encrypted          text,
    pipeline_id              text NOT NULL DEFAULT '',
    pipeline_stage_id        text NOT NULL DEFAULT '',
    tags                     text[] NOT NULL DEFAULT ARRAY['sendwell', 'interested'],
    interested_intents       text[] NOT NULL DEFAULT ARRAY['agreed', 'wants_info', 'wants_pricing', 'scheduling'],
    enabled                  boolean NOT NULL DEFAULT false,
    inbound_enabled          boolean NOT NULL DEFAULT false,
    inbound_hook_id          uuid NOT NULL DEFAULT gen_random_uuid() UNIQUE,
    -- Sealed with the organization DEK; an inbound request is compared against the digest.
    inbound_secret_encrypted text,
    inbound_secret_digest    text,
    default_campaign_id      uuid REFERENCES campaigns (id) ON DELETE SET NULL,
    updated_by_user_id       uuid REFERENCES users (id) ON DELETE SET NULL,
    last_error               text NOT NULL DEFAULT '',
    last_pushed_at           timestamptz,
    created_at               timestamptz NOT NULL DEFAULT now(),
    updated_at               timestamptz NOT NULL DEFAULT now()
);

-- One row per contact and campaign pushed, so a second interested reply never opens a second opportunity.
CREATE TABLE ghl_pushes (
    id                 uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id    uuid NOT NULL REFERENCES organizations (id) ON DELETE CASCADE,
    contact_email      text NOT NULL,
    -- The campaign id as text, '' for none; the dedupe key outlives a deleted campaign.
    campaign_key       text NOT NULL DEFAULT '',
    campaign_id        uuid REFERENCES campaigns (id) ON DELETE SET NULL,
    contact_id         uuid REFERENCES contacts (id) ON DELETE SET NULL,
    intent             text NOT NULL DEFAULT '',
    status             text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'pushed', 'failed', 'skipped')),
    attempts           integer NOT NULL DEFAULT 0,
    ghl_contact_id     text NOT NULL DEFAULT '',
    ghl_opportunity_id text NOT NULL DEFAULT '',
    last_error         text NOT NULL DEFAULT '',
    next_attempt_at    timestamptz NOT NULL DEFAULT now(),
    claimed_until      timestamptz,
    pushed_at          timestamptz,
    created_at         timestamptz NOT NULL DEFAULT now(),
    updated_at         timestamptz NOT NULL DEFAULT now(),
    UNIQUE (organization_id, contact_email, campaign_key)
);

CREATE INDEX idx_ghl_pushes_org ON ghl_pushes (organization_id, created_at DESC);
CREATE INDEX idx_ghl_pushes_due ON ghl_pushes (next_attempt_at) WHERE status = 'pending';
