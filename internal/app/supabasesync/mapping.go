package supabasesync

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"net/mail"
	"strconv"
	"strings"
	"time"

	"github.com/warmbly/warmbly/internal/models"
)

// Lead is one row read into contact fields.
type Lead struct {
	Email, FirstName, LastName, Company, Phone, Verdict string
	Domain, LinkedinURL, Socials, Source                string
	ScrapedAt                                           *time.Time
}

// PersonKey is the domain|full name a lead is known by besides its address; empty without a name.
func (l Lead) PersonKey() string {
	name := strings.ToLower(strings.Join(strings.Fields(l.FirstName+" "+l.LastName), " "))
	if name == "" {
		return ""
	}
	domain := strings.ToLower(l.Domain)
	if at := strings.LastIndex(l.Email, "@"); at >= 0 {
		domain = strings.ToLower(l.Email[at+1:])
	}
	return domain + "|" + name
}

// verdicts maps an email_status to the importer's verification vocabulary; anything else is not imported.
func verdict(status string) (string, string) {
	s := strings.ToLower(strings.TrimSpace(status))
	for kind, spellings := range statusValues {
		for _, v := range spellings {
			if s == v {
				switch kind {
				case "valid":
					return kind, "valid"
				case "catch_all":
					return kind, "catch-all"
				default:
					return kind, "unknown"
				}
			}
		}
	}
	return "", ""
}

func text(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(t)
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	case bool:
		if t {
			return "true"
		}
		return "false"
	default:
		b, err := json.Marshal(t)
		if err != nil {
			return ""
		}
		return string(b)
	}
}

// ReadLead turns a row into a lead and the status kind it carries; ok is false for an unusable address.
func ReadLead(row Row, cols models.SupabaseLeadColumns) (lead Lead, kind string, ok bool) {
	cols = cols.WithDefaults()
	addr, err := mail.ParseAddress(text(row[cols.Email]))
	if err != nil || !strings.Contains(addr.Address, "@") {
		return Lead{}, "", false
	}
	kind, v := verdict(text(row[cols.EmailStatus]))
	first, last := splitName(text(row[cols.Name]))
	lead = Lead{
		Email: strings.ToLower(addr.Address), FirstName: first, LastName: last,
		Company: text(row[cols.Company]), Phone: text(row[cols.Phone]), Verdict: v,
		Domain: strings.ToLower(text(row[cols.Domain])), LinkedinURL: text(row[cols.LinkedinURL]),
		Socials: text(row[cols.Socials]), Source: text(row[cols.Source]),
	}
	lead.ScrapedAt = ScrapedAt(row, cols)
	return lead, kind, true
}

// ScrapedAt reads a row's scraped_at in any of the forms Postgres and Supabase write it.
func ScrapedAt(row Row, cols models.SupabaseLeadColumns) *time.Time {
	raw := text(row[cols.WithDefaults().ScrapedAt])
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05.999999", "2006-01-02 15:04:05.999999-07", "2006-01-02"} {
		if t, err := time.Parse(layout, raw); err == nil {
			t = t.UTC()
			return &t
		}
	}
	return nil
}

func splitName(full string) (string, string) {
	parts := strings.Fields(full)
	switch len(parts) {
	case 0:
		return "", ""
	case 1:
		return parts[0], ""
	default:
		return parts[0], strings.Join(parts[1:], " ")
	}
}

// importColumns is the CSV header and where each column goes, in one place so they cannot drift.
var importColumns = []struct {
	header string
	target models.ContactImportColumnTarget
	key    string
}{
	{"email", models.ContactImportTargetEmail, ""},
	{"first_name", models.ContactImportTargetFirstName, ""},
	{"last_name", models.ContactImportTargetLastName, ""},
	{"company", models.ContactImportTargetCompany, ""},
	{"phone", models.ContactImportTargetPhone, ""},
	{"verification_status", models.ContactImportTargetVerificationStatus, ""},
	{"domain", models.ContactImportTargetCustom, "domain"},
	{"linkedin_url", models.ContactImportTargetCustom, "linkedin_url"},
	{"socials", models.ContactImportTargetCustom, "socials"},
	{"source", models.ContactImportTargetCustom, "source"},
	{"scraped_at", models.ContactImportTargetCustom, "scraped_at"},
}

// ImportMapping is the column mapping the importer applies to EncodeCSV's output.
func ImportMapping() []models.ContactImportColumnMapping {
	out := make([]models.ContactImportColumnMapping, len(importColumns))
	for i, c := range importColumns {
		out[i] = models.ContactImportColumnMapping{Index: i, Target: c.target, CustomKey: c.key}
	}
	return out
}

// EncodeCSV writes the leads in the shape ImportMapping describes.
func EncodeCSV(leads []Lead) ([]byte, error) {
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	header := make([]string, len(importColumns))
	for i, c := range importColumns {
		header[i] = c.header
	}
	if err := w.Write(header); err != nil {
		return nil, err
	}
	for _, l := range leads {
		scraped := ""
		if l.ScrapedAt != nil {
			scraped = l.ScrapedAt.Format(time.RFC3339)
		}
		if err := w.Write([]string{l.Email, l.FirstName, l.LastName, l.Company, l.Phone, l.Verdict, l.Domain, l.LinkedinURL, l.Socials, l.Source, scraped}); err != nil {
			return nil, err
		}
	}
	w.Flush()
	return buf.Bytes(), w.Error()
}
