package models

import (
	"time"

	"github.com/google/uuid"
)

// LeadProvider is where a lead's business record came from. Mirrors the CHECK
// on leads.provider and lead_searches.provider.
type LeadProvider string

const (
	// LeadProviderOSM is OpenStreetMap through an Overpass endpoint. Free, no key.
	LeadProviderOSM LeadProvider = "osm"
	// LeadProviderGooglePlaces is the Google Places API (New).
	LeadProviderGooglePlaces LeadProvider = "google_places"
	// LeadProviderFoursquare is the Foursquare Places API.
	LeadProviderFoursquare LeadProvider = "foursquare"
	// LeadProviderOutscraper is Outscraper's Google Maps search.
	LeadProviderOutscraper LeadProvider = "outscraper"
)

// LeadProviders lists every provider in the order the finder offers them.
// LeadProviderGMapsSidecar is Google Maps through a google-maps-scraper container.
const LeadProviderGMapsSidecar LeadProvider = "gmaps_sidecar"

// LeadProviderSearXNG is web search through a SearXNG container.
const LeadProviderSearXNG LeadProvider = "searxng"

// LeadProviderJobs is companies that are hiring, through a JobSpy container.
const LeadProviderJobs LeadProvider = "jobs"

// Sources that search without a location (Sendwell).
const (
	// LeadProviderDirectory is the company directory imported on this instance.
	LeadProviderDirectory LeadProvider = "directory"
	// LeadProviderGLEIF is the Global LEI index of legal entities.
	LeadProviderGLEIF LeadProvider = "gleif"
	// LeadProviderWikidata is companies on Wikidata by industry.
	LeadProviderWikidata LeadProvider = "wikidata"
	// LeadProviderNPI is the US CMS NPI registry of healthcare providers. Free, no key.
	LeadProviderNPI LeadProvider = "npi"
)

var LeadProviders = []LeadProvider{LeadProviderOSM, LeadProviderGooglePlaces, LeadProviderFoursquare, LeadProviderOutscraper, LeadProviderGMapsSidecar, LeadProviderSearXNG, LeadProviderJobs,
	LeadProviderDirectory, LeadProviderGLEIF, LeadProviderWikidata, LeadProviderNPI}

// LeadProviderImport is a list the workspace brought itself (Sendwell); it is
// never offered as a search source.
const LeadProviderImport LeadProvider = "import"

// Valid reports whether the value is one the database accepts.
func (p LeadProvider) Valid() bool {
	if p == LeadProviderImport {
		return true
	}
	for _, v := range LeadProviders {
		if p == v {
			return true
		}
	}
	return false
}

// LeadStatus is where a lead stands in someone's prospecting.
type LeadStatus string

const (
	LeadStatusNew       LeadStatus = "new"
	LeadStatusSaved     LeadStatus = "saved"
	LeadStatusContacted LeadStatus = "contacted"
	LeadStatusDismissed LeadStatus = "dismissed"
)

// Valid reports whether the value is one the database accepts.
func (s LeadStatus) Valid() bool {
	switch s {
	case LeadStatusNew, LeadStatusSaved, LeadStatusContacted, LeadStatusDismissed:
		return true
	}
	return false
}

// LeadEnrichmentStatus is how far reading a lead's website got.
type LeadEnrichmentStatus string

const (
	LeadEnrichmentNone      LeadEnrichmentStatus = "none"
	LeadEnrichmentQueued    LeadEnrichmentStatus = "queued"
	LeadEnrichmentDone      LeadEnrichmentStatus = "done"
	LeadEnrichmentNoWebsite LeadEnrichmentStatus = "no_website"
	LeadEnrichmentFailed    LeadEnrichmentStatus = "failed"
)

// Valid reports whether the value is one the database accepts.
func (s LeadEnrichmentStatus) Valid() bool {
	switch s {
	case LeadEnrichmentNone, LeadEnrichmentQueued, LeadEnrichmentDone, LeadEnrichmentNoWebsite, LeadEnrichmentFailed:
		return true
	}
	return false
}

// LatLng is one point on the map.
type LatLng struct {
	Lat float64 `json:"lat"`
	Lng float64 `json:"lng"`
}

// LeadAreaKind is the shape a search covers.
type LeadAreaKind string

const (
	LeadAreaBBox    LeadAreaKind = "bbox"
	LeadAreaCircle  LeadAreaKind = "circle"
	LeadAreaPolygon LeadAreaKind = "polygon"
)

// LeadBounds is a south-west to north-east rectangle.
type LeadBounds struct {
	South float64 `json:"south"`
	West  float64 `json:"west"`
	North float64 `json:"north"`
	East  float64 `json:"east"`
}

// LeadArea is the part of the map a search covers. Bounds is always set: for a
// circle or polygon it is the shape's bounding box.
type LeadArea struct {
	Kind    LeadAreaKind `json:"kind"`
	Bounds  LeadBounds   `json:"bounds"`
	Center  *LatLng      `json:"center,omitempty"`
	RadiusM float64      `json:"radius_m,omitempty"`
	Polygon []LatLng     `json:"polygon,omitempty"`
}

// LeadEmail is one address found for a lead and what checking it said.
type LeadEmail struct {
	Email string `json:"email"`
	// Source is "website" when read off the business's site, "search" when a
	// web search showed it on a page about the business, else the provider.
	Source      string `json:"source"`
	URL         string `json:"url,omitempty"`
	DomainMatch bool   `json:"domain_match"`
	Status      string `json:"status,omitempty"`
	SubStatus   string `json:"sub_status,omitempty"`
}

// LeadSite is what reading a lead's website found besides addresses.
type LeadSite struct {
	Reachable   bool     `json:"reachable"`
	FinalURL    string   `json:"final_url,omitempty"`
	HTTPS       bool     `json:"https"`
	Title       string   `json:"title,omitempty"`
	Description string   `json:"description,omitempty"`
	Platform    string   `json:"platform,omitempty"`
	Signals     []string `json:"signals,omitempty"`
	Phones      []string `json:"phones,omitempty"`
	Pages       int      `json:"pages,omitempty"`
	// NoAcquisitionURL is the page saying the company wants no sales approaches
	// ("acquisitie wordt niet op prijs gesteld"); its domain is suppressed.
	NoAcquisitionURL string `json:"no_acquisition_url,omitempty"`
	// EnrichMS is how long each step of the last enrichment took, in milliseconds.
	EnrichMS map[string]int `json:"enrich_ms,omitempty"`
	// Buying signals (Sendwell): catalog keys a workspace can count, and the
	// facts behind them.
	BuyingSignals []string `json:"buying_signals,omitempty"`
	// CatalogSize is a store's product count; -1 or 0 when unknown.
	CatalogSize int     `json:"catalog_size,omitempty"`
	MedianPrice float64 `json:"median_price,omitempty"`
	PriceMin    float64 `json:"price_min,omitempty"`
	PriceMax    float64 `json:"price_max,omitempty"`
	Hiring      bool    `json:"hiring,omitempty"`
	// OpenRoles are the titles on the job board the site links to, and JobBoard
	// which system it is (greenhouse, lever, ashby, workable, recruitee, smartrecruiters).
	OpenRoles []string `json:"open_roles,omitempty"`
	JobBoard  string   `json:"job_board,omitempty"`
	// News is the latest posts from the feed the company's own site publishes.
	News []LeadNews `json:"news,omitempty"`
	// Tech is the technologies the home page shows (techdetect names).
	Tech       []string `json:"tech,omitempty"`
	AdsRunning *bool    `json:"ads_running,omitempty"`
	// KvKNumber and LegalForm come from the KvK Handelsregister when configured.
	KvKNumber string `json:"kvk_number,omitempty"`
	LegalForm string `json:"legal_form,omitempty"`
	// FitScore is 0 to 100 against the workspace's ideal customer profile.
	FitScore        *int   `json:"fit_score,omitempty"`
	FitDisqualifier string `json:"fit_disqualifier,omitempty"`
	// PhoneCheck is the main number parsed offline: valid, E.164, country, line type.
	PhoneCheck *LeadPhoneCheck `json:"phone_check,omitempty"`
	// Facebook and Instagram are the company's public business profiles, when
	// the official APIs are configured.
	Facebook  *LeadSocialProfile `json:"facebook,omitempty"`
	Instagram *LeadSocialProfile `json:"instagram,omitempty"`
	// RatingSource is where the lead's rating came from: google, facebook or website.
	RatingSource string `json:"rating_source,omitempty"`
	// AI holds the answers to the workspace's AI columns, by column id.
	AI map[string]LeadAIAnswer `json:"ai,omitempty"`
	// Firmographics are the company facts the ideal customer profile filters on.
	Firmographics *LeadFirmographics `json:"firmographics,omitempty"`
	// EmailPattern is how the domain builds a person's address ("first.last"),
	// learned from addresses found or a verified guess.
	EmailPattern string `json:"email_pattern,omitempty"`
	// AcceptsAll is set when the domain's mail server accepts any address, so a
	// guessed address cannot be confirmed.
	AcceptsAll bool `json:"accepts_all,omitempty"`
	// FoundWebsite is set when the listing had no website and the finder
	// confirmed one worked out from the business's name.
	FoundWebsite bool `json:"found_website,omitempty"`
	// ReadVia names the reader service that fetched the site after it turned
	// a direct visit away; empty when it was read directly.
	ReadVia string `json:"read_via,omitempty"`
	// Unread says why a site that could not be read was not: "blocked" (it
	// turned automated visitors away), "robots" (its robots.txt asks not to)
	// or "unreachable"; empty when it was read.
	Unread    LeadSiteUnread `json:"unread,omitempty"`
	Error     string         `json:"error,omitempty"`
	CheckedAt *time.Time     `json:"checked_at,omitempty"`
}

// LeadFirmographics are what is known about a company's size, revenue, type
// and age, each with where it came from. A zero is unknown; an EmployeesMax or
// RevenueMax of zero with a minimum set is an open range ("50+").
type LeadFirmographics struct {
	EmployeesMin      int    `json:"employees_min,omitempty"`
	EmployeesMax      int    `json:"employees_max,omitempty"`
	EmployeesSource   string `json:"employees_source,omitempty"`
	RevenueMin        int64  `json:"revenue_min,omitempty"`
	RevenueMax        int64  `json:"revenue_max,omitempty"`
	RevenueSource     string `json:"revenue_source,omitempty"`
	Founded           int    `json:"founded,omitempty"`
	FoundedSource     string `json:"founded_source,omitempty"`
	CompanyType       string `json:"company_type,omitempty"`
	CompanyTypeSource string `json:"company_type_source,omitempty"`
	// ICPMatch is how the company compares to the profile's company filters.
	ICPMatch  LeadICPMatch `json:"icp_match,omitempty"`
	ICPMisses []string     `json:"icp_misses,omitempty"`
	// ICPUnconfirmed are the filters a match could not confirm, facts not found.
	ICPUnconfirmed []string `json:"icp_unconfirmed,omitempty"`
}

// LeadAIAnswer is one AI column's answer for a company.
type LeadAIAnswer struct {
	Value string     `json:"value"`
	Error string     `json:"error,omitempty"`
	At    *time.Time `json:"at,omitempty"`
}

// LeadPhoneCheck is a phone number parsed offline.
type LeadPhoneCheck struct {
	Number  string `json:"number"`
	Valid   bool   `json:"valid"`
	E164    string `json:"e164,omitempty"`
	Country string `json:"country,omitempty"`
	// LineType is mobile, fixed, fixed_or_mobile, voip, toll_free, premium, business or unknown.
	LineType string `json:"line_type,omitempty"`
}

// LeadNews is one dated post from a company's own blog or press feed.
type LeadNews struct {
	Title string    `json:"title"`
	URL   string    `json:"url,omitempty"`
	Date  time.Time `json:"date"`
}

// LeadSocialProfile is what a business's public Facebook page or Instagram
// business profile says about it.
type LeadSocialProfile struct {
	URL       string     `json:"url,omitempty"`
	Name      string     `json:"name,omitempty"`
	Category  string     `json:"category,omitempty"`
	About     string     `json:"about,omitempty"`
	Email     string     `json:"email,omitempty"`
	Phone     string     `json:"phone,omitempty"`
	Website   string     `json:"website,omitempty"`
	Followers int        `json:"followers,omitempty"`
	Posts     int        `json:"posts,omitempty"`
	CheckedAt *time.Time `json:"checked_at,omitempty"`
}

// LeadICPMatch is a company against the profile's company filters.
type LeadICPMatch string

const (
	LeadICPMatches LeadICPMatch = "match"
	LeadICPOutside LeadICPMatch = "outside"
	LeadICPUnknown LeadICPMatch = "unknown"
)

// LeadSiteUnread is why a lead's website could not be read.
type LeadSiteUnread string

const (
	LeadSiteBlocked     LeadSiteUnread = "blocked"
	LeadSiteRobots      LeadSiteUnread = "robots"
	LeadSiteUnreachable LeadSiteUnread = "unreachable"
)

// Lead is one business in a workspace's lead finder.
type Lead struct {
	ID               uuid.UUID            `json:"id"`
	OrganizationID   uuid.UUID            `json:"-"`
	Provider         LeadProvider         `json:"provider"`
	ExternalID       string               `json:"external_id"`
	Name             string               `json:"name"`
	Category         string               `json:"category"`
	Categories       []string             `json:"categories"`
	Address          string               `json:"address"`
	Street           string               `json:"street"`
	City             string               `json:"city"`
	Region           string               `json:"region"`
	Postcode         string               `json:"postcode"`
	Country          string               `json:"country"`
	Latitude         float64              `json:"latitude"`
	Longitude        float64              `json:"longitude"`
	Phone            string               `json:"phone"`
	Website          string               `json:"website"`
	Domain           string               `json:"domain"`
	Email            string               `json:"email"`
	Emails           []LeadEmail          `json:"emails"`
	Socials          map[string]string    `json:"socials"`
	Rating           *float64             `json:"rating"`
	ReviewCount      *int                 `json:"review_count"`
	PriceLevel       *int                 `json:"price_level"`
	Hours            []string             `json:"hours"`
	BusinessStatus   string               `json:"business_status"`
	MapsURL          string               `json:"maps_url"`
	Description      string               `json:"description"`
	Chain            string               `json:"chain"`
	Site             LeadSite             `json:"site"`
	Score            int                  `json:"score"`
	Status           LeadStatus           `json:"status"`
	EnrichmentStatus LeadEnrichmentStatus `json:"enrichment_status"`
	EnrichedAt       *time.Time           `json:"enriched_at"`
	ContactID        *uuid.UUID           `json:"contact_id"`
	Tags             []string             `json:"tags"`
	Notes            string               `json:"notes"`
	PeopleCount      int                  `json:"people_count"`
	// People is loaded only where one lead is read in full.
	People      []LeadPerson `json:"people,omitempty"`
	FirstSeenAt time.Time    `json:"first_seen_at"`
	LastSeenAt  time.Time    `json:"last_seen_at"`
	CreatedAt   time.Time    `json:"created_at"`
	UpdatedAt   time.Time    `json:"updated_at"`
}

// LeadSeniority places a person in their business. Mirrors the CHECK on
// lead_people.seniority.
type LeadSeniority string

const (
	LeadSeniorityOwner     LeadSeniority = "owner"
	LeadSeniorityExecutive LeadSeniority = "executive"
	LeadSeniorityManager   LeadSeniority = "manager"
	LeadSeniorityStaff     LeadSeniority = "staff"
)

// LeadPersonSource is where a person was found. Mirrors the CHECK on lead_people.source.
type LeadPersonSource string

const (
	// LeadPersonSchema is structured data (schema.org Person) on the website.
	LeadPersonSchema LeadPersonSource = "schema"
	// LeadPersonPage is a name and role read off a team or about page.
	LeadPersonPage LeadPersonSource = "page"
	// LeadPersonImprint is a legal notice naming the owner or managing director.
	LeadPersonImprint LeadPersonSource = "imprint"
	// LeadPersonEmail is a personal address on the site whose owner was named.
	LeadPersonEmail LeadPersonSource = "email"
	// LeadPersonLinkedIn is a LinkedIn profile linked from the website.
	LeadPersonLinkedIn LeadPersonSource = "linkedin"
	// LeadPersonManual is someone a teammate typed in.
	LeadPersonManual LeadPersonSource = "manual"
	// LeadPersonRegistry is someone a public register lists at the business (the NPI registry).
	LeadPersonRegistry LeadPersonSource = "registry"
)

// LeadEmailSource says how a person's address was arrived at. Mirrors the CHECK
// on lead_people.email_source.
type LeadEmailSource string

const (
	LeadEmailNone LeadEmailSource = ""
	// LeadEmailWebsite was published on the business's own site.
	LeadEmailWebsite LeadEmailSource = "website"
	// LeadEmailPattern was built from the name and the domain's address pattern.
	LeadEmailPattern LeadEmailSource = "pattern"
	// LeadEmailManual was typed in by a teammate.
	LeadEmailManual LeadEmailSource = "manual"
)

// LeadPersonStatusGuessed marks a pattern-built address nothing could confirm.
const LeadPersonStatusGuessed = "guessed"

// LeadPerson is one person who works at a lead's business.
type LeadPerson struct {
	ID             uuid.UUID `json:"id"`
	OrganizationID uuid.UUID `json:"-"`
	LeadID         uuid.UUID `json:"lead_id"`
	Name           string    `json:"name"`
	// NameKey is the folded "first last" two mentions of one person share.
	NameKey         string           `json:"-"`
	FirstName       string           `json:"first_name"`
	LastName        string           `json:"last_name"`
	Title           string           `json:"title"`
	Seniority       LeadSeniority    `json:"seniority"`
	Email           string           `json:"email"`
	EmailSource     LeadEmailSource  `json:"email_source"`
	EmailStatus     string           `json:"email_status"`
	EmailConfidence int              `json:"email_confidence"`
	LinkedInURL     string           `json:"linkedin_url"`
	Phone           string           `json:"phone"`
	Source          LeadPersonSource `json:"source"`
	SourceURL       string           `json:"source_url"`
	ContactID       *uuid.UUID       `json:"contact_id"`
	CreatedAt       time.Time        `json:"created_at"`
	UpdatedAt       time.Time        `json:"updated_at"`
}

// LeadSearch is one search someone ran on the lead finder map.
type LeadSearch struct {
	ID              uuid.UUID    `json:"id"`
	OrganizationID  uuid.UUID    `json:"-"`
	CreatedByUserID *uuid.UUID   `json:"created_by_user_id"`
	Name            string       `json:"name"`
	Provider        LeadProvider `json:"provider"`
	Query           string       `json:"query"`
	Category        string       `json:"category"`
	LocationLabel   string       `json:"location_label"`
	// Country is an ISO code a location-free search is limited to; empty is everywhere.
	Country string   `json:"country"`
	Area    LeadArea `json:"area"`
	Saved   bool     `json:"saved"`
	// RefreshInterval re-runs a saved search: daily, weekly, monthly or "" for never.
	RefreshInterval string     `json:"refresh_interval"`
	NextRefreshAt   *time.Time `json:"next_refresh_at"`
	ResultCount     int        `json:"result_count"`
	PagesFetched    int        `json:"pages_fetched"`
	HasMore         bool       `json:"has_more"`
	NextCursor      string     `json:"-"`
	LastRunAt       time.Time  `json:"last_run_at"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

// LeadEnrichmentRun is one background pass reading leads' websites.
type LeadEnrichmentRun struct {
	ID                uuid.UUID   `json:"id"`
	OrganizationID    uuid.UUID   `json:"-"`
	RequestedByUserID *uuid.UUID  `json:"requested_by_user_id"`
	LeadIDs           []uuid.UUID `json:"-"`
	Verify            bool        `json:"verify"`
	People            bool        `json:"people"`
	// WebSearch lets the run search the web for a missing site or for the
	// addresses a site that could not be read publishes elsewhere.
	WebSearch    bool       `json:"web_search"`
	Status       string     `json:"status"`
	Total        int        `json:"total"`
	Processed    int        `json:"processed"`
	EmailsFound  int        `json:"emails_found"`
	PeopleFound  int        `json:"people_found"`
	NoWebsite    int        `json:"no_website"`
	Failed       int        `json:"failed"`
	ChargedMicro Micro      `json:"-"`
	ChargedUSD   float64    `json:"charged_usd"`
	LastError    string     `json:"last_error"`
	StartedAt    *time.Time `json:"started_at"`
	FinishedAt   *time.Time `json:"finished_at"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

// LeadSort orders a lead list.
type LeadSort string

const (
	LeadSortRecent  LeadSort = "recent"
	LeadSortScore   LeadSort = "score"
	LeadSortRating  LeadSort = "rating"
	LeadSortReviews LeadSort = "reviews"
	LeadSortName    LeadSort = "name"
)

// Valid reports whether the sort is one the list understands.
func (s LeadSort) Valid() bool {
	switch s {
	case LeadSortRecent, LeadSortScore, LeadSortRating, LeadSortReviews, LeadSortName:
		return true
	}
	return false
}

// LeadFilter narrows a workspace's leads. Every field is optional.
type LeadFilter struct {
	SearchID     *uuid.UUID             `json:"search_id,omitempty"`
	Q            string                 `json:"q,omitempty"`
	Statuses     []LeadStatus           `json:"statuses,omitempty"`
	Providers    []LeadProvider         `json:"providers,omitempty"`
	Category     string                 `json:"category,omitempty"`
	Tag          string                 `json:"tag,omitempty"`
	HasEmail     *bool                  `json:"has_email,omitempty"`
	HasWebsite   *bool                  `json:"has_website,omitempty"`
	HasPhone     *bool                  `json:"has_phone,omitempty"`
	HasSocials   *bool                  `json:"has_socials,omitempty"`
	HasPeople    *bool                  `json:"has_people,omitempty"`
	InContacts   *bool                  `json:"in_contacts,omitempty"`
	Enrichment   []LeadEnrichmentStatus `json:"enrichment,omitempty"`
	MinRating    *float64               `json:"min_rating,omitempty"`
	MinReviews   *int                   `json:"min_reviews,omitempty"`
	MaxReviews   *int                   `json:"max_reviews,omitempty"`
	MinScore     *int                   `json:"min_score,omitempty"`
	Bounds       *LeadBounds            `json:"bounds,omitempty"`
	ExcludeChain bool                   `json:"exclude_chains,omitempty"`
	// HideOutsideICP leaves out companies the profile's company filters rule out.
	HideOutsideICP bool `json:"hide_outside_icp,omitempty"`
}

// LeadSelection names a set of leads: explicit ids, or every lead matching a
// filter.
type LeadSelection struct {
	LeadIDs []uuid.UUID `json:"lead_ids,omitempty"`
	All     bool        `json:"all,omitempty"`
	Filter  *LeadFilter `json:"filter,omitempty"`
}

// LeadPatch is the editable part of a lead. Nil fields are left alone.
type LeadPatch struct {
	Status     *LeadStatus `json:"status,omitempty"`
	Notes      *string     `json:"notes,omitempty"`
	Tags       *[]string   `json:"tags,omitempty"`
	AddTags    []string    `json:"add_tags,omitempty"`
	RemoveTags []string    `json:"remove_tags,omitempty"`
}
