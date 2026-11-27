package handler

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/warmbly/warmbly/internal/app/aitools"
)

// Sendwell: every tool that changes data asks for confirmation over MCP. The
// first call returns what would happen and a one-time token; only a second
// call with the same arguments and "confirm": "<token>" runs it.

const (
	mcpConfirmField = "confirm"
	mcpConfirmTTL   = 10 * time.Minute
)

var (
	mcpConfirmKeyOnce sync.Once
	mcpConfirmKey     []byte
	mcpConfirmUsed    sync.Map // token -> expiry
)

func confirmKey() []byte {
	mcpConfirmKeyOnce.Do(func() {
		if s := os.Getenv("AUTH_SECRET"); len(s) >= 32 {
			mac := hmac.New(sha256.New, []byte(s))
			mac.Write([]byte("sendwell-mcp-confirm"))
			mcpConfirmKey = mac.Sum(nil)
			return
		}
		mcpConfirmKey = make([]byte, 32)
		_, _ = rand.Read(mcpConfirmKey)
	})
	return mcpConfirmKey
}

// splitConfirm removes the confirm field from a tool's arguments and returns
// the canonical arguments (keys sorted) and the token, if any.
func splitConfirm(args json.RawMessage) (canonical []byte, token string, err error) {
	var m map[string]json.RawMessage
	if len(args) == 0 || string(args) == "null" {
		m = map[string]json.RawMessage{}
	} else if err := json.Unmarshal(args, &m); err != nil {
		return nil, "", err
	}
	if raw, ok := m[mcpConfirmField]; ok {
		_ = json.Unmarshal(raw, &token)
		delete(m, mcpConfirmField)
	}
	canonical, err = json.Marshal(m)
	return canonical, token, err
}

func confirmSubject(inv aitools.Invocation, tool string, canonical []byte) string {
	who := inv.UserID.String()
	if inv.IsAPIKey {
		who = "key:" + who + ":" + strconv.FormatUint(inv.APIPerms, 10)
	}
	return inv.OrgID.String() + "|" + who + "|" + tool + "|" + string(canonical)
}

func mintConfirm(subject string, now time.Time) string {
	exp := strconv.FormatInt(now.Add(mcpConfirmTTL).Unix(), 10)
	mac := hmac.New(sha256.New, confirmKey())
	mac.Write([]byte(exp + "|" + subject))
	return exp + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// checkConfirm accepts a token minted for exactly this subject, unexpired and unused.
func checkConfirm(subject, token string, now time.Time) bool {
	exp, sig, ok := strings.Cut(token, ".")
	if !ok {
		return false
	}
	unix, err := strconv.ParseInt(exp, 10, 64)
	if err != nil || now.Unix() > unix {
		return false
	}
	mac := hmac.New(sha256.New, confirmKey())
	mac.Write([]byte(exp + "|" + subject))
	want := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(sig), []byte(want)) {
		return false
	}
	if _, used := mcpConfirmUsed.LoadOrStore(token, time.Unix(unix, 0)); used {
		return false
	}
	mcpConfirmUsed.Range(func(k, v any) bool {
		if t, ok := v.(time.Time); ok && now.After(t) {
			mcpConfirmUsed.Delete(k)
		}
		return true
	})
	return true
}

// confirmationNeeded is the text a client gets instead of running a write tool.
func confirmationNeeded(tool, description string, canonical []byte, token string, retry bool) string {
	var b strings.Builder
	if retry {
		b.WriteString("That confirmation token was not valid (expired, used, or for different arguments). ")
	}
	b.WriteString("Confirmation needed: \"" + tool + "\" changes data in Sendwell and has not run.\n")
	if d := strings.TrimSpace(description); d != "" {
		if r := []rune(d); len(r) > 240 {
			d = string(r[:240]) + "..."
		}
		b.WriteString("What it does: " + d + "\n")
	}
	args := string(canonical)
	if len(args) > 1200 {
		args = args[:1200] + "..."
	}
	b.WriteString("Arguments: " + args + "\n")
	b.WriteString("Ask the person to approve this. To run it, call the same tool again with the same arguments plus \"" +
		mcpConfirmField + "\": \"" + token + "\" (valid 10 minutes, once).")
	return b.String()
}

// schemaPrecheck refuses arguments that miss a required field or, where the
// schema forbids extras, name an unknown one, so nobody approves a call that cannot run.
func schemaPrecheck(schema map[string]any, canonical []byte) string {
	var args map[string]json.RawMessage
	if json.Unmarshal(canonical, &args) != nil {
		return "arguments must be a JSON object"
	}
	var required []string
	switch r := schema["required"].(type) {
	case []string:
		required = r
	case []any:
		for _, v := range r {
			if s, ok := v.(string); ok {
				required = append(required, s)
			}
		}
	}
	for _, k := range required {
		if _, ok := args[k]; !ok {
			return "missing required argument \"" + k + "\""
		}
	}
	props, _ := schema["properties"].(map[string]any)
	if extra, ok := schema["additionalProperties"].(bool); ok && !extra && props != nil {
		for k := range args {
			if _, ok := props[k]; !ok {
				return "unknown argument \"" + k + "\""
			}
		}
	}
	return ""
}
