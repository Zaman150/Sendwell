-- A saved search can re-run on a schedule; next_refresh_at is when it is next due.
ALTER TABLE lead_searches
    ADD COLUMN IF NOT EXISTS refresh_interval text NOT NULL DEFAULT ''
        CHECK (refresh_interval IN ('', 'daily', 'weekly', 'monthly')),
    ADD COLUMN IF NOT EXISTS next_refresh_at timestamptz;
CREATE INDEX IF NOT EXISTS idx_lead_searches_refresh_due ON lead_searches (next_refresh_at)
    WHERE refresh_interval <> '';
