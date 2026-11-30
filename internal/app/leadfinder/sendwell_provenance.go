package leadfinder

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/warmbly/warmbly/internal/models"
	"github.com/warmbly/warmbly/internal/pkg/emailverify"
	"github.com/warmbly/warmbly/internal/pkg/nlcompliance"
)

// Email confidence labels written to the contact (email_confidence). A guess
// or an invalid address is never emailed.
const (
	ConfidenceVerified = "verified"
	ConfidenceRisky    = "risky"
	ConfidenceGuess    = "guess"
	ConfidenceInvalid  = "invalid"
)

// EmailConfidence maps a verification status and how the address was found
// to the four labels. A pattern guess stays a guess until a check proves it;
// an address published somewhere that could not be checked is risky.
func EmailConfidence(status string, guessed bool) string {
	switch status {
	case string(emailverify.StatusValid):
		return ConfidenceVerified
	case string(emailverify.StatusInvalid), "suppressed":
		return ConfidenceInvalid
	case models.LeadPersonStatusGuessed:
		return ConfidenceGuess
	}
	if guessed {
		return ConfidenceGuess
	}
	return ConfidenceRisky
}

// EmailKind says whether an address names a person or is a shared inbox.
func EmailKind(email, first, last string) string {
	if email == "" {
		return ""
	}
	if nlcompliance.NamedAddress(email, first, last) {
		return "personal"
	}
	return "generic"
}

func stamp(t *time.Time) string {
	if t == nil || t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

// leadSource is the page the business's address came from, else its site or map listing.
func leadSource(l *models.Lead) string {
	if e := primaryEmail(l); e != nil && e.URL != "" {
		return e.URL
	}
	return firstNonEmpty(l.Website, l.MapsURL)
}

func init() {
	type leadCol = struct {
		target models.ContactImportColumnTarget
		custom string
		value  func(l *models.Lead) string
	}
	leadColumns = append(leadColumns,
		leadCol{models.ContactImportTargetCustom, "source", leadSource},
		leadCol{models.ContactImportTargetCustom, "found_at", func(l *models.Lead) string {
			if l.EnrichedAt != nil {
				return stamp(l.EnrichedAt)
			}
			return stamp(&l.FirstSeenAt)
		}},
		leadCol{models.ContactImportTargetCustom, "data_provider", func(l *models.Lead) string { return string(l.Provider) }},
		leadCol{models.ContactImportTargetCustom, "email_kind", func(l *models.Lead) string { return EmailKind(l.Email, "", "") }},
		leadCol{models.ContactImportTargetCustom, "email_confidence", func(l *models.Lead) string {
			if l.Email == "" {
				return ""
			}
			status := ""
			if e := primaryEmail(l); e != nil {
				status = e.Status
			}
			return EmailConfidence(status, false)
		}},
	)
	type personCol = struct {
		target models.ContactImportColumnTarget
		custom string
		value  func(p *models.LeadPerson, l *models.Lead) string
	}
	personColumns = append(personColumns,
		personCol{models.ContactImportTargetCustom, "source", func(p *models.LeadPerson, l *models.Lead) string {
			return firstNonEmpty(p.SourceURL, leadSource(l))
		}},
		personCol{models.ContactImportTargetCustom, "found_at", func(p *models.LeadPerson, _ *models.Lead) string { return stamp(&p.CreatedAt) }},
		personCol{models.ContactImportTargetCustom, "email_kind", func(p *models.LeadPerson, _ *models.Lead) string {
			return EmailKind(p.Email, p.FirstName, p.LastName)
		}},
		personCol{models.ContactImportTargetCustom, "email_confidence", func(p *models.LeadPerson, _ *models.Lead) string {
			if p.Email == "" {
				return ""
			}
			return EmailConfidence(p.EmailStatus, p.EmailSource == models.LeadEmailPattern)
		}},
	)
}

// signalFields are the buying-signal facts every contact from a lead carries,
// so templates and segments can use them.
var signalFields = []struct {
	key   string
	value func(l *models.Lead) string
}{
	{"buying_signals", func(l *models.Lead) string { return strings.Join(l.Site.BuyingSignals, ", ") }},
	{"fit_score", func(l *models.Lead) string {
		if l.Site.FitScore == nil {
			return ""
		}
		return strconv.Itoa(*l.Site.FitScore)
	}},
	{"catalog_size", func(l *models.Lead) string {
		if l.Site.CatalogSize <= 0 {
			return ""
		}
		return strconv.Itoa(l.Site.CatalogSize)
	}},
	{"price_range", func(l *models.Lead) string {
		if l.Site.PriceMax <= 0 {
			return ""
		}
		return strconv.FormatFloat(l.Site.PriceMin, 'f', 0, 64) + "-" + strconv.FormatFloat(l.Site.PriceMax, 'f', 0, 64)
	}},
	{"hiring", func(l *models.Lead) string {
		if l.Site.Hiring {
			return "yes"
		}
		return ""
	}},
}

func init() {
	type leadCol = struct {
		target models.ContactImportColumnTarget
		custom string
		value  func(l *models.Lead) string
	}
	type personCol = struct {
		target models.ContactImportColumnTarget
		custom string
		value  func(p *models.LeadPerson, l *models.Lead) string
	}
	for _, f := range signalFields {
		value := f.value
		leadColumns = append(leadColumns, leadCol{models.ContactImportTargetCustom, f.key, value})
		personColumns = append(personColumns, personCol{models.ContactImportTargetCustom, f.key, func(_ *models.LeadPerson, l *models.Lead) string { return value(l) }})
	}
}

// peopleLimit is how many people per company get an address worked out.
func (s *Service) peopleLimit(ctx context.Context, orgID uuid.UUID) int {
	if s == nil || s.PeopleLimit == nil {
		return guessPeopleMax
	}
	if n := s.PeopleLimit(ctx, orgID); n > 0 && n <= guessPeopleMax {
		return n
	}
	return guessPeopleMax
}

func init() {
	type leadCol = struct {
		target models.ContactImportColumnTarget
		custom string
		value  func(l *models.Lead) string
	}
	type personCol = struct {
		target models.ContactImportColumnTarget
		custom string
		value  func(p *models.LeadPerson, l *models.Lead) string
	}
	// legal_form drives the eenmanszaak and VOF block (internal/pkg/nlcompliance).
	for _, f := range []struct {
		key   string
		value func(l *models.Lead) string
	}{
		{"legal_form", func(l *models.Lead) string { return l.Site.LegalForm }},
		{"kvk_number", func(l *models.Lead) string { return l.Site.KvKNumber }},
		{"phone_e164", func(l *models.Lead) string {
			if l.Site.PhoneCheck == nil || !l.Site.PhoneCheck.Valid {
				return ""
			}
			return l.Site.PhoneCheck.E164
		}},
		{"phone_type", func(l *models.Lead) string {
			if l.Site.PhoneCheck == nil || !l.Site.PhoneCheck.Valid {
				return ""
			}
			return l.Site.PhoneCheck.LineType
		}},
		{"company_size", func(l *models.Lead) string {
			if f := l.Site.Firmographics; f != nil && f.EmployeesSource != "" {
				return rangeLabel(int64(f.EmployeesMin), int64(f.EmployeesMax), "")
			}
			return ""
		}},
		{"company_type", func(l *models.Lead) string {
			if f := l.Site.Firmographics; f != nil {
				return f.CompanyType
			}
			return ""
		}},
	} {
		value := f.value
		leadColumns = append(leadColumns, leadCol{models.ContactImportTargetCustom, f.key, value})
		personColumns = append(personColumns, personCol{models.ContactImportTargetCustom, f.key, func(_ *models.LeadPerson, l *models.Lead) string { return value(l) }})
	}
}

// decisionMakers is the workspace's target roles and title words, if any.
func (s *Service) decisionMakers(ctx context.Context, orgID uuid.UUID) []string {
	if s == nil || s.DecisionMakers == nil {
		return nil
	}
	return s.DecisionMakers(ctx, orgID)
}

// matchesTarget reports whether a person fits one of the target roles
// (owner, executive, manager) or has one of the target words in their title.
func matchesTarget(p models.LeadPerson, targets []string) bool {
	title := strings.ToLower(p.Title)
	for _, t := range targets {
		t = strings.ToLower(strings.TrimSpace(t))
		switch t {
		case "":
			continue
		case string(models.LeadSeniorityOwner), string(models.LeadSeniorityExecutive), string(models.LeadSeniorityManager):
			if string(p.Seniority) == t {
				return true
			}
		default:
			if title != "" && strings.Contains(title, t) {
				return true
			}
		}
	}
	return false
}
