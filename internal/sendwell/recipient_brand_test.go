package sendwell

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/warmbly/warmbly/internal/config"
	"github.com/warmbly/warmbly/internal/models"
	"github.com/warmbly/warmbly/internal/tasks"
)

// recipientGoFiles build what a recipient or a mailbox owner sees: the message
// and its headers, tracked links, the opt-out footer and the unsubscribe page.
var recipientGoFiles = []string{
	"internal/api/handler/unsubscribe.go",
	"internal/api/handler/unsubscribe_i18n.go",
	"internal/app/worker/wmail/send.go",
	"internal/pkg/emsg/emsg.go",
	"internal/pkg/mailhdr/mailhdr.go",
	"internal/tasks/links.go",
	"internal/tasks/template.go",
	"internal/models/advanced_outreach.go",
}

// recipientRustFiles answer a recipient's click, open or unsubscribe directly.
var recipientRustFiles = []string{
	"tracking/src/handlers.rs",
	"tracking/src/unsubscribe.rs",
	"tracking/src/links.rs",
	"tracking/src/abuse.rs",
	"tracking/src/scanners.rs",
}

func repoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("go.mod not found above the test directory")
		}
		dir = parent
	}
}

func mentionsUpstream(s string) bool {
	return strings.Contains(strings.ToLower(s), "warmbly")
}

func TestRecipientGoStringsNameNoUpstreamBrand(t *testing.T) {
	root := repoRoot(t)
	for _, rel := range recipientGoFiles {
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, filepath.Join(root, rel), nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatalf("%s: %v", rel, err)
		}
		imports := map[*ast.BasicLit]bool{}
		for _, imp := range file.Imports {
			imports[imp.Path] = true
		}
		ast.Inspect(file, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING || imports[lit] {
				return true
			}
			value, err := strconv.Unquote(lit.Value)
			if err != nil {
				value = lit.Value
			}
			if mentionsUpstream(value) {
				t.Errorf("%s: recipient-facing string names the upstream brand: %s", fset.Position(lit.Pos()), lit.Value)
			}
			return true
		})
	}
}

// rustString matches a Rust string literal, plain or raw, on one line or many.
var rustString = regexp.MustCompile(`(?s)r#".*?"#|"(?:[^"\\]|\\.)*"`)

// rustComment matches a line or doc comment, which never reaches a recipient.
var rustComment = regexp.MustCompile(`(?m)//.*$`)

func TestRecipientRustStringsNameNoUpstreamBrand(t *testing.T) {
	root := repoRoot(t)
	for _, rel := range recipientRustFiles {
		src, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			t.Fatalf("%s: %v", rel, err)
		}
		code := rustComment.ReplaceAllString(string(src), "")
		for _, lit := range rustString.FindAllString(code, -1) {
			if mentionsUpstream(lit) {
				t.Errorf("%s: recipient-facing string names the upstream brand: %s", rel, lit)
			}
		}
	}
}

func TestRecipientDefaultsNameNoUpstreamBrand(t *testing.T) {
	values := map[string]string{
		"warmup folder":    config.WarmupFolderDefault,
		"opt-out footer":   models.DefaultUnsubscribeText,
		"product name":     config.Brand().Name,
		"google app name":  config.GoogleOAuthAppName(),
		"tracking service": "X-Tracking-Service",
	}
	if utm := tasks.CampaignUTM(&models.Campaign{Name: "Guard", UTMTracking: true}); utm != nil {
		values["utm source"] = utm.Source
	}
	for what, v := range values {
		if mentionsUpstream(v) {
			t.Errorf("%s is %q, which names the upstream brand", what, v)
		}
	}
}

func TestProductNameDefaultsToSendwell(t *testing.T) {
	t.Setenv("EMAIL_BRAND_NAME", "")
	if got := config.Brand().Name; got != "Sendwell" {
		t.Fatalf("product name is %q, want Sendwell", got)
	}
	if config.WarmupFolderDefault != "Sendwell" {
		t.Fatalf("warmup folder is %q, want Sendwell", config.WarmupFolderDefault)
	}
}
