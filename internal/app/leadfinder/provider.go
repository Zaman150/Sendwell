// Package leadfinder finds local businesses on a map through pluggable place
// providers, reads their websites for contact details and turns them into
// contacts.
package leadfinder

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/warmbly/warmbly/internal/models"
)

// Query is one page of a provider search.
type Query struct {
	Text     string
	Category *Category
	Area     models.LeadArea
	// Cursor is the provider's own token for the next page; empty for the first.
	Cursor   string
	Limit    int
	Language string
	// Location is the place label the search was made for, for sources that search by name.
	Location string
	// Country is the ISO code a location-free search is limited to; empty is everywhere.
	Country string
	// Companies is the workspace's company filters, for sources that filter by them.
	Companies models.ICPCompanyFilter
}

// Page is one page of results and the cursor to the next, empty when done.
type Page struct {
	Leads      []models.Lead
	NextCursor string
	// InPlace means the source already kept to the named place searched (a ZIP area), so a lead
	// outside the drawn box still belongs to it.
	InPlace bool
}

// Provider searches one place database.
type Provider interface {
	ID() models.LeadProvider
	Search(ctx context.Context, q Query) (*Page, error)
}

// ProviderInfo describes a provider to the dashboard.
type ProviderInfo struct {
	ID          models.LeadProvider `json:"id"`
	Name        string              `json:"name"`
	Description string              `json:"description"`
	// Available is true when a search can run: free, or a key is configured.
	Available bool `json:"available"`
	// KeySource is "none", "workspace" or "instance".
	KeySource   string   `json:"key_source"`
	NeedsKey    bool     `json:"needs_key"`
	PageSize    int      `json:"page_size"`
	MaxPages    int      `json:"max_pages"`
	CostUSD     float64  `json:"cost_usd"`
	Fields      []string `json:"fields"`
	Integration string   `json:"integration,omitempty"`
	// LocationFree is a source that searches without a place: by words and a country.
	LocationFree bool `json:"location_free"`
}

// ErrProviderKey means the provider refused the API key.
var ErrProviderKey = errors.New("the provider refused the API key")

// ErrProviderQuota means the provider is rate limiting or out of quota.
var ErrProviderQuota = errors.New("the provider is rate limiting or out of quota; try again later")

// ErrAreaTooLarge means the area is wider than the provider can search at once.
var ErrAreaTooLarge = errors.New("zoom in: the area is too large to search at once")

// providerHTTP is the client every provider talks through. Provider hosts are
// fixed public APIs or operator configuration, never request input.
var providerHTTP = &http.Client{Timeout: 45 * time.Second}

func statusErr(code int) error {
	switch {
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		return ErrProviderKey
	case code == http.StatusTooManyRequests || code == http.StatusPaymentRequired:
		return ErrProviderQuota
	}
	return errors.New("the provider answered " + http.StatusText(code))
}
