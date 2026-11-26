package tmplvars

import (
	"strings"
	"testing"
)

func TestExpandFallbacksRewritesTheShorthand(t *testing.T) {
	cases := map[string]string{
		"{{firstName|there}}":                       `{{firstName | default "there"}}`,
		"Hi {{ firstName | there }},":               `Hi {{firstName | default "there"}},`,
		"{{.FirstName|there}}":                      `{{.FirstName | default "there"}}`,
		"{{company|your team}}":                     `{{company | default "your team"}}`,
		"{{first_name|daar}} en {{company|jullie}}": `{{first_name | default "daar"}} en {{company | default "jullie"}}`,
	}
	for in, want := range cases {
		if got := ExpandFallbacks(in); got != want {
			t.Errorf("ExpandFallbacks(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestExpandFallbacksLeavesRealPipelinesAlone(t *testing.T) {
	for _, in := range []string{
		`{{.FirstName | default "there"}}`,
		`{{.Company | upper}}`,
		`{{firstName | title}}`,
		`{{notAField|there}}`,
		`{Hi|Hey} {{firstName}}`,
		`no actions here | at all`,
	} {
		if got := ExpandFallbacks(in); got != in {
			t.Errorf("ExpandFallbacks(%q) changed it to %q", in, got)
		}
	}
}

func TestShorthandRendersAndStoresAsTheLongForm(t *testing.T) {
	src := "Hi {{firstName|there}},"
	if err := Check(src); err != nil {
		t.Fatalf("Check refused the shorthand: %v", err)
	}
	normalized, err := Normalize(src)
	if err != nil {
		t.Fatalf("Normalize: %v", err)
	}
	if !strings.Contains(normalized, `.FirstName | default "there"`) {
		t.Fatalf("Normalize = %q, want the default pipeline on .FirstName", normalized)
	}
	if stored := Canonicalize(src); stored != `Hi {{.FirstName | default "there"}},` {
		t.Fatalf("Canonicalize = %q, want the long form an older release renders", stored)
	}
	if refs := References(src); !refs["FirstName"] {
		t.Fatalf("References = %v, want FirstName", refs)
	}
}
