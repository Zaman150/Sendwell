package generation

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/rs/zerolog/log"
)

// fallbackProvider runs every call on the primary (Sendwell: a local Ollama)
// and repeats it on the fallback (a hosted model) when the primary fails, so
// a stopped or overloaded local model does not stop AI features. Name and
// IsLocal report the primary.
type fallbackProvider struct {
	primary, fallback Provider
}

// WithFallback wraps primary with a fallback; a nil fallback returns primary.
func WithFallback(primary, fallback Provider) Provider {
	if fallback == nil || primary == nil {
		if primary == nil {
			return fallback
		}
		return primary
	}
	return &fallbackProvider{primary: primary, fallback: fallback}
}

// fallbackModel swaps a model id meant for the primary for the fallback's own.
func (f *fallbackProvider) fallbackModel(model string) string {
	if model == "" || model == f.primary.ModelForTier(true) || model == f.primary.ModelForTier(false) {
		return f.fallback.ModelForTier(true)
	}
	return model
}

func (f *fallbackProvider) usable(ctx context.Context, err error) bool {
	if err == nil || ctx.Err() != nil || errors.Is(err, ErrApprovalRequired) {
		return false
	}
	log.Warn().Err(err).Msg("ai: primary model failed; using the fallback")
	return true
}

func (f *fallbackProvider) RunAgent(ctx context.Context, req AgentRequest) (*AgentResult, error) {
	res, err := f.primary.RunAgent(ctx, req)
	if !f.usable(ctx, err) {
		return res, err
	}
	req.Model = f.fallbackModel(req.Model)
	return f.fallback.RunAgent(ctx, req)
}

func (f *fallbackProvider) Complete(ctx context.Context, req CompletionRequest) (*WritingResult, error) {
	res, err := f.primary.Complete(ctx, req)
	if !f.usable(ctx, err) {
		return res, err
	}
	req.Model = f.fallbackModel(req.Model)
	return f.fallback.Complete(ctx, req)
}

// CompleteStream streams from the primary; a primary that fails before writing
// anything is answered whole by the fallback.
func (f *fallbackProvider) CompleteStream(ctx context.Context, req CompletionRequest, onDelta func(string)) (*WritingResult, error) {
	wrote := false
	if s, ok := f.primary.(StreamCompleter); ok {
		res, err := s.CompleteStream(ctx, req, func(d string) {
			wrote = true
			onDelta(d)
		})
		if wrote || !f.usable(ctx, err) {
			return res, err
		}
	} else if res, err := f.primary.Complete(ctx, req); !f.usable(ctx, err) {
		if err == nil && res != nil {
			onDelta(res.Text)
		}
		return res, err
	}
	req.Model = f.fallbackModel(req.Model)
	res, err := f.fallback.Complete(ctx, req)
	if err == nil && res != nil {
		onDelta(res.Text)
	}
	return res, err
}

// GenerateWriting serves the writing assistant from whichever side can.
func (f *fallbackProvider) GenerateWriting(ctx context.Context, model, prompt string, voice VoiceContext) (*WritingResult, error) {
	if w, ok := f.primary.(WritingGenerator); ok {
		res, err := w.GenerateWriting(ctx, model, prompt, voice)
		if !f.usable(ctx, err) {
			return res, err
		}
	}
	if w, ok := f.fallback.(WritingGenerator); ok {
		return w.GenerateWriting(ctx, f.fallbackModel(model), prompt, voice)
	}
	return f.Complete(ctx, WritingRequest(model, prompt, voice))
}

func (f *fallbackProvider) ModelForTier(paid bool) string { return f.primary.ModelForTier(paid) }
func (f *fallbackProvider) Name() string                  { return f.primary.Name() }
func (f *fallbackProvider) IsLocal() bool                 { return f.primary.IsLocal() }

// DefaultProviderName is the preset used when AI_PROVIDER is unset: Ollama
// with no key, OpenAI when a key is given (the upstream behaviour).
func DefaultProviderName(provider, apiKey string) string {
	if p := strings.ToLower(strings.TrimSpace(provider)); p != "" {
		return p
	}
	if strings.TrimSpace(apiKey) == "" {
		return "ollama"
	}
	return "openai"
}

// WithAnthropicKey lets ANTHROPIC_API_KEY alone select Claude: it fills the key
// for AI_PROVIDER=anthropic and picks anthropic when nothing else is set.
func WithAnthropicKey(provider, apiKey, anthropicKey string) (string, string) {
	p := strings.ToLower(strings.TrimSpace(provider))
	if strings.TrimSpace(anthropicKey) == "" || strings.TrimSpace(apiKey) != "" || (p != "" && p != "anthropic") {
		return provider, apiKey
	}
	return "anthropic", anthropicKey
}

// WithGeminiKey lets GEMINI_API_KEY alone select Gemini, like WithAnthropicKey.
func WithGeminiKey(provider, apiKey, geminiKey string) (string, string) {
	p := strings.ToLower(strings.TrimSpace(provider))
	if strings.TrimSpace(geminiKey) == "" || strings.TrimSpace(apiKey) != "" || (p != "" && p != "gemini" && p != "google") {
		return provider, apiKey
	}
	return "gemini", geminiKey
}

// FallbackFromEnv wraps primary with the hosted model named by
// AI_FALLBACK_PROVIDER (with AI_FALLBACK_API_KEY, AI_FALLBACK_BASE_URL and
// AI_FALLBACK_MODEL), or returns primary when none is configured.
func FallbackFromEnv(primary Provider, search SearchClient, getenv func(string) string) Provider {
	name := strings.TrimSpace(getenv("AI_FALLBACK_PROVIDER"))
	if name == "" || primary == nil {
		return primary
	}
	cfg, err := Resolve(ProviderSettings{Provider: name, APIKey: getenv("AI_FALLBACK_API_KEY"),
		BaseURL: getenv("AI_FALLBACK_BASE_URL"), Model: getenv("AI_FALLBACK_MODEL"), Search: search})
	if err != nil {
		log.Warn().Err(err).Msg("ai: fallback misconfigured, not used")
		return primary
	}
	fb, err := NewProvider(cfg)
	if err != nil {
		log.Warn().Err(err).Msg("ai: fallback could not start, not used")
		return primary
	}
	return WithFallback(primary, fb)
}

// localProviderTimeout bounds one call to a local model, which on a CPU-only server is far slower than a hosted API.
const localProviderTimeout = 5 * time.Minute
