package models

import "time"

// ComplianceSettings is a workspace's sender identity and data-source line,
// carried at the foot of every campaign email.
type ComplianceSettings struct {
	CompanyName string `json:"company_name"`
	LegalForm   string `json:"legal_form"`
	AddressLine string `json:"address_line"`
	Postcode    string `json:"postcode"`
	City        string `json:"city"`
	Country     string `json:"country"`
	KvKNumber   string `json:"kvk_number"`
	VATNumber   string `json:"vat_number"`
	// Language is the footer's language: "nl" or "en".
	Language string `json:"language"`
	// DataSourceEnabled adds a line saying where the recipient's details came from.
	DataSourceEnabled bool `json:"data_source_enabled"`
	// DataSourceText is that line; {source} becomes the contact's source.
	DataSourceText string `json:"data_source_text"`
	// PrivacyPolicyURL is linked from the data-source line.
	PrivacyPolicyURL string `json:"privacy_policy_url"`
	// EUTargeting defaults campaigns to an unsubscribe link and requires the
	// List-Unsubscribe header (with one-click).
	EUTargeting bool       `json:"eu_targeting"`
	UpdatedAt   *time.Time `json:"updated_at,omitempty"`
}

// Data-source line defaults; {source} is the website the contact was found on.
const (
	DefaultDataSourceTextNL = "U ontvangt deze e-mail omdat uw zakelijke contactgegevens openbaar vermeld staan op {source}."
	DefaultDataSourceTextEN = "You are receiving this email because your business contact details are listed publicly on {source}."
)
