package leadfinder

import (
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
