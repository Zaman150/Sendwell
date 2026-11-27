package handler

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/warmbly/warmbly/internal/app/aitools"
)

var confirmTokenRe = regexp.MustCompile(`"confirm": "([^"]+)"`)

// confirmToken pulls the token out of a confirmation-needed result text.
func confirmToken(t *testing.T, text string) string {
	t.Helper()
	m := confirmTokenRe.FindStringSubmatch(text)
	if m == nil {
		t.Fatalf("no confirmation token in %q", text)
	}
	return m[1]
}

func TestConfirmTokenRules(t *testing.T) {
	inv := aitools.Invocation{OrgID: uuid.New(), UserID: uuid.New(), IsAPIKey: true, APIPerms: 7}
	canonical, _, err := splitConfirm(json.RawMessage(`{"b":1,"a":"x"}`))
	if err != nil || string(canonical) != `{"a":"x","b":1}` {
		t.Fatalf("canonical %s %v", canonical, err)
	}
	now := time.Now()
	subject := confirmSubject(inv, "create_deal", canonical)
	tok := mintConfirm(subject, now)
	other := confirmSubject(inv, "create_deal", []byte(`{"a":"y","b":1}`))
	if checkConfirm(other, tok, now) {
		t.Fatal("token accepted for different arguments")
	}
	if checkConfirm(subject, tok, now.Add(11*time.Minute)) {
		t.Fatal("expired token accepted")
	}
	if !checkConfirm(subject, tok, now) {
		t.Fatal("valid token refused")
	}
	if checkConfirm(subject, tok, now) {
		t.Fatal("token accepted twice")
	}
	stripped, got, _ := splitConfirm(json.RawMessage(`{"a":"x","confirm":"abc"}`))
	if got != "abc" || strings.Contains(string(stripped), "confirm") {
		t.Fatalf("confirm not stripped: %s %s", stripped, got)
	}
	if !strings.Contains(confirmationNeeded("create_deal", "Create a deal", canonical, tok, false), `"confirm": "`+tok+`"`) {
		t.Fatal("confirmation text must carry the token")
	}
}

func TestSchemaPrecheckStopsCallsThatCannotRun(t *testing.T) {
	schema := map[string]any{
		"type":                 "object",
		"properties":           map[string]any{"contact_id": map[string]any{}, "category_id": map[string]any{}},
		"required":             []string{"contact_id", "category_id"},
		"additionalProperties": false,
	}
	for args, want := range map[string]string{
		`{"contact_id":"a","category_id":"b"}`:           "",
		`{"contact_id":"a"}`:                             `missing required argument "category_id"`,
		`{"contact_id":"a","category_id":"b","tag":"x"}`: `unknown argument "tag"`,
		`[1]`: "arguments must be a JSON object",
	} {
		if got := schemaPrecheck(schema, []byte(args)); got != want {
			t.Fatalf("%s: got %q, want %q", args, got, want)
		}
	}
	if got := schemaPrecheck(map[string]any{"required": []any{"x"}}, []byte(`{"x":1,"y":2}`)); got != "" {
		t.Fatalf("open schema refused extras: %q", got)
	}
}
