-- Sendwell: the privacy policy the data-source line links to, and whether the
-- workspace targets EU recipients (opt-out link by default, List-Unsubscribe kept on).
ALTER TABLE organization_compliance
    ADD COLUMN privacy_policy_url text NOT NULL DEFAULT '',
    ADD COLUMN eu_targeting boolean NOT NULL DEFAULT true;
