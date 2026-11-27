// Package nlcompliance holds the Dutch and EU cold-email rules Sendwell
// enforces: which legal forms make the recipient a natural person, which
// addresses name a person, and which replies refuse acquisition. The rules are
// a starting point, not legal advice.
package nlcompliance

import (
	"regexp"
	"strings"
	"unicode"

	"github.com/warmbly/warmbly/internal/pkg/mailhost"
)

// naturalPersonForms are Dutch business forms with no legal personality: the
// owners are natural persons, so unsolicited email needs their prior consent.
var naturalPersonForms = map[string]string{
	"eenmanszaak":                           "eenmanszaak",
	"eenmanszaak met meer dan een eigenaar": "eenmanszaak",
	"zzp":                                   "eenmanszaak",
	"zzper":                                 "eenmanszaak",
	"zelfstandige zonder personeel":         "eenmanszaak",
	"sole proprietorship":                   "eenmanszaak",
	"sole trader":                           "eenmanszaak",
	"vof":                                   "vof",
	"vennootschap onder firma":              "vof",
	"general partnership":                   "vof",
	"maatschap":                             "maatschap",
	"cv":                                    "cv",
	"commanditaire vennootschap":            "cv",
	"limited partnership":                   "cv",
}

// companySuffix finds a partnership form written after a company name.
var companySuffix = regexp.MustCompile(`(?i)(?:^|[\s,])(v\.?\s?o\.?\s?f\.?|c\.?\s?v\.?)\s*$`)

// NaturalPersonForm reports the Dutch legal form, if any, that makes the
// recipient a natural person: from an explicit legal form first, else from a
// "VOF" or "CV" written after the company name. An eenmanszaak cannot be told
// from its name, so it is only caught through legalForm.
func NaturalPersonForm(company, legalForm string) (string, bool) {
	if f := normalizeForm(legalForm); f != "" {
		if form, ok := naturalPersonForms[f]; ok {
			return form, true
		}
		return "", false
	}
	if m := companySuffix.FindStringSubmatch(strings.TrimSpace(company)); m != nil {
		if strings.HasPrefix(strings.ToLower(m[1]), "v") {
			return "vof", true
		}
		return "cv", true
	}
	return "", false
}

func normalizeForm(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.NewReplacer(".", "", "'", "", "’", "", "-", " ").Replace(s)
	return strings.Join(strings.Fields(s), " ")
}

// FormLabel is the form as a reader writes it.
func FormLabel(form string) string {
	switch form {
	case "eenmanszaak":
		return "eenmanszaak"
	case "vof":
		return "VOF"
	case "maatschap":
		return "maatschap"
	case "cv":
		return "CV"
	}
	return form
}

// roleLocalparts are shared inboxes that name no person.
var roleLocalparts = map[string]bool{
	"info": true, "contact": true, "hello": true, "hallo": true, "hi": true, "office": true, "kantoor": true,
	"sales": true, "verkoop": true, "support": true, "service": true, "klantenservice": true, "admin": true,
	"administratie": true, "boekhouding": true, "finance": true, "facturen": true, "factuur": true, "billing": true,
	"marketing": true, "team": true, "mail": true, "post": true, "receptie": true, "reception": true, "hr": true,
	"jobs": true, "vacatures": true, "werk": true, "pers": true, "press": true, "media": true, "inkoop": true,
	"purchasing": true, "orders": true, "bestellingen": true, "planning": true, "algemeen": true, "general": true,
	"secretariaat": true, "directie": true, "management": true, "webshop": true, "shop": true,
}

// namedPattern is a localpart shaped like a person's name: "jan", "j.jansen",
// "jan.de.vries", "jan-jansen".
var namedPattern = regexp.MustCompile(`^[a-z]{1,20}(?:[._-][a-z]{1,20}){0,3}$`)

// NamedAddress reports whether an address names a person rather than a
// shared inbox: its localpart carries the contact's first or last name, or is
// shaped like a name and is not a known role address. A named address is
// personal data under the GDPR.
func NamedAddress(email, firstName, lastName string) bool {
	at := strings.LastIndex(email, "@")
	if at <= 0 {
		return false
	}
	local := strings.ToLower(email[:at])
	if plus := strings.IndexByte(local, '+'); plus > 0 {
		local = local[:plus]
	}
	if roleLocalparts[local] {
		return false
	}
	for _, n := range []string{firstName, lastName} {
		for _, part := range strings.FieldsFunc(strings.ToLower(n), func(r rune) bool { return !unicode.IsLetter(r) }) {
			if len(part) >= 3 && strings.Contains(local, part) {
				return true
			}
		}
	}
	return namedPattern.MatchString(local) && strings.ContainsAny(local, "._-")
}

// noAcquisition matches the Dutch "no sales approaches" notice and its usual
// variants, in a signature, an auto-reply or a website footer.
var noAcquisition = regexp.MustCompile(`(?i)(?:` +
	`acquisitie[^!?\n]{0,100}?\b(?:wordt|worden|is|zijn|wordt\s+door\s+ons)?\s*niet\s+(?:op\s+prijs\s+gesteld|gewenst|gewaardeerd|toegestaan|welkom)` +
	`|(?:geen|niet\s+gediend\s+van)\s+(?:commerciële\s+|commerciele\s+|ongevraagde\s+)?acquisitie` +
	`|acquisitie\s+(?:niet\s+gewenst|ongewenst)` +
	`|acquisition\s+(?:is\s+)?not\s+(?:appreciated|welcome)` +
	`)`)

// RefusesAcquisition reports whether text says the organization does not want
// sales approaches ("Acquisitie wordt niet op prijs gesteld").
func RefusesAcquisition(text string) bool {
	return noAcquisition.MatchString(strings.Join(strings.Fields(text), " "))
}

// dutchISPs are Dutch consumer mail domains; a notice from one of them speaks
// for one person, never for everyone on the domain.
var dutchISPs = map[string]bool{
	"ziggo.nl": true, "kpnmail.nl": true, "kpnplanet.nl": true, "planet.nl": true, "hetnet.nl": true, "home.nl": true,
	"xs4all.nl": true, "casema.nl": true, "chello.nl": true, "upcmail.nl": true, "quicknet.nl": true, "zeelandnet.nl": true,
	"telfort.nl": true, "online.nl": true, "tele2.nl": true, "zonnet.nl": true, "freeler.nl": true, "wanadoo.nl": true,
	"orange.nl": true, "versatel.nl": true, "caiway.nl": true, "solcon.nl": true, "kabelfoon.nl": true, "onsbrabantnet.nl": true,
	"live.nl": true, "hotmail.nl": true, "outlook.nl": true, "gmail.nl": true, "yahoo.nl": true, "icloud.nl": true,
}

// SharedMailDomain reports whether a domain is a consumer mail service, where
// one person's notice must never suppress the whole domain.
func SharedMailDomain(domain string) bool {
	d := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(domain), "."))
	return d == "" || dutchISPs[d] || mailhost.SharedProvider(d)
}

// AddressDomain is the domain of an address, lowercased.
func AddressDomain(email string) string {
	at := strings.LastIndex(email, "@")
	if at < 0 || at == len(email)-1 {
		return ""
	}
	return strings.ToLower(strings.TrimSpace(email[at+1:]))
}
