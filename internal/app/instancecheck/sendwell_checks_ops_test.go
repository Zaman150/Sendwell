package instancecheck

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestFailedSendsFindingThresholds(t *testing.T) {
	for _, tc := range []struct {
		failed, sent int
		want         Severity
	}{
		{4, 0, ""},
		{5, 100, ""},
		{12, 100, SeverityWarning},
		{50, 40, SeverityError},
	} {
		f := failedSendsFinding(tc.failed, tc.sent)
		got := Severity("")
		if f != nil {
			got = f.Severity
		}
		if got != tc.want {
			t.Errorf("%d failed of %d: got %q, want %q", tc.failed, tc.failed+tc.sent, got, tc.want)
		}
	}
}

func TestRspamdCheck(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/ping" {
			_, _ = w.Write([]byte("pong\r\n"))
			return
		}
		http.NotFound(w, r)
	}))
	defer up.Close()
	t.Setenv("RSPAMD_URL", "")
	if checkRspamd(t.Context(), Deps{}, Input{}) != nil {
		t.Fatal("no RSPAMD_URL, no finding")
	}
	t.Setenv("RSPAMD_URL", up.URL+"/")
	if f := checkRspamd(t.Context(), Deps{}, Input{}); f != nil {
		t.Fatalf("a ponging Rspamd was reported: %+v", f)
	}
	up.Close()
	if f := checkRspamd(t.Context(), Deps{}, Input{}); f == nil || !strings.Contains(f.Message, "--profile rspamd") {
		t.Fatalf("a dead Rspamd was not reported: %+v", f)
	}
}

func TestOllamaCheck(t *testing.T) {
	tags := `{"models":[{"name":"qwen2.5:3b"},{"name":"llama3.1:latest"}]}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/tags" {
			_, _ = w.Write([]byte(tags))
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()
	t.Setenv("AI_PROVIDER", "")
	t.Setenv("AI_API_KEY", "")
	t.Setenv("AI_BASE_URL", srv.URL+"/v1")
	for model, wantFinding := range map[string]bool{"qwen2.5:3b": false, "llama3.1": false, "mistral": true} {
		t.Setenv("AI_MODEL", model)
		f := checkOllama(t.Context(), Deps{}, Input{})
		if (f != nil) != wantFinding {
			t.Errorf("model %s: finding %+v", model, f)
		}
		if f != nil && !strings.Contains(f.Message, "ollama pull "+model) {
			t.Errorf("model %s: the fix is not named: %s", model, f.Message)
		}
	}
	t.Setenv("AI_API_KEY", "sk-hosted")
	if checkOllama(t.Context(), Deps{}, Input{}) != nil {
		t.Fatal("a hosted provider is not an Ollama install")
	}
	t.Setenv("AI_PROVIDER", "ollama")
	t.Setenv("AI_MODEL", "qwen2.5:3b")
	srv.Close()
	if f := checkOllama(t.Context(), Deps{}, Input{}); f == nil || f.Title != "Ollama is not answering" {
		t.Fatalf("a dead Ollama was not reported: %+v", f)
	}
}

func TestAPIPublicURLCheck(t *testing.T) {
	for raw, wantTitle := range map[string]string{
		"":                             "API_PUBLIC_URL is not set",
		"http://localhost:8080":        "",
		"http://api.example.com":       "API_PUBLIC_URL is not https",
		"https://10.0.0.5":             "API_PUBLIC_URL points at a private address",
		"https://nothing-here.invalid": "API_PUBLIC_URL does not resolve",
	} {
		t.Setenv("API_PUBLIC_URL", raw)
		f := checkAPIPublicURLPublic(t.Context(), Deps{}, Input{})
		got := ""
		if f != nil {
			got = f.Title
		}
		if got != wantTitle {
			t.Errorf("%q: got %q, want %q", raw, got, wantTitle)
		}
	}
}

func TestTrackingHTTPSSkipsWhatItCannotJudge(t *testing.T) {
	for _, domain := range []string{"", "localhost:3000", "https://track.example.com"} {
		t.Setenv("TRACKING_DOMAIN", domain)
		if f := checkTrackingHTTPS(t.Context(), Deps{}, Input{}); f != nil {
			t.Errorf("%q reported %+v", domain, f)
		}
	}
}
