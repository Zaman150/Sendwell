package leadfinder

import (
	"strconv"

	"github.com/warmbly/warmbly/internal/models"
)

// SequencerColumns are a preset for importing into another sequencer: one row
// per person (or the business address), the fields most tools map by name.
var SequencerColumns = []string{
	"person_email", "person_first_name", "person_last_name", "person_title",
	"name", "website", "email", "phone", "city", "country",
	"fit_score", "buying_signals", "email_confidence", "email_kind", "source_url", "found_at",
}

func init() {
	ExportColumns = append(ExportColumns,
		ExportColumn{"fit_score", "Fit score", func(l *models.Lead) string { return valueOf(signalFields, "fit_score", l) }},
		ExportColumn{"buying_signals", "Buying signals", func(l *models.Lead) string { return valueOf(signalFields, "buying_signals", l) }},
		ExportColumn{"catalog_size", "Catalog size", func(l *models.Lead) string { return valueOf(signalFields, "catalog_size", l) }},
		ExportColumn{"price_range", "Price range", func(l *models.Lead) string { return valueOf(signalFields, "price_range", l) }},
		ExportColumn{"hiring", "Hiring", func(l *models.Lead) string { return valueOf(signalFields, "hiring", l) }},
		ExportColumn{"legal_form", "Legal form", func(l *models.Lead) string { return l.Site.LegalForm }},
		ExportColumn{"company_size", "Company size", func(l *models.Lead) string {
			if f := l.Site.Firmographics; f != nil && f.EmployeesSource != "" {
				return rangeLabel(int64(f.EmployeesMin), int64(f.EmployeesMax), "")
			}
			return ""
		}},
		ExportColumn{"annual_revenue", "Annual revenue (USD)", func(l *models.Lead) string {
			if f := l.Site.Firmographics; f != nil && f.RevenueSource != "" {
				v := rangeLabel(f.RevenueMin, f.RevenueMax, "$")
				if f.RevenueSource == firmoEstimate {
					v += " (estimate)"
				}
				return v
			}
			return ""
		}},
		ExportColumn{"company_type", "Company type", func(l *models.Lead) string {
			if f := l.Site.Firmographics; f != nil {
				return f.CompanyType
			}
			return ""
		}},
		ExportColumn{"founded", "Founded", func(l *models.Lead) string {
			if f := l.Site.Firmographics; f != nil && f.Founded > 0 {
				return strconv.Itoa(f.Founded)
			}
			return ""
		}},
		ExportColumn{"icp_match", "ICP match", func(l *models.Lead) string {
			if f := l.Site.Firmographics; f != nil {
				return string(f.ICPMatch)
			}
			return ""
		}},
		ExportColumn{"phone_e164", "Phone (international)", func(l *models.Lead) string {
			if p := l.Site.PhoneCheck; p != nil && p.Valid {
				return p.E164
			}
			return ""
		}},
		ExportColumn{"phone_type", "Phone type", func(l *models.Lead) string {
			if p := l.Site.PhoneCheck; p != nil && p.Valid {
				return p.LineType
			}
			return ""
		}},
		ExportColumn{"email_confidence", "Email confidence", func(l *models.Lead) string {
			if l.Email == "" {
				return ""
			}
			status := ""
			if e := primaryEmail(l); e != nil {
				status = e.Status
			}
			return EmailConfidence(status, false)
		}},
		ExportColumn{"email_kind", "Email kind", func(l *models.Lead) string { return EmailKind(l.Email, "", "") }},
		ExportColumn{"source_url", "Found at (page)", leadSource},
		ExportColumn{"found_at", "Found on", func(l *models.Lead) string {
			if l.EnrichedAt != nil {
				return stamp(l.EnrichedAt)
			}
			return stamp(&l.FirstSeenAt)
		}},
	)
}

func valueOf(fields []struct {
	key   string
	value func(l *models.Lead) string
}, key string, l *models.Lead) string {
	for _, f := range fields {
		if f.key == key {
			return f.value(l)
		}
	}
	return ""
}
