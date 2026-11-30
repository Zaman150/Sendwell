-- Sendwell: lead searches that need no location. A search may name a country
-- instead of an area, and three sources search without one: a company
-- directory loaded on this instance (from an open dataset), GLEIF and Wikidata.
ALTER TABLE lead_searches
    ADD COLUMN country text NOT NULL DEFAULT '';

ALTER TABLE lead_searches DROP CONSTRAINT IF EXISTS lead_searches_provider_check;
ALTER TABLE lead_searches ADD CONSTRAINT lead_searches_provider_check
    CHECK (provider IN ('osm', 'google_places', 'foursquare', 'outscraper', 'gmaps_sidecar', 'searxng', 'jobs',
        'directory', 'gleif', 'wikidata')) NOT VALID;
ALTER TABLE leads DROP CONSTRAINT IF EXISTS leads_provider_check;
ALTER TABLE leads ADD CONSTRAINT leads_provider_check
    CHECK (provider IN ('osm', 'google_places', 'foursquare', 'outscraper', 'gmaps_sidecar', 'searxng', 'jobs',
        'directory', 'gleif', 'wikidata')) NOT VALID;

-- Instance reference data, not workspace data: one row per company in an
-- imported open dataset, read by every workspace's company search.
CREATE TABLE company_directory (
    source       text NOT NULL,
    source_id    text NOT NULL,
    name         text NOT NULL,
    domain       text NOT NULL DEFAULT '',
    industry     text NOT NULL DEFAULT '',
    size_min     integer,
    size_max     integer,
    founded      integer,
    locality     text NOT NULL DEFAULT '',
    region       text NOT NULL DEFAULT '',
    country      text NOT NULL DEFAULT '',
    country_code text NOT NULL DEFAULT '',
    linkedin_url text NOT NULL DEFAULT '',
    search       tsvector GENERATED ALWAYS AS (to_tsvector('simple', name || ' ' || industry)) STORED,
    imported_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (source, source_id)
);
CREATE INDEX idx_company_directory_search ON company_directory USING gin (search);
CREATE INDEX idx_company_directory_country ON company_directory (country_code, size_max);
CREATE INDEX idx_company_directory_industry ON company_directory (industry);
