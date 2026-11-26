package tmplvars

import (
	"regexp"
	"strconv"
	"strings"
)

// fallbackShorthand matches {{field|text}}: a field or alias, a pipe, and a plain fallback.
var fallbackShorthand = regexp.MustCompile(`\{\{\s*(\.?[A-Za-z][A-Za-z0-9_]*)\s*\|\s*([^{}|"\x60()$]+?)\s*\}\}`)

// ExpandFallbacks rewrites the {{firstName|there}} shorthand into {{firstName | default "there"}}.
// A right-hand side that is a function or keyword is a real pipeline and is left alone.
func ExpandFallbacks(src string) string {
	if !strings.Contains(src, "|") || !strings.Contains(src, "{{") {
		return src
	}
	return fallbackShorthand.ReplaceAllStringFunc(src, func(action string) string {
		m := fallbackShorthand.FindStringSubmatch(action)
		field, fallback := m[1], strings.TrimSpace(m[2])
		head := strings.Fields(fallback)[0]
		if isFunc(head) || keywords[head] || strings.HasPrefix(fallback, ".") {
			return action
		}
		if !strings.HasPrefix(field, ".") {
			if _, alias := topNames[field]; !alias {
				return action
			}
		}
		return "{{" + field + " | default " + strconv.Quote(fallback) + "}}"
	})
}
