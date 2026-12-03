DROP INDEX IF EXISTS idx_lead_searches_refresh_due;
ALTER TABLE lead_searches DROP COLUMN IF EXISTS next_refresh_at, DROP COLUMN IF EXISTS refresh_interval;
