-- Sendwell: hiring companies from job boards, through a JobSpy container.
-- NOT VALID: every existing row passes.
ALTER TABLE lead_searches DROP CONSTRAINT IF EXISTS lead_searches_provider_check;
ALTER TABLE lead_searches ADD CONSTRAINT lead_searches_provider_check
    CHECK (provider IN ('osm', 'google_places', 'foursquare', 'outscraper', 'gmaps_sidecar', 'searxng', 'jobs')) NOT VALID;
ALTER TABLE leads DROP CONSTRAINT IF EXISTS leads_provider_check;
ALTER TABLE leads ADD CONSTRAINT leads_provider_check
    CHECK (provider IN ('osm', 'google_places', 'foursquare', 'outscraper', 'gmaps_sidecar', 'searxng', 'jobs')) NOT VALID;
