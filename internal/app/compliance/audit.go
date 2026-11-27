package compliance

import (
	"encoding/csv"
	"io"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/warmbly/warmbly/internal/models"
	"github.com/warmbly/warmbly/internal/pkg/nlcompliance"
)

// AuditRow is one line of a contact's audit trail.
type AuditRow struct {
	Section string
	Field   string
	Value   string
	At      *time.Time
}

func row(section, field, value string) AuditRow {
	return AuditRow{Section: section, Field: field, Value: value}
}

// AuditRows is one contact's record: what is held and where it came from, the
// legal-form and named-address findings, the verification verdict, any
// suppression, and every event.
func AuditRows(d *models.ContactDetail, events []models.ContactTimelineEvent, now time.Time) []AuditRow {
	if d == nil {
		return nil
	}
	exported := now.UTC()
	rows := []AuditRow{{Section: "export", Field: "generated_at", Value: exported.Format(time.RFC3339), At: &exported}}
	rows = append(rows,
		row("held", "email", d.Email),
		row("held", "first_name", d.FirstName),
		row("held", "last_name", d.LastName),
		row("held", "company", d.Company),
		row("held", "subscribed", strconv.FormatBool(d.Subscribed)),
	)
	keys := make([]string, 0, len(d.CustomFields))
	for k := range d.CustomFields {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		rows = append(rows, row("held", "custom_field."+k, d.CustomFields[k]))
	}

	first := d.FirstSeenAt.UTC()
	rows = append(rows,
		row("origin", "source", string(d.Source)),
		row("origin", "source_detail", d.SourceDetail),
		AuditRow{Section: "origin", Field: "first_seen_at", Value: first.Format(time.RFC3339), At: &first},
	)
	for _, k := range []string{"source", "source_url", "bron", "scraped_at", "found_at"} {
		if v := d.CustomFields[k]; v != "" {
			rows = append(rows, row("origin", k, v))
		}
	}

	if form, ok := nlcompliance.NaturalPersonForm(d.Company, d.CustomFields["legal_form"]); ok {
		rows = append(rows, row("findings", "natural_person", nlcompliance.FormLabel(form)+": not emailed by campaigns"))
	} else {
		rows = append(rows, row("findings", "natural_person", "no"))
	}
	rows = append(rows, row("findings", "named_address", yesNo(nlcompliance.NamedAddress(d.Email, d.FirstName, d.LastName))))

	rows = append(rows, row("verification", "status", d.VerificationStatus))
	if v := d.Verification; v != nil {
		rows = append(rows, row("verification", "confidence", strconv.Itoa(v.Confidence)))
		if v.Provider != "" {
			rows = append(rows, row("verification", "provider", v.Provider))
		}
		if len(v.Reasons) > 0 {
			rows = append(rows, row("verification", "reasons", strings.Join(v.Reasons, "; ")))
		}
	}

	if sup := d.Suppression; sup != nil {
		rows = append(rows, row("suppression", "kind", sup.Kind), row("suppression", "value", sup.Value),
			row("suppression", "reason", sup.Reason), row("suppression", "source", sup.Source))
		if sup.ExpiresAt != nil {
			exp := sup.ExpiresAt.UTC()
			rows = append(rows, AuditRow{Section: "suppression", Field: "expires_at", Value: exp.Format(time.RFC3339), At: &exp})
		}
	} else {
		rows = append(rows, row("suppression", "status", "not suppressed"))
	}

	for _, e := range events {
		at := e.At.UTC()
		rows = append(rows, AuditRow{Section: "event", Field: string(e.Type), Value: eventSummary(e), At: &at})
	}
	return rows
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

func eventSummary(e models.ContactTimelineEvent) string {
	var parts []string
	add := func(label string, v *string) {
		if v != nil && *v != "" {
			parts = append(parts, label+": "+*v)
		}
	}
	add("campaign", e.CampaignName)
	add("step", e.SequenceName)
	add("subject", e.Subject)
	add("mailbox", e.EmailAccountEmail)
	add("reason", e.Reason)
	add("source", e.Source)
	add("cause", e.BounceCause)
	add("intent", e.Intent)
	add("category", e.CategoryTitle)
	add("detail", e.SourceDetail)
	add("form", e.FormName)
	add("note", e.Content)
	return strings.Join(parts, " · ")
}

// csvSafe keeps a spreadsheet from reading a cell as a formula.
func csvSafe(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

// WriteAuditCSV writes the rows with a header line.
func WriteAuditCSV(w io.Writer, rows []AuditRow) error {
	cw := csv.NewWriter(w)
	if err := cw.Write([]string{"section", "field", "value", "at"}); err != nil {
		return err
	}
	for _, r := range rows {
		at := ""
		if r.At != nil {
			at = r.At.Format(time.RFC3339)
		}
		if err := cw.Write([]string{r.Section, r.Field, csvSafe(r.Value), at}); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}
