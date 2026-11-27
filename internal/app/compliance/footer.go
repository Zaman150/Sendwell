package compliance

import (
	"html"
	"net/url"
	"strings"

	"github.com/warmbly/warmbly/internal/models"
)

// genericTLDs carry no country, so their readers get the workspace's default language.
var genericTLDs = map[string]bool{
	"com": true, "net": true, "org": true, "eu": true, "io": true, "co": true, "ai": true, "app": true, "dev": true,
	"info": true, "biz": true, "shop": true, "store": true, "online": true, "site": true, "tech": true, "me": true,
	"tv": true, "cc": true, "xyz": true, "email": true, "agency": true, "studio": true, "design": true, "nu": true,
}

// RecipientLanguage is the footer language for one recipient: the contact's
// language field when set, Dutch for .nl and .be, English for other country
// domains, and the workspace default otherwise.
func RecipientLanguage(s models.ComplianceSettings, email, language string) string {
	switch l := strings.ToLower(strings.TrimSpace(language)); l {
	case "nl", "en":
		return l
	}
	tld := ""
	if at := strings.LastIndex(email, "@"); at >= 0 {
		domain := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(email[at+1:]), "."))
		if dot := strings.LastIndex(domain, "."); dot >= 0 {
			tld = domain[dot+1:]
		}
	}
	switch {
	case tld == "nl" || tld == "be":
		return "nl"
	case len(tld) == 2 && !genericTLDs[tld]:
		return "en"
	}
	return workspaceLanguage(s)
}

func workspaceLanguage(s models.ComplianceSettings) string {
	if s.Language == "en" {
		return "en"
	}
	return "nl"
}

// ForRecipient is the settings as one reader sees them: in their language,
// with the workspace's own data-source wording only for readers of the
// workspace's language.
func ForRecipient(s models.ComplianceSettings, lang string) models.ComplianceSettings {
	out := s
	if lang != "nl" && lang != "en" {
		lang = workspaceLanguage(s)
	}
	if lang != workspaceLanguage(s) {
		out.DataSourceText = ""
	}
	out.Language = lang
	return out
}

// IdentityLine is the sender identity as one line:
// "Kindwell Solutions B.V. · Herengracht 1, 1015 BA Amsterdam · KvK 12345678".
func IdentityLine(s models.ComplianceSettings) string {
	name := strings.TrimSpace(s.CompanyName)
	if name == "" {
		return ""
	}
	if f := strings.TrimSpace(s.LegalForm); f != "" && !strings.HasSuffix(strings.ToLower(name), strings.ToLower(f)) {
		name += " " + f
	}
	parts := []string{name}
	place := strings.TrimSpace(strings.TrimSpace(s.Postcode) + " " + strings.TrimSpace(s.City))
	addr := strings.TrimSpace(s.AddressLine)
	switch {
	case addr != "" && place != "":
		addr += ", " + place
	case place != "":
		addr = place
	}
	if c := strings.ToUpper(strings.TrimSpace(s.Country)); addr != "" && c != "" && c != "NL" {
		addr += ", " + c
	}
	if addr != "" {
		parts = append(parts, addr)
	}
	if kvk := strings.TrimSpace(s.KvKNumber); kvk != "" {
		label := "KvK"
		if c := strings.ToUpper(strings.TrimSpace(s.Country)); c != "" && c != "NL" {
			label = "Reg."
			if s.Language == "nl" {
				label = "Reg.nr."
			}
		}
		parts = append(parts, label+" "+kvk)
	}
	if vat := strings.TrimSpace(s.VATNumber); vat != "" {
		label := "VAT"
		if s.Language == "nl" {
			label = "btw"
		}
		parts = append(parts, label+" "+vat)
	}
	return strings.Join(parts, " · ")
}

// shortSource names where a contact was found: a web address becomes its host
// without "www.", anything else is kept as written.
func shortSource(source string) string {
	src := strings.TrimSpace(source)
	if src == "" {
		return ""
	}
	raw := src
	if !strings.Contains(raw, "://") && strings.Contains(raw, ".") && !strings.Contains(raw, " ") {
		raw = "https://" + raw
	}
	if u, err := url.Parse(raw); err == nil && u.Hostname() != "" && strings.Contains(u.Hostname(), ".") {
		return strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	}
	if len(src) > 80 {
		return ""
	}
	return src
}

// SourceLine is the data-source sentence for a contact found on source, or ""
// when the workspace turned it off.
func SourceLine(s models.ComplianceSettings, source string) string {
	if !s.DataSourceEnabled {
		return ""
	}
	text := strings.TrimSpace(s.DataSourceText)
	fallback := "uw bedrijfswebsite"
	if s.Language == "en" {
		fallback = "your company website"
	}
	if text == "" {
		text = models.DefaultDataSourceTextNL
		if s.Language == "en" {
			text = models.DefaultDataSourceTextEN
		}
	}
	where := shortSource(source)
	if where == "" {
		where = fallback
	}
	return strings.ReplaceAll(text, "{source}", where)
}

func privacyLabel(s models.ComplianceSettings) string {
	if s.Language == "en" {
		return "Privacy policy"
	}
	return "Privacyverklaring"
}

// Footer is the identity and data-source lines as HTML and plain text, placed
// after the signature and above the opt-out line. Both are empty without a
// company name.
func Footer(s models.ComplianceSettings, source string) (string, string) {
	identity := IdentityLine(s)
	if identity == "" {
		return "", ""
	}
	plain := identity
	htmlPart := html.EscapeString(identity)
	if line := SourceLine(s, source); line != "" {
		plain += "\n" + line
		htmlPart += "<br>" + html.EscapeString(line)
		if s.PrivacyPolicyURL != "" {
			plain += " " + privacyLabel(s) + ": " + s.PrivacyPolicyURL
			htmlPart += ` <a href="` + html.EscapeString(s.PrivacyPolicyURL) + `">` + privacyLabel(s) + `</a>`
		}
	}
	return `<p style="font-size:12px;line-height:1.5;color:#6b7280;margin:16px 0 0">` + htmlPart + `</p>`, plain
}
