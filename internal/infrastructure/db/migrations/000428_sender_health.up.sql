-- Sendwell: an hourly snapshot of each mailbox's sender health (its 7-day
-- inbox rate at the major providers), kept 8 days, so a drop can be noticed
-- and alerted once.
CREATE TABLE sender_health_history (
    email_account_id uuid NOT NULL REFERENCES email_accounts (id) ON DELETE CASCADE,
    organization_id  uuid NOT NULL REFERENCES organizations (id) ON DELETE CASCADE,
    measured_at      timestamptz NOT NULL,
    score            smallint CHECK (score BETWEEN 0 AND 100),
    sample           integer NOT NULL DEFAULT 0,
    PRIMARY KEY (email_account_id, measured_at)
);
CREATE INDEX idx_sender_health_history_org ON sender_health_history (organization_id, measured_at);

-- The latest score, and whether a drop alert may fire (re-armed at 70 or more).
CREATE TABLE sender_health (
    email_account_id uuid PRIMARY KEY REFERENCES email_accounts (id) ON DELETE CASCADE,
    organization_id  uuid NOT NULL REFERENCES organizations (id) ON DELETE CASCADE,
    score            smallint CHECK (score BETWEEN 0 AND 100),
    sample           integer NOT NULL DEFAULT 0,
    measured_at      timestamptz NOT NULL,
    alert_armed      boolean NOT NULL DEFAULT true,
    alerted_at       timestamptz
);
