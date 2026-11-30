package generation

import (
	"context"
	"errors"
)

// ErrNotConfigured is returned by WritingGenerator implementations when no
// provider API key is available. Handlers map this to a clear "AI writing
// assistant is not configured" response instead of a generic 500.
var ErrNotConfigured = errors.New("writing assistant not configured: no provider API key")

// Model ids per tier; callers use ModelForTier rather than hardcoding.
const (
	// OpenAI models. These are the PRIMARY writing/agent models for Warmbly's
	// hosted product (OpenAI-first) and the default for any OpenAI-compatible
	// self-hosted endpoint.
	ModelWritingFreeOpenAI = "gpt-6-luna"
	ModelWritingPaidOpenAI = "gpt-6-luna"

	// Claude models for AI_PROVIDER=anthropic: Haiku for trial orgs, Opus for
	// paid. AI_MODEL, AI_MODEL_TRIAL and AI_MODEL_PAID override them.
	ModelAgentFreeAnthropic = "claude-haiku-5-5"
	ModelAgentPaidAnthropic = "claude-opus-5-5"

	// writingMaxTokens caps a single writing-assistant completion. Generous for
	// an email draft but bounded so a runaway prompt can't burn credits/tokens.
	writingMaxTokens = 1024
)

// WritingResult is the normalized output of a writing-assistant generation,
// regardless of which provider produced it.
type WritingResult struct {
	Text       string
	Model      string
	TokensUsed int
	// InputTokens and OutputTokens split TokensUsed; they are priced apart.
	InputTokens  int
	OutputTokens int
}

// WritingGenerator is the provider-agnostic interface the handler depends on.
// Keeping it behind an interface means a missing API key yields a clear
// ErrNotConfigured at call time, and the provider (Anthropic vs OpenAI
// fallback) can be swapped without touching the handler.
type WritingGenerator interface {
	// GenerateWriting produces assistant text for the given model and prompt,
	// grounded in the org voice profile (product/ICP/house style) plus the
	// caller's optional tone carried in VoiceContext. model is a provider model
	// ID (see ModelForTier).
	GenerateWriting(ctx context.Context, model, prompt string, voice VoiceContext) (*WritingResult, error)

	// ModelForTier returns the model ID this provider should use for the org's
	// tier (paid → stronger model). The handler calls this rather than knowing
	// which concrete provider is active.
	ModelForTier(paid bool) string

	// IsLocal reports whether this is an explicitly free/local backend
	// (AI_FREE). The writing surfaces skip credit charges when true.
	IsLocal() bool
}
