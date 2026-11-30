package leadfinder

import (
	"regexp"
	"strings"

	"github.com/warmbly/warmbly/internal/models"
	"github.com/warmbly/warmbly/internal/pkg/generation"
	"github.com/warmbly/warmbly/internal/pkg/phonecheck"
)

// checkPhone parses a number offline; see phonecheck.Check.
func checkPhone(raw, country string) (models.LeadPhoneCheck, bool) {
	return phonecheck.Check(raw, country)
}

// applyPhoneCheck checks the lead's main number.
func applyPhoneCheck(l *models.Lead) { phonecheck.Fill(l) }

// phoneLike is a run of digits, spaces and separators a phone number is written as.
var phoneLike = regexp.MustCompile(`\+?\(?\d[\d\s().\-/]{7,18}\d`)

// phoneFromResults is a valid number for the business shown in search results
// about it: a result whose title or snippet names the business, and a number
// in it that is valid for the business's country.
func phoneFromResults(results []generation.SearchResult, l *models.Lead) string {
	tokens := nameTokens(l.Name)
	if len(tokens) == 0 {
		return ""
	}
	key := tokens[0]
	for _, r := range results {
		text := r.Title + " " + r.Snippet
		if !strings.Contains(folded(text), key) {
			continue
		}
		for _, m := range phoneLike.FindAllString(r.Snippet, 5) {
			if pc, ok := checkPhone(m, l.Country); ok && pc.Valid && pc.LineType != "premium" {
				return strings.TrimSpace(m)
			}
		}
	}
	return ""
}
