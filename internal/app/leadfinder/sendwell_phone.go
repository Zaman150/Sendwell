package leadfinder

import (
	"strings"

	"github.com/nyaruka/phonenumbers"

	"github.com/warmbly/warmbly/internal/models"
)

// checkPhone parses a number offline, the way PhoneInfoga's local scan does:
// valid or not, E.164, country and line type. country is the lead's ISO code,
// used when the number has no +prefix. ok is false when there is no number.
func checkPhone(raw, country string) (models.LeadPhoneCheck, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return models.LeadPhoneCheck{}, false
	}
	region := strings.ToUpper(strings.TrimSpace(country))
	if len(region) != 2 {
		region = "NL"
	}
	num, err := phonenumbers.Parse(raw, region)
	if err != nil {
		return models.LeadPhoneCheck{Number: raw, Valid: false}, true
	}
	out := models.LeadPhoneCheck{
		Number:  raw,
		Valid:   phonenumbers.IsValidNumber(num),
		E164:    phonenumbers.Format(num, phonenumbers.E164),
		Country: phonenumbers.GetRegionCodeForNumber(num),
	}
	switch phonenumbers.GetNumberType(num) {
	case phonenumbers.MOBILE:
		out.LineType = "mobile"
	case phonenumbers.FIXED_LINE:
		out.LineType = "fixed"
	case phonenumbers.FIXED_LINE_OR_MOBILE:
		out.LineType = "fixed_or_mobile"
	case phonenumbers.VOIP:
		out.LineType = "voip"
	case phonenumbers.TOLL_FREE:
		out.LineType = "toll_free"
	case phonenumbers.PREMIUM_RATE:
		out.LineType = "premium"
	case phonenumbers.SHARED_COST, phonenumbers.UAN:
		out.LineType = "business"
	default:
		out.LineType = "unknown"
	}
	return out, true
}

// applyPhoneCheck checks the lead's main number and keeps a normalised copy.
func applyPhoneCheck(l *models.Lead) {
	if pc, ok := checkPhone(l.Phone, l.Country); ok {
		l.Site.PhoneCheck = &pc
	}
}
