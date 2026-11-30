package leadfinder

import (
	"sort"
	"strings"
)

// Country is one entry of the country picker a location-free search offers.
type Country struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

// countryNames is ISO 3166-1 alpha-2 to English name for the countries the
// picker offers and the directory import recognises.
var countryNames = map[string]string{
	"AE": "United Arab Emirates", "AR": "Argentina", "AT": "Austria", "AU": "Australia", "BD": "Bangladesh", "BE": "Belgium",
	"BG": "Bulgaria", "BR": "Brazil", "CA": "Canada", "CH": "Switzerland", "CL": "Chile", "CN": "China", "CO": "Colombia",
	"CY": "Cyprus", "CZ": "Czechia", "DE": "Germany", "DK": "Denmark", "EE": "Estonia", "EG": "Egypt", "ES": "Spain",
	"FI": "Finland", "FR": "France", "GB": "United Kingdom", "GR": "Greece", "HK": "Hong Kong", "HR": "Croatia",
	"HU": "Hungary", "ID": "Indonesia", "IE": "Ireland", "IL": "Israel", "IN": "India", "IS": "Iceland", "IT": "Italy",
	"JP": "Japan", "KE": "Kenya", "KR": "South Korea", "LT": "Lithuania", "LU": "Luxembourg", "LV": "Latvia",
	"MA": "Morocco", "MT": "Malta", "MX": "Mexico", "MY": "Malaysia", "NG": "Nigeria", "NL": "Netherlands", "NO": "Norway",
	"NZ": "New Zealand", "PE": "Peru", "PH": "Philippines", "PK": "Pakistan", "PL": "Poland", "PT": "Portugal",
	"QA": "Qatar", "RO": "Romania", "RS": "Serbia", "SA": "Saudi Arabia", "SE": "Sweden", "SG": "Singapore",
	"SI": "Slovenia", "SK": "Slovakia", "TH": "Thailand", "TR": "Turkey", "TW": "Taiwan", "UA": "Ukraine",
	"US": "United States", "VN": "Vietnam", "ZA": "South Africa",
}

// countryAliases are other spellings of a country seen in datasets and place labels.
var countryAliases = map[string]string{
	"nederland": "NL", "the netherlands": "NL", "holland": "NL", "belgië": "BE", "belgie": "BE", "belgique": "BE",
	"deutschland": "DE", "uk": "GB", "great britain": "GB", "england": "GB", "scotland": "GB", "wales": "GB",
	"usa": "US", "united states of america": "US", "españa": "ES", "italia": "IT", "österreich": "AT", "schweiz": "CH",
	"suisse": "CH", "polska": "PL", "sverige": "SE", "danmark": "DK", "norge": "NO", "suomi": "FI", "czech republic": "CZ",
	"korea, republic of": "KR", "türkiye": "TR", "russia": "", "viet nam": "VN", "uae": "AE",
}

// Countries is the picker's list, by name.
func Countries() []Country {
	out := make([]Country, 0, len(countryNames))
	for code, name := range countryNames {
		out = append(out, Country{Code: code, Name: name})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// CountryCode reads a country name or code ("netherlands", "NL", "Nederland"); empty when unknown.
func CountryCode(s string) string {
	s = strings.TrimSpace(s)
	if len(s) == 2 {
		if _, ok := countryNames[strings.ToUpper(s)]; ok {
			return strings.ToUpper(s)
		}
	}
	low := strings.ToLower(s)
	if c, ok := countryAliases[low]; ok {
		return c
	}
	for code, name := range countryNames {
		if strings.ToLower(name) == low {
			return code
		}
	}
	return ""
}

// CountryName is the English name for an ISO code, or the code itself.
func CountryName(code string) string {
	if n, ok := countryNames[strings.ToUpper(code)]; ok {
		return n
	}
	return code
}
