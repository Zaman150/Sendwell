// The lead finder: businesses found on a map, enriched from their websites.

export type LeadProvider =
  | "osm"
  | "google_places"
  | "foursquare"
  | "outscraper"
  | "gmaps_sidecar"
  | "searxng"
  | "jobs"
  | "directory"
  | "gleif"
  | "wikidata"
  // The US NPI registry of healthcare providers.
  | "npi"
  // A list the workspace imported itself; never a search source.
  | "import";
export type LeadStatus = "new" | "saved" | "contacted" | "dismissed";
export type LeadEnrichmentStatus =
  | "none"
  | "queued"
  | "done"
  | "no_website"
  | "failed";
export type LeadSort = "recent" | "score" | "rating" | "reviews" | "name";

export interface LatLng {
  lat: number;
  lng: number;
}

export interface LeadBounds {
  south: number;
  west: number;
  north: number;
  east: number;
}

export type LeadArea =
  | { kind: "bbox"; bounds: LeadBounds }
  | { kind: "circle"; bounds: LeadBounds; center: LatLng; radius_m: number }
  | { kind: "polygon"; bounds: LeadBounds; polygon: LatLng[] };

export interface LeadEmail {
  email: string;
  // "website" when read off the site, "search" when a web search showed it, "facebook" or "instagram" from a business profile,
  // "harvester" from theHarvester's public sources, "job_post" from a job posting, else the provider.
  source:
    | "website"
    | "search"
    | "facebook"
    | "instagram"
    | "harvester"
    | "job_post"
    | (string & {});
  url?: string;
  domain_match: boolean;
  status?: "valid" | "risky" | "invalid" | "unknown" | "suppressed" | "";
  sub_status?: string;
}

export interface LeadSite {
  reachable: boolean;
  final_url?: string;
  https: boolean;
  title?: string;
  description?: string;
  platform?: string;
  signals?: string[];
  phones?: string[];
  pages?: number;
  // How the domain builds a person's address, e.g. "first.last".
  email_pattern?: string;
  // The mail server accepts any address, so a worked-out one cannot be confirmed.
  accepts_all?: boolean;
  // The listing had no website; the finder worked this one out from the name and confirmed it.
  found_website?: boolean;
  // The reader service that fetched the site after it turned a direct visit away; empty when read directly.
  read_via?: LeadReaderService;
  // Why an unread site was not read; empty when it was.
  unread?: LeadSiteUnread;
  error?: string;
  checked_at?: string;
  // Sendwell buying signals: catalog keys a workspace can count, and the facts behind them.
  buying_signals?: string[];
  catalog_size?: number;
  median_price?: number;
  price_min?: number;
  price_max?: number;
  hiring?: boolean;
  // Titles on the public job board the site links to, and which board it is.
  open_roles?: string[];
  job_board?: string;
  // The latest posts from the company's own blog or press feed.
  news?: { title: string; url?: string; date: string }[];
  ads_running?: boolean;
  tech?: string[];
  kvk_number?: string;
  legal_form?: string;
  no_acquisition_url?: string;
  // 0 to 100 against the workspace's ideal customer profile.
  fit_score?: number;
  fit_disqualifier?: string;
  firmographics?: LeadFirmographics;
  // Answers to the workspace's AI columns, by column id.
  ai?: Record<string, { value: string; error?: string; at?: string }>;
  // The main number parsed offline.
  phone_check?: LeadPhoneCheck;
  // Public business profiles, when Meta's APIs are configured.
  facebook?: LeadSocialProfile;
  instagram?: LeadSocialProfile;
  // Where the rating came from.
  rating_source?: "google" | "facebook" | "website" | (string & {});
}

export interface LeadPhoneCheck {
  number: string;
  valid: boolean;
  e164?: string;
  country?: string;
  line_type?:
    | "mobile"
    | "fixed"
    | "fixed_or_mobile"
    | "voip"
    | "toll_free"
    | "premium"
    | "business"
    | "unknown";
}

export interface LeadSocialProfile {
  url?: string;
  name?: string;
  category?: string;
  about?: string;
  email?: string;
  phone?: string;
  website?: string;
  followers?: number;
  posts?: number;
  checked_at?: string;
}

// Where a company fact came from: the KvK, Wikidata, the site, people named on it, or an estimate from head count.
export type FirmoSource =
  | "kvk"
  | "wikidata"
  | "website"
  | "team_page"
  | "estimate"
  | (string & {});

export interface LeadFirmographics {
  employees_min?: number;
  // 0 or missing with a minimum set is an open range ("50+").
  employees_max?: number;
  employees_source?: FirmoSource;
  revenue_min?: number;
  revenue_max?: number;
  revenue_source?: FirmoSource;
  founded?: number;
  founded_source?: FirmoSource;
  company_type?: string;
  company_type_source?: FirmoSource;
  // Against the profile's company filters; missing when none are set.
  icp_match?: "match" | "outside" | "unknown";
  icp_misses?: string[];
  // Filters a match could not confirm because the fact was not found.
  icp_unconfirmed?: string[];
}

export type LeadSiteUnread = "blocked" | "robots" | "unreachable";

export type LeadReaderService =
  | "jina"
  | "crawl4ai"
  | "ddgs"
  | "custom"
  | (string & {});

export type LeadSeniority = "owner" | "executive" | "manager" | "staff";
export type LeadPersonSource =
  | "schema"
  | "page"
  | "imprint"
  | "email"
  | "linkedin"
  | "manual"
  | "registry";
export type LeadPersonEmailSource = "" | "website" | "pattern" | "manual";

export interface LeadPerson {
  id: string;
  lead_id: string;
  name: string;
  first_name: string;
  last_name: string;
  title: string;
  seniority: LeadSeniority;
  email: string;
  email_source: LeadPersonEmailSource;
  // valid, risky, invalid, unknown, guessed (worked out, unconfirmed) or suppressed.
  email_status: string;
  email_confidence: number;
  linkedin_url: string;
  phone: string;
  source: LeadPersonSource;
  source_url: string;
  contact_id: string | null;
  created_at: string;
  updated_at: string;
}

export interface LeadPersonInput {
  name?: string;
  first_name?: string;
  last_name?: string;
  title?: string;
  email?: string;
  linkedin_url?: string;
  phone?: string;
}

export interface Lead {
  id: string;
  provider: LeadProvider;
  external_id: string;
  name: string;
  category: string;
  categories: string[];
  address: string;
  street: string;
  city: string;
  region: string;
  postcode: string;
  country: string;
  latitude: number;
  longitude: number;
  phone: string;
  website: string;
  domain: string;
  email: string;
  emails: LeadEmail[];
  socials: Record<string, string>;
  rating: number | null;
  review_count: number | null;
  price_level: number | null;
  hours: string[];
  business_status: string;
  maps_url: string;
  description: string;
  chain: string;
  site: LeadSite;
  score: number;
  status: LeadStatus;
  enrichment_status: LeadEnrichmentStatus;
  enriched_at: string | null;
  contact_id: string | null;
  tags: string[];
  notes: string;
  people_count: number;
  // Only on a lead read on its own.
  people?: LeadPerson[];
  first_seen_at: string;
  last_seen_at: string;
  created_at: string;
  updated_at: string;
}

export interface LeadPoint {
  id: string;
  name: string;
  category: string;
  latitude: number;
  longitude: number;
  status: LeadStatus;
  score: number;
  has_email: boolean;
  has_website: boolean;
  has_phone: boolean;
  rating: number | null;
  review_count: number | null;
  in_contacts: boolean;
}

export type LeadSearchRefresh = "daily" | "weekly" | "monthly";

// What a saved search's PATCH changes; refresh "off" stops a schedule.
export interface LeadSearchPatch {
  name?: string;
  saved?: boolean;
  refresh?: LeadSearchRefresh | "off";
}

export interface LeadSearch {
  id: string;
  created_by_user_id: string | null;
  name: string;
  provider: LeadProvider;
  query: string;
  category: string;
  location_label: string;
  // ISO code a search without a location was limited to; empty is everywhere.
  country?: string;
  area: LeadArea;
  saved: boolean;
  // Re-runs the saved search on a schedule; "" is never.
  refresh_interval?: LeadSearchRefresh | "";
  next_refresh_at?: string | null;
  result_count: number;
  pages_fetched: number;
  has_more: boolean;
  last_run_at: string;
  created_at: string;
  updated_at: string;
}

export interface LeadFilter {
  search_id?: string;
  q?: string;
  statuses?: LeadStatus[];
  providers?: LeadProvider[];
  category?: string;
  tag?: string;
  has_email?: boolean;
  has_website?: boolean;
  has_phone?: boolean;
  has_socials?: boolean;
  has_people?: boolean;
  in_contacts?: boolean;
  enrichment?: LeadEnrichmentStatus[];
  min_rating?: number;
  min_reviews?: number;
  max_reviews?: number;
  min_score?: number;
  bounds?: LeadBounds;
  exclude_chains?: boolean;
  hide_outside_icp?: boolean;
}

export interface LeadSelection {
  lead_ids?: string[];
  all?: boolean;
  filter?: LeadFilter;
}

export interface LeadPatch {
  status?: LeadStatus;
  notes?: string;
  tags?: string[];
  add_tags?: string[];
  remove_tags?: string[];
}

export interface LeadProviderInfo {
  id: LeadProvider;
  name: string;
  description: string;
  available: boolean;
  key_source: "none" | "workspace" | "instance";
  needs_key: boolean;
  page_size: number;
  max_pages: number;
  /** What one page costs the balance; 0 when free or billed to the workspace's own key. */
  cost_usd: number;
  fields: string[];
  integration?: string;
  // Searches without a place: by words and an optional country.
  location_free?: boolean;
}

export interface LeadCountry {
  code: string;
  name: string;
}

export interface LeadCategory {
  id: string;
  label: string;
  group: string;
  // The US NPI registry lists this kind of business.
  registry?: boolean;
}

export interface LeadExportColumn {
  key: string;
  label: string;
}

export interface LeadFinderConfig {
  providers: LeadProviderInfo[];
  categories: LeadCategory[];
  default_provider: LeadProvider;
  enrich_cost_usd: number;
  person_email_cost_usd: number;
  export_columns: LeadExportColumn[];
  person_columns: LeadExportColumn[];
  default_export_columns: string[];
  // A preset for importing into another sequencer: one row per person (Sendwell).
  sequencer_export_columns?: string[];
  map: { style_light: string; style_dark: string };
  web_reader: LeadWebFallback;
  web_search: LeadWebFallback;
  // What a search without a location can be limited to.
  countries?: LeadCountry[];
}

// One way past a site that turns the finder away.
export interface LeadWebFallback {
  available: boolean;
  // Tried in order: reader or search names, "mcp", "workspace_jina", "instance".
  sources: string[];
  // What one instance search costs the balance; 0 when free.
  cost_usd: number;
}

export interface GeocodeResult {
  label: string;
  detail: string;
  kind: string;
  center: LatLng;
  bounds?: LeadBounds;
}

export interface LeadSearchRequest {
  search_id?: string;
  provider?: LeadProvider;
  query?: string;
  category?: string;
  location_label?: string;
  // Searches without a location: one country, or everywhere when empty.
  country?: string;
  area?: LeadArea;
  save?: boolean;
  name?: string;
  language?: string;
}

export interface LeadSearchResult {
  search: LeadSearch;
  leads: Lead[];
  found: number;
  outside_area: number;
  charged_usd: number;
}

export interface LeadFacet {
  value: string;
  count: number;
}

export interface LeadFacets {
  categories: LeadFacet[];
  tags: LeadFacet[];
  cities: LeadFacet[];
}

export interface LeadPage {
  data: Lead[];
  pagination: { next_cursor: string | null; has_more: boolean; total: number };
}

export interface LeadEnrichRequest extends LeadSelection {
  verify?: boolean;
  people?: boolean;
  // Search the web for a missing site or a blocked site's addresses; on unless false.
  web_search?: boolean;
}

// One company of an imported list: a name or a website is required.
export interface LeadImportRow {
  name?: string;
  website?: string;
  city?: string;
  country?: string;
  phone?: string;
  email?: string;
}

export interface LeadImportRequest {
  name?: string;
  rows: LeadImportRow[];
  enrich?: boolean;
}

export interface LeadImportResult {
  search: LeadSearch;
  imported: number;
  skipped: number;
  lead_ids: string[];
  run?: LeadEnrichmentRun;
}

export interface LeadEnrichmentRun {
  id: string;
  requested_by_user_id: string | null;
  verify: boolean;
  people: boolean;
  web_search: boolean;
  status: "queued" | "running" | "done" | "error";
  total: number;
  processed: number;
  emails_found: number;
  people_found: number;
  no_website: number;
  failed: number;
  charged_usd: number;
  last_error: string;
  started_at: string | null;
  finished_at: string | null;
  created_at: string;
  updated_at: string;
}

export interface AddLeadsToContactsRequest extends LeadSelection {
  campaign_ids?: string[];
  category_ids?: string[];
  segment_ids?: string[];
  verified_only?: boolean;
  who?: LeadContactsWho;
  include_guessed?: boolean;
  // Leave contacts already in the workspace as they are.
  keep_existing?: boolean;
  skip_active_in_other_campaigns?: boolean;
}

export type LeadContactsWho = "business" | "people" | "both";

export interface AddLeadsToContactsResult {
  selected: number;
  imported: number;
  updated: number;
  skipped: number;
  failed: number;
  no_email: number;
  unverified: number;
  suppressed: number;
  guessed: number;
  people: number;
}

export type LeadExportFormat = "csv" | "xlsx" | "json";
export type LeadExportRows = "leads" | "people";
