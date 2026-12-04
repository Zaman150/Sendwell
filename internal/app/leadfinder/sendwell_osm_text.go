package leadfinder

import (
	"strings"
	"unicode"
)

// osmStopWords carry no meaning in a typed search.
var osmStopWords = map[string]bool{"and": true, "the": true, "for": true, "near": true, "best": true, "top": true, "with": true, "from": true, "local": true}

// osmKindWords name the kind of business rather than narrowing it, so beside a category they are dropped.
var osmKindWords = map[string]bool{"surgeon": true, "doctor": true, "physician": true, "clinic": true, "practice": true, "office": true,
	"firm": true, "company": true, "companie": true, "service": true, "shop": true, "store": true, "center": true, "centre": true,
	"specialist": true, "provider": true, "agency": true, "studio": true, "business": true, "group": true, "expert": true, "contractor": true}

// osmSynonyms widen a word to the ones businesses name themselves with instead.
var osmSynonyms = [][]string{
	{"cosmetic", "plastic", "aesthetic", "esthetic"},
	{"surgeon", "surgery", "surgical"},
	{"dentist", "dental", "dentistry"},
}

// osmWords are the meaningful words of a typed search, plurals folded.
func osmWords(text string) []string {
	var out []string
	seen := map[string]bool{}
	for _, w := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		if len([]rune(w)) > 4 && strings.HasSuffix(w, "s") && !strings.HasSuffix(w, "ss") {
			w = strings.TrimSuffix(w, "s")
		}
		if len([]rune(w)) < 3 || osmStopWords[w] || seen[w] {
			continue
		}
		seen[w] = true
		out = append(out, w)
	}
	return out
}

// osmWordPattern is a word with its synonyms as one regex alternation.
func osmWordPattern(w string) string {
	alts := []string{w}
	for _, g := range osmSynonyms {
		for _, s := range g {
			if strings.HasPrefix(w, s) {
				alts = g
			}
		}
	}
	out := make([]string, len(alts))
	for i, a := range alts {
		out[i] = regexEscape(a)
	}
	return strings.Join(out, "|")
}

// textFilters are the Overpass filters typed words add, any one matching. Beside a
// category, words restating it are dropped and the rest match the name, medical speciality or
// description; without one, every word has to be in the name or the speciality.
func textFilters(text string, c *Category) []string {
	words := osmWords(text)
	if c == nil {
		if len(words) == 0 {
			if t := strings.TrimSpace(text); t != "" {
				return []string{`["name"~"` + overpassString(regexEscape(t)) + `",i]`}
			}
			return []string{""}
		}
		var name, spec strings.Builder
		for _, w := range words {
			p := overpassString(osmWordPattern(w))
			name.WriteString(`["name"~"` + p + `",i]`)
			spec.WriteString(`["healthcare:speciality"~"` + p + `",i]`)
		}
		return []string{name.String(), spec.String()}
	}
	own := map[string]bool{}
	for _, w := range osmWords(c.Term + " " + c.Label + " " + strings.ReplaceAll(c.ID, "_", " ")) {
		own[w] = true
	}
	var rest, narrow []string
	for _, w := range words {
		if own[w] {
			continue
		}
		rest = append(rest, w)
		if !osmKindWords[w] {
			narrow = append(narrow, w)
		}
	}
	if len(narrow) == 0 {
		narrow = rest
	}
	if len(narrow) == 0 {
		return []string{""}
	}
	alts := make([]string, len(narrow))
	for i, w := range narrow {
		alts[i] = osmWordPattern(w)
	}
	p := overpassString(strings.Join(alts, "|"))
	return []string{`["name"~"` + p + `",i]`, `["healthcare:speciality"~"` + p + `",i]`, `["description"~"` + p + `",i]`}
}
