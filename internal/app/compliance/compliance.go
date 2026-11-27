// Package compliance holds a workspace's sender identity (Settings >
// Compliance) and the NL/EU rules built on it: the footer every campaign email
// carries, the launch gate, the preflight checks and the contact audit trail.
package compliance

import (
	"context"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/google/uuid"
	"github.com/rs/zerolog/log"

	"github.com/warmbly/warmbly/internal/errx"
	"github.com/warmbly/warmbly/internal/models"
	"github.com/warmbly/warmbly/internal/pkg/displayname"
)

// Store reads and writes one workspace's settings.
type Store interface {
	Get(ctx context.Context, orgID uuid.UUID) (*models.ComplianceSettings, error)
	Save(ctx context.Context, orgID, userID uuid.UUID, s models.ComplianceSettings) error
}

// cacheTTL bounds how long another backend instance can serve settings older than a save.
const cacheTTL = 30 * time.Second

type cached struct {
	settings models.ComplianceSettings
	at       time.Time
}

// Service reads and saves sender identities. The send path reads one per email,
// so reads are cached briefly.
type Service struct {
	store Store
	mu    sync.Mutex
	cache map[uuid.UUID]cached
}

// New builds the service.
func New(store Store) *Service {
	return &Service{store: store, cache: map[uuid.UUID]cached{}}
}

// Defaults is what a workspace that never saved its settings has.
func Defaults() models.ComplianceSettings {
	return models.ComplianceSettings{Country: "NL", Language: "nl", DataSourceEnabled: true, EUTargeting: true}
}

// Get returns the workspace's settings, or the defaults when none were saved.
func (s *Service) Get(ctx context.Context, orgID uuid.UUID) (models.ComplianceSettings, *errx.Error) {
	s.mu.Lock()
	if c, ok := s.cache[orgID]; ok && time.Since(c.at) < cacheTTL {
		s.mu.Unlock()
		return c.settings, nil
	}
	s.mu.Unlock()
	stored, err := s.store.Get(ctx, orgID)
	if err != nil {
		log.Error().Err(err).Str("organization_id", orgID.String()).Msg("compliance: read failed")
		return models.ComplianceSettings{}, errx.InternalError()
	}
	out := Defaults()
	if stored != nil {
		out = *stored
	}
	s.mu.Lock()
	s.cache[orgID] = cached{settings: out, at: time.Now()}
	s.mu.Unlock()
	return out, nil
}

// Save validates and stores the workspace's settings. Only a complete identity is accepted.
func (s *Service) Save(ctx context.Context, orgID, userID uuid.UUID, in models.ComplianceSettings) (models.ComplianceSettings, *errx.Error) {
	in, xerr := Normalize(in)
	if xerr != nil {
		return models.ComplianceSettings{}, xerr
	}
	if err := s.store.Save(ctx, orgID, userID, in); err != nil {
		log.Error().Err(err).Str("organization_id", orgID.String()).Msg("compliance: save failed")
		return models.ComplianceSettings{}, errx.InternalError()
	}
	s.mu.Lock()
	delete(s.cache, orgID)
	s.mu.Unlock()
	return s.Get(ctx, orgID)
}

var (
	dutchPostcode = regexp.MustCompile(`^([1-9][0-9]{3}) ?([A-Z]{2})$`)
	kvkNumber     = regexp.MustCompile(`^[0-9]{8}$`)
	registration  = regexp.MustCompile(`^[A-Z0-9][A-Z0-9 .\-/]{1,30}$`)
	vatNumber     = regexp.MustCompile(`^[A-Z]{2}[A-Z0-9]{2,13}$`)
	countryCode   = regexp.MustCompile(`^[A-Z]{2}$`)
)

// Limits on the free-text fields that reach every recipient.
const (
	maxLineLength       = 120
	maxSourceTextLength = 300
	maxURLLength        = 500
)

func bad(msg string) *errx.Error { return errx.New(errx.BadRequest, msg) }

// Normalize trims and checks a submitted identity and returns it in stored form.
func Normalize(in models.ComplianceSettings) (models.ComplianceSettings, *errx.Error) {
	out := in
	out.UpdatedAt = nil
	out.Country = strings.ToUpper(strings.TrimSpace(in.Country))
	if out.Country == "" {
		out.Country = "NL"
	}
	if !countryCode.MatchString(out.Country) {
		return out, bad("Country must be a two-letter code such as NL.")
	}
	out.Language = strings.ToLower(strings.TrimSpace(in.Language))
	if out.Language == "" {
		out.Language = "nl"
	}
	if out.Language != "nl" && out.Language != "en" {
		return out, bad("Footer language must be nl or en.")
	}

	name, xerr := displayname.Validate("Company name", in.CompanyName, displayname.Workspace, false)
	if xerr != nil {
		return out, xerr
	}
	out.CompanyName = name
	for _, f := range []struct {
		label string
		dst   *string
		req   bool
	}{{"Legal form", &out.LegalForm, false}, {"Street address", &out.AddressLine, true}, {"City", &out.City, true}} {
		v := strings.Join(strings.Fields(*f.dst), " ")
		if v == "" {
			if f.req {
				return out, bad(f.label + " is required.")
			}
			*f.dst = ""
			continue
		}
		if len(v) > maxLineLength {
			return out, bad(f.label + " is too long.")
		}
		if looksUnsafe(v) {
			return out, bad(f.label + " cannot contain links, email addresses or markup.")
		}
		*f.dst = v
	}

	pc := strings.ToUpper(strings.Join(strings.Fields(in.Postcode), " "))
	kvk := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(in.KvKNumber), " ", ""))
	if pc == "" {
		return out, bad("Postcode is required.")
	}
	if kvk == "" {
		return out, bad("KvK number is required.")
	}
	if out.Country == "NL" {
		m := dutchPostcode.FindStringSubmatch(strings.ReplaceAll(pc, " ", ""))
		if m == nil {
			return out, bad("Enter a Dutch postcode such as 1015 BA.")
		}
		pc = m[1] + " " + m[2]
		if !kvkNumber.MatchString(kvk) {
			return out, bad("A KvK number has 8 digits.")
		}
	} else if len(pc) > 12 || looksUnsafe(pc) {
		return out, bad("Postcode is not valid.")
	} else if !registration.MatchString(kvk) {
		return out, bad("Registration number is not valid.")
	}
	out.Postcode, out.KvKNumber = pc, kvk

	out.VATNumber = strings.ToUpper(strings.NewReplacer(" ", "", ".", "").Replace(strings.TrimSpace(in.VATNumber)))
	if out.VATNumber != "" && !vatNumber.MatchString(out.VATNumber) {
		return out, bad("Enter a VAT number such as NL123456789B01.")
	}

	out.DataSourceText = strings.Join(strings.Fields(in.DataSourceText), " ")
	if len(out.DataSourceText) > maxSourceTextLength {
		return out, bad("The data-source line is too long.")
	}
	if strings.ContainsAny(out.DataSourceText, "<>") {
		return out, bad("The data-source line cannot contain markup.")
	}

	out.PrivacyPolicyURL = strings.TrimSpace(in.PrivacyPolicyURL)
	if out.PrivacyPolicyURL != "" {
		if !strings.Contains(out.PrivacyPolicyURL, "://") {
			out.PrivacyPolicyURL = "https://" + out.PrivacyPolicyURL
		}
		u, err := url.Parse(out.PrivacyPolicyURL)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" || !strings.Contains(u.Hostname(), ".") ||
			u.User != nil || len(out.PrivacyPolicyURL) > maxURLLength {
			return out, bad("Enter the full address of your privacy policy, starting with https://.")
		}
	}
	return out, nil
}

// looksUnsafe is a link, address, markup or control character in a line every recipient reads.
func looksUnsafe(s string) bool {
	l := strings.ToLower(s)
	if strings.ContainsAny(s, "<>@\\") || strings.Contains(l, "://") || strings.Contains(l, "www.") {
		return true
	}
	for _, r := range s {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return true
		}
	}
	return false
}

// Complete reports whether the identity is filled in well enough to send.
func Complete(s models.ComplianceSettings) bool {
	if strings.TrimSpace(s.CompanyName) == "" || strings.TrimSpace(s.AddressLine) == "" || strings.TrimSpace(s.City) == "" {
		return false
	}
	pc, kvk := strings.TrimSpace(s.Postcode), strings.TrimSpace(s.KvKNumber)
	if pc == "" || kvk == "" {
		return false
	}
	if c := strings.ToUpper(strings.TrimSpace(s.Country)); c == "" || c == "NL" {
		return dutchPostcode.MatchString(strings.ToUpper(strings.ReplaceAll(pc, " ", ""))) && kvkNumber.MatchString(kvk)
	}
	return true
}
