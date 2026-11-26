package models

import (
	"time"

	"github.com/google/uuid"
)

// SupabaseLeadColumns names the Supabase columns that feed each contact field; an empty name uses the default.
type SupabaseLeadColumns struct {
	Email       string `json:"email,omitempty"`
	EmailStatus string `json:"email_status,omitempty"`
	Name        string `json:"name,omitempty"`
	Company     string `json:"company,omitempty"`
	Domain      string `json:"domain,omitempty"`
	Phone       string `json:"phone,omitempty"`
	Socials     string `json:"socials,omitempty"`
	LinkedinURL string `json:"linkedin_url,omitempty"`
	Source      string `json:"source,omitempty"`
	ScrapedAt   string `json:"scraped_at,omitempty"`
}

// WithDefaults fills every unnamed column with the enriched-leads table's own name.
func (c SupabaseLeadColumns) WithDefaults() SupabaseLeadColumns {
	def := func(v, d string) string {
		if v == "" {
			return d
		}
		return v
	}
	return SupabaseLeadColumns{
		Email: def(c.Email, "email"), EmailStatus: def(c.EmailStatus, "email_status"), Name: def(c.Name, "name"),
		Company: def(c.Company, "company"), Domain: def(c.Domain, "domain"), Phone: def(c.Phone, "phone"),
		Socials: def(c.Socials, "socials"), LinkedinURL: def(c.LinkedinURL, "linkedin_url"),
		Source: def(c.Source, "source"), ScrapedAt: def(c.ScrapedAt, "scraped_at"),
	}
}

// SupabaseLeadSource is one workspace's binding to a Supabase table of leads.
type SupabaseLeadSource struct {
	ID               uuid.UUID           `json:"id"`
	OrganizationID   uuid.UUID           `json:"organization_id"`
	CreatedByUserID  *uuid.UUID          `json:"created_by_user_id,omitempty"`
	Label            string              `json:"label"`
	TableName        string              `json:"table_name"`
	Columns          SupabaseLeadColumns `json:"columns"`
	IncludeCatchAll  bool                `json:"include_catch_all"`
	IncludeUnknown   bool                `json:"include_unknown"`
	TargetCampaignID *uuid.UUID          `json:"target_campaign_id,omitempty"`
	CategoryIDs      []string            `json:"category_ids"`
	IntervalMinutes  int                 `json:"interval_minutes"`
	Enabled          bool                `json:"enabled"`
	CursorScrapedAt  *time.Time          `json:"cursor_scraped_at,omitempty"`
	Status           string              `json:"status"`
	NextRunAt        time.Time           `json:"next_run_at"`
	LastSyncedAt     *time.Time          `json:"last_synced_at,omitempty"`
	LastError        string              `json:"last_error"`
	LastResult       *SupabaseSyncResult `json:"last_result,omitempty"`
	CreatedAt        time.Time           `json:"created_at"`
	UpdatedAt        time.Time           `json:"updated_at"`
}

// SupabaseSyncResult is what one run read, dropped and imported.
type SupabaseSyncResult struct {
	Read              int                  `json:"read"`
	SkippedStatus     int                  `json:"skipped_status"`
	SkippedInvalid    int                  `json:"skipped_invalid"`
	SkippedSuppressed int                  `json:"skipped_suppressed"`
	SkippedDuplicate  int                  `json:"skipped_duplicate"`
	Imported          *ContactImportResult `json:"imported,omitempty"`
}

// SupabaseLeadSourceInput creates or changes a source; nil fields are left as they are on update.
type SupabaseLeadSourceInput struct {
	Label            *string              `json:"label"`
	TableName        *string              `json:"table_name"`
	Columns          *SupabaseLeadColumns `json:"columns"`
	IncludeCatchAll  *bool                `json:"include_catch_all"`
	IncludeUnknown   *bool                `json:"include_unknown"`
	TargetCampaignID *uuid.UUID           `json:"target_campaign_id"`
	ClearCampaign    bool                 `json:"clear_campaign"`
	CategoryIDs      []string             `json:"category_ids"`
	IntervalMinutes  *int                 `json:"interval_minutes"`
	Enabled          *bool                `json:"enabled"`
}

const (
	SupabaseSyncIdle    = "idle"
	SupabaseSyncRunning = "running"
	SupabaseSyncError   = "error"
	// SupabaseSyncDefaultInterval is how often a source runs unless it says otherwise.
	SupabaseSyncDefaultInterval = 15
)
