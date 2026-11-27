-- Sendwell Approval Outbox: per workspace, whether new campaigns start in
-- approval mode (every lead's emails wait for a member) and a switch that
-- pauses all campaign sending; per instance, the same pause.
CREATE TABLE workspace_outreach_controls (
    organization_id  uuid PRIMARY KEY REFERENCES organizations (id) ON DELETE CASCADE,
    approval_default boolean NOT NULL DEFAULT true,
    paused_at        timestamptz,
    paused_reason    text NOT NULL DEFAULT '',
    paused_by        uuid REFERENCES users (id) ON DELETE SET NULL,
    updated_at       timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE sendwell_instance_controls (
    id            boolean PRIMARY KEY DEFAULT true CHECK (id),
    paused_at     timestamptz,
    paused_reason text NOT NULL DEFAULT '',
    paused_by     uuid REFERENCES users (id) ON DELETE SET NULL,
    updated_at    timestamptz NOT NULL DEFAULT now()
);

-- New campaigns start in approval mode unless the workspace turned that off.
-- A trigger, so every path that creates a campaign (dashboard, API, AI,
-- duplicate) behaves the same; an org transfer import keeps each campaign as it was.
CREATE FUNCTION sendwell_campaign_approval_default() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF COALESCE(current_setting('warmbly.org_import', true), '') = 'on' THEN
        RETURN NEW;
    END IF;
    IF COALESCE((SELECT w.approval_default FROM workspace_outreach_controls w WHERE w.organization_id = NEW.organization_id), true) THEN
        NEW.review_leads := true;
    END IF;
    RETURN NEW;
END;
$$;

CREATE TRIGGER sendwell_campaign_approval_default
    BEFORE INSERT ON campaigns
    FOR EACH ROW EXECUTE FUNCTION sendwell_campaign_approval_default();
