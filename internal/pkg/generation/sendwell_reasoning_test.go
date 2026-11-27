package generation

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestOllamaCallsSwitchReasoningOff(t *testing.T) {
	var effort []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		var body map[string]any
		_ = json.Unmarshal(b, &body)
		e, _ := body["reasoning_effort"].(string)
		effort = append(effort, e)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"{\"intent\":\"question\"}"}}],"usage":{"total_tokens":3}}`))
	}))
	defer srv.Close()

	for _, tc := range []struct {
		provider string
		want     string
	}{
		{"ollama", "none"},
		{"custom", ""},
		{"local", ""},
	} {
		cfg, err := Resolve(ProviderSettings{Provider: tc.provider, APIKey: "k", BaseURL: srv.URL + "/v1", Model: "m"})
		if err != nil {
			t.Fatal(err)
		}
		p, err := NewProvider(cfg)
		if err != nil {
			t.Fatal(err)
		}
		effort = nil
		if _, err := p.(interface {
			Complete(context.Context, CompletionRequest) (*WritingResult, error)
		}).Complete(t.Context(), CompletionRequest{Prompt: "classify"}); err != nil {
			t.Fatalf("%s: %v", tc.provider, err)
		}
		if len(effort) != 1 || effort[0] != tc.want {
			t.Errorf("%s sent reasoning_effort %q, want %q", tc.provider, effort, tc.want)
		}
	}
}

func TestLocalProvidersWaitLongerThanHostedOnes(t *testing.T) {
	local, err := Resolve(ProviderSettings{Provider: "ollama", BaseURL: "http://ollama:11434/v1"})
	if err != nil {
		t.Fatal(err)
	}
	if p := newOpenAIProvider(local); p.http.Timeout != localProviderTimeout {
		t.Fatalf("ollama timeout %v", p.http.Timeout)
	}
	hosted, err := Resolve(ProviderSettings{Provider: "openai", APIKey: "k"})
	if err != nil {
		t.Fatal(err)
	}
	if p := newOpenAIProvider(hosted); p.http.Timeout >= localProviderTimeout {
		t.Fatalf("hosted timeout %v", p.http.Timeout)
	}
}
