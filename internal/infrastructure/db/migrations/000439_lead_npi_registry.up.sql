-- The US NPI registry is a lead source, and the providers it lists at a practice are its people.
ALTER TABLE lead_searches DROP CONSTRAINT IF EXISTS lead_searches_provider_check;
ALTER TABLE lead_searches ADD CONSTRAINT lead_searches_provider_check
    CHECK (provider IN ('osm', 'google_places', 'foursquare', 'outscraper', 'gmaps_sidecar', 'searxng', 'jobs',
        'directory', 'gleif', 'wikidata', 'import', 'npi')) NOT VALID;
ALTER TABLE leads DROP CONSTRAINT IF EXISTS leads_provider_check;
ALTER TABLE leads ADD CONSTRAINT leads_provider_check
    CHECK (provider IN ('osm', 'google_places', 'foursquare', 'outscraper', 'gmaps_sidecar', 'searxng', 'jobs',
        'directory', 'gleif', 'wikidata', 'import', 'npi')) NOT VALID;
ALTER TABLE lead_people DROP CONSTRAINT IF EXISTS lead_people_source_check;
ALTER TABLE lead_people ADD CONSTRAINT lead_people_source_check
    CHECK (source IN ('schema', 'page', 'imprint', 'email', 'linkedin', 'manual', 'registry')) NOT VALID;
