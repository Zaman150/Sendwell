// Package phonecheck parses a phone number offline, the way PhoneInfoga's
// local scan does: valid or not, E.164, country and line type.
package phonecheck

import (
	"strings"

	"github.com/nyaruka/phonenumbers"

	"github.com/warmbly/warmbly/internal/models"
)

// Check parses raw; country is the ISO code used when the number has no
// +prefix. ok is false when there is no number.
func Check(raw, country string) (models.LeadPhoneCheck, bool) {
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

// Fill sets a lead's phone check from its number when it has none, or when
// the number changed since it was checked.
func Fill(l *models.Lead) {
	if l.Phone == "" || (l.Site.PhoneCheck != nil && l.Site.PhoneCheck.Number == l.Phone) {
		return
	}
	if pc, ok := Check(l.Phone, l.Country); ok {
		l.Site.PhoneCheck = &pc
	}
}
