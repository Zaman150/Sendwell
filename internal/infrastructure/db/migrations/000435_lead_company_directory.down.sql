DROP TABLE IF EXISTS company_directory;
ALTER TABLE lead_searches DROP COLUMN IF EXISTS country;
-- Rows from the newer sources would fail the narrower provider check, so the wider one stays.
