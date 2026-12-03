-- Lists a workspace imports itself are leads like any other, under their own provider.
ALTER TABLE lead_searches DROP CONSTRAINT IF EXISTS lead_searches_provider_check;
ALTER TABLE lead_searches ADD CONSTRAINT lead_searches_provider_check
    CHECK (provider IN ('osm', 'google_places', 'foursquare', 'outscraper', 'gmaps_sidecar', 'searxng', 'jobs',
        'directory', 'gleif', 'wikidata', 'import')) NOT VALID;
ALTER TABLE leads DROP CONSTRAINT IF EXISTS leads_provider_check;
ALTER TABLE leads ADD CONSTRAINT leads_provider_check
    CHECK (provider IN ('osm', 'google_places', 'foursquare', 'outscraper', 'gmaps_sidecar', 'searxng', 'jobs',
        'directory', 'gleif', 'wikidata', 'import')) NOT VALID;
