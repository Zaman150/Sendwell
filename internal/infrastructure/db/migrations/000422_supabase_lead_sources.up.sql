-- Supabase lead sync: a workspace's binding to a Supabase table of enriched
-- leads, read on a schedule and imported as contacts.

ALTER TABLE public.contacts DROP CONSTRAINT contacts_source_check;
ALTER TABLE public.contacts
    ADD CONSTRAINT contacts_source_check
    CHECK (source IN ('unknown', 'manual', 'campaign', 'import', 'sheet_sync', 'api', 'ai_assistant', 'form', 'automation', 'crm_sync', 'apollo', 'clay', 'lead_finder', 'supabase_sync')) NOT VALID;

CREATE TABLE supabase_lead_sources (
    id                 uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id    uuid NOT NULL REFERENCES organizations (id) ON DELETE CASCADE,
    created_by_user_id uuid REFERENCES users (id) ON DELETE SET NULL,
    label              text NOT NULL DEFAULT '',
    table_name         text NOT NULL CHECK (table_name ~ '^[A-Za-z_][A-Za-z0-9_]{0,62}$'),
    -- Supabase column names by field, for a table whose columns differ from the defaults.
    columns            jsonb NOT NULL DEFAULT '{}'::jsonb,
    include_catch_all  boolean NOT NULL DEFAULT false,
    include_unknown    boolean NOT NULL DEFAULT false,
    target_campaign_id uuid REFERENCES campaigns (id) ON DELETE SET NULL,
    category_ids       text[] NOT NULL DEFAULT '{}',
    interval_minutes   integer NOT NULL DEFAULT 15 CHECK (interval_minutes BETWEEN 5 AND 1440),
    enabled            boolean NOT NULL DEFAULT true,
    -- The newest scraped_at already read; the next run asks for rows from there on.
    cursor_scraped_at  timestamptz,
    status             text NOT NULL DEFAULT 'idle' CHECK (status IN ('idle', 'running', 'error')),
    running_since      timestamptz,
    next_run_at        timestamptz NOT NULL DEFAULT NOW(),
    last_synced_at     timestamptz,
    last_error         text NOT NULL DEFAULT '',
    last_result        jsonb,
    created_at         timestamptz NOT NULL DEFAULT NOW(),
    updated_at         timestamptz NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_supabase_lead_sources_org ON supabase_lead_sources (organization_id, created_at DESC);
CREATE INDEX idx_supabase_lead_sources_due ON supabase_lead_sources (next_run_at) WHERE enabled;
