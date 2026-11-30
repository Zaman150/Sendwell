package generation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

// anthropicProvider runs the Provider contract on Claude through the official
// Anthropic Go SDK (AI_PROVIDER=anthropic).
type anthropicProvider struct {
	client     anthropic.Client
	modelTrial string
	modelPaid  string
}

// anthropicTimeout bounds one Messages call; Claude thinks before it answers.
const anthropicTimeout = 3 * time.Minute

// anthropicMinTokens leaves room for thinking, which counts against max_tokens.
const anthropicMinTokens = 16000

func newAnthropicProvider(cfg ProviderConfig) *anthropicProvider {
	return newAnthropicProviderWith(cfg, option.WithAPIKey(cfg.AnthropicAPIKey))
}

func newAnthropicProviderWith(cfg ProviderConfig, opts ...option.RequestOption) *anthropicProvider {
	opts = append([]option.RequestOption{option.WithHTTPClient(&http.Client{Timeout: anthropicTimeout})}, opts...)
	return &anthropicProvider{
		client:     anthropic.NewClient(opts...),
		modelTrial: firstNonEmpty(cfg.AnthropicModelTrial, ModelAgentFreeAnthropic),
		modelPaid:  firstNonEmpty(cfg.AnthropicModelPaid, ModelAgentPaidAnthropic),
	}
}

func (p *anthropicProvider) Name() string { return "anthropic" }

// IsLocal is always false: Claude is a hosted, metered API.
func (p *anthropicProvider) IsLocal() bool { return false }

func (p *anthropicProvider) ModelForTier(paid bool) string {
	if paid {
		return p.modelPaid
	}
	return p.modelTrial
}

// anthropicFallbackModels take the server-side refusal fallback; Haiku has none.
var anthropicFallbackModels = []string{"claude-fable-5-2", "claude-fable-5-1", "claude-opus-5-5", "claude-opus-5", "claude-sonnet-5-5"}

// request builds one Messages call. Sampling parameters are not sent: current
// Claude models refuse them and think adaptively instead.
func (p *anthropicProvider) request(model string, maxTokens int, system string, msgs []anthropic.BetaMessageParam, tools []anthropic.BetaToolUnionParam, effort anthropic.BetaOutputConfigEffort) anthropic.BetaMessageNewParams {
	params := anthropic.BetaMessageNewParams{
		Model:     model,
		MaxTokens: int64(max(maxTokens, anthropicMinTokens)),
		Messages:  msgs,
		Tools:     tools,
	}
	if strings.TrimSpace(system) != "" {
		params.System = []anthropic.BetaTextBlockParam{{Text: system}}
	}
	if effort != "" {
		params.OutputConfig = anthropic.BetaOutputConfigParam{Effort: effort}
	}
	if slices.Contains(anthropicFallbackModels, model) {
		params.Betas = []anthropic.AnthropicBeta{anthropic.AnthropicBetaServerSideFallback2026_07_01}
		params.Fallbacks = anthropic.BetaFallbacksParamOfDefault()
	}
	return params
}

func (p *anthropicProvider) send(ctx context.Context, params anthropic.BetaMessageNewParams) (*anthropic.BetaMessage, error) {
	resp, err := p.client.Beta.Messages.New(ctx, params)
	if err != nil {
		var apiErr *anthropic.Error
		if errors.As(err, &apiErr) {
			return nil, fmt.Errorf("anthropic: status %d: %s", apiErr.StatusCode, apiErr.Error())
		}
		return nil, fmt.Errorf("anthropic: %w", err)
	}
	if resp.StopReason == anthropic.BetaStopReasonRefusal {
		return nil, errors.New("anthropic: the model declined this request")
	}
	return resp, nil
}

// Complete runs a single tool-less completion with an explicit system prompt.
func (p *anthropicProvider) Complete(ctx context.Context, req CompletionRequest) (*WritingResult, error) {
	if p == nil {
		return nil, ErrNotConfigured
	}
	model := firstNonEmpty(req.Model, p.modelTrial)
	msgs := []anthropic.BetaMessageParam{anthropic.NewBetaUserMessage(anthropic.NewBetaTextBlock(req.Prompt))}
	resp, err := p.send(ctx, p.request(model, req.MaxTokens, req.System, msgs, nil, anthropic.BetaOutputConfigEffortLow))
	if err != nil {
		return nil, err
	}
	var sb strings.Builder
	for _, b := range resp.Content {
		if t, ok := b.AsAny().(anthropic.BetaTextBlock); ok {
			sb.WriteString(t.Text)
		}
	}
	text := strings.TrimSpace(sb.String())
	if text == "" {
		return nil, errors.New("anthropic: empty completion")
	}
	in, out := int(resp.Usage.InputTokens), int(resp.Usage.OutputTokens)
	return &WritingResult{Text: text, Model: model, TokensUsed: in + out, InputTokens: in, OutputTokens: out}, nil
}

// GenerateWriting serves the writing assistant from Claude.
func (p *anthropicProvider) GenerateWriting(ctx context.Context, model, prompt string, voice VoiceContext) (*WritingResult, error) {
	return p.Complete(ctx, WritingRequest(model, prompt, voice))
}

// keptBlock is one assistant content block as it is sent back to Claude.
type keptBlock struct {
	Type      string          `json:"type"`
	Text      string          `json:"text,omitempty"`
	Thinking  *string         `json:"thinking,omitempty"`
	Signature string          `json:"signature,omitempty"`
	Data      string          `json:"data,omitempty"`
	ID        string          `json:"id,omitempty"`
	Name      string          `json:"name,omitempty"`
	Input     json.RawMessage `json:"input,omitempty"`
}

// keepContent records an assistant turn's blocks in order, thinking included,
// so the next request in a tool loop hands Claude back exactly what it wrote.
func keepContent(resp *anthropic.BetaMessage) json.RawMessage {
	var out []keptBlock
	for _, b := range resp.Content {
		switch v := b.AsAny().(type) {
		case anthropic.BetaThinkingBlock:
			th := v.Thinking
			out = append(out, keptBlock{Type: "thinking", Thinking: &th, Signature: v.Signature})
		case anthropic.BetaRedactedThinkingBlock:
			out = append(out, keptBlock{Type: "redacted_thinking", Data: v.Data})
		case anthropic.BetaTextBlock:
			out = append(out, keptBlock{Type: "text", Text: v.Text})
		case anthropic.BetaToolUseBlock:
			in, _ := json.Marshal(v.Input)
			out = append(out, keptBlock{Type: "tool_use", ID: v.ID, Name: v.Name, Input: in})
		}
	}
	raw, err := json.Marshal(out)
	if err != nil {
		return nil
	}
	return raw
}

// transcriptToAnthropic converts the provider-agnostic transcript into Claude
// messages, grouping consecutive tool results into one user turn.
func transcriptToAnthropic(msgs []AgentMessage) []anthropic.BetaMessageParam {
	var out []anthropic.BetaMessageParam
	var results []anthropic.BetaContentBlockParamUnion
	flush := func() {
		if len(results) > 0 {
			out = append(out, anthropic.NewBetaUserMessage(results...))
			results = nil
		}
	}
	for _, m := range msgs {
		switch m.Role {
		case "tool":
			results = append(results, anthropic.NewBetaToolResultBlock(m.ToolCallID, m.Content, false))
		case "assistant":
			flush()
			blocks := assistantBlocks(m)
			if len(blocks) > 0 {
				out = append(out, anthropic.BetaMessageParam{OfAssistant: &anthropic.BetaAssistantMessageParam{Content: blocks}})
			}
		default:
			flush()
			out = append(out, anthropic.NewBetaUserMessage(anthropic.NewBetaTextBlock(m.Content)))
		}
	}
	flush()
	return out
}

func assistantBlocks(m AgentMessage) []anthropic.BetaContentBlockParamUnion {
	if len(m.ProviderContent) > 0 {
		var kept []anthropic.BetaContentBlockParamUnion
		if err := json.Unmarshal(m.ProviderContent, &kept); err == nil && len(kept) > 0 {
			return kept
		}
	}
	blocks := make([]anthropic.BetaContentBlockParamUnion, 0, 1+len(m.ToolCalls))
	if strings.TrimSpace(m.Content) != "" {
		blocks = append(blocks, anthropic.NewBetaTextBlock(m.Content))
	}
	for _, tc := range m.ToolCalls {
		var input any = map[string]any{}
		if len(tc.Args) > 0 {
			input = tc.Args
		}
		blocks = append(blocks, anthropic.NewBetaToolUseBlock(tc.ID, input, tc.Name))
	}
	return blocks
}

func antToolsFromDefs(tools []ToolDef) []anthropic.BetaToolUnionParam {
	out := make([]anthropic.BetaToolUnionParam, 0, len(tools))
	for _, t := range tools {
		schema := anthropic.BetaToolInputSchemaParam{ExtraFields: map[string]any{}}
		for k, v := range t.InputSchema {
			switch k {
			case "type":
			case "properties":
				schema.Properties = v
			case "required":
				if req, ok := v.([]string); ok {
					schema.Required = req
				} else {
					schema.ExtraFields[k] = v
				}
			default:
				schema.ExtraFields[k] = v
			}
		}
		tool := anthropic.BetaToolUnionParamOfTool(schema, t.Name)
		if t.Description != "" {
			tool.OfTool.Description = anthropic.String(t.Description)
		}
		out = append(out, tool)
	}
	return out
}

// RunAgent implements the tool-use loop on Claude. Same approval/resume
// contract as the OpenAI provider (see provider.go).
func (p *anthropicProvider) RunAgent(ctx context.Context, req AgentRequest) (*AgentResult, error) {
	model := firstNonEmpty(req.Model, p.modelTrial)
	maxIter := req.MaxIterations
	if maxIter <= 0 {
		maxIter = defaultMaxIterations
	}

	catalog := newToolCatalog(req.Tools, req.Messages)
	allTools, baseSystem := req.Tools, req.System
	if catalog != nil {
		allTools = append(append([]ToolDef(nil), allTools...), catalog.search)
		baseSystem += catalog.instructions()
	}
	byName := make(map[string]ToolDef, len(allTools))
	for _, t := range allTools {
		byName[t.Name] = t
	}

	messages := append([]AgentMessage(nil), req.Messages...)
	result := &AgentResult{Model: model, StopReason: "error"}

	for iter := 0; iter < maxIter; iter++ {
		result.Messages = messages
		if req.PreIteration != nil {
			if err := req.PreIteration(ctx, iter+1); err != nil {
				result.StopReason = "stopped"
				return result, nil
			}
		}
		result.Iterations++
		if req.OnEvent != nil {
			req.OnEvent(AgentEvent{Type: EventIteration, Iteration: result.Iterations})
		}

		available := req.Tools
		if catalog != nil {
			available = catalog.definitions()
		}
		iterationTools, system := antToolsFromDefs(available), baseSystem
		finalTurn := req.ReserveFinalResponse && iter == maxIter-1
		if finalTurn {
			iterationTools = nil
			system += agentFinalResponseInstructions
		}
		resp, err := p.send(ctx, p.request(model, req.MaxTokens, system, transcriptToAnthropic(messages), iterationTools, ""))
		if err != nil {
			return result, err
		}
		in, out := int(resp.Usage.InputTokens), int(resp.Usage.OutputTokens)
		result.TokensUsed += in + out
		result.InputTokens += in
		result.OutputTokens += out

		var text strings.Builder
		var calls []ToolCall
		for _, b := range resp.Content {
			switch v := b.AsAny().(type) {
			case anthropic.BetaTextBlock:
				text.WriteString(v.Text)
			case anthropic.BetaToolUseBlock:
				args, _ := json.Marshal(v.Input)
				calls = append(calls, ToolCall{ID: v.ID, Name: v.Name, Args: args})
			}
		}

		if len(calls) == 0 {
			final := strings.TrimSpace(text.String())
			if final == "" && req.ReserveFinalResponse {
				return result, errors.New("anthropic: empty agent response")
			}
			messages = append(messages, AgentMessage{Role: "assistant", Content: final})
			if req.OnEvent != nil && final != "" {
				req.OnEvent(AgentEvent{Type: EventText, Text: final})
			}
			result.Text = final
			result.Messages = messages
			result.StopReason = "stop"
			if finalTurn {
				result.StopReason = "max_iterations"
			}
			return result, nil
		}
		if finalTurn {
			return result, errors.New("anthropic: unexpected tool call in final response")
		}

		// Approval gate before executing any tool (see OpenAI provider).
		if req.Approve != nil {
			for _, call := range calls {
				tool, ok := byName[call.Name]
				if !ok || tool.Risk == RiskRead {
					continue
				}
				if err := req.Approve(ctx, tool, call); err != nil {
					if errors.Is(err, ErrApprovalRequired) {
						result.Messages = messages
						result.StopReason = "approval_required"
						result.Pending = &PendingToolCall{Call: call, Risk: tool.Risk}
						return result, nil
					}
					return result, err
				}
			}
		}

		messages = append(messages, AgentMessage{Role: "assistant", Content: text.String(), ToolCalls: calls, ProviderContent: keepContent(resp)})
		for _, call := range calls {
			if req.OnEvent != nil {
				req.OnEvent(AgentEvent{Type: EventToolStart, ToolName: call.Name, ToolArgs: call.Args})
			}
			out := execToolShared(ctx, byName, call)
			if req.OnEvent != nil {
				req.OnEvent(AgentEvent{Type: EventToolResult, ToolName: call.Name, ToolResult: out})
			}
			messages = append(messages, AgentMessage{Role: "tool", ToolCallID: call.ID, Content: out})
		}
	}

	result.Messages = messages
	result.StopReason = "max_iterations"
	return result, nil
}

// execToolShared runs one tool handler, returning the result string (or a JSON
// error string). Shared shape with the OpenAI provider's execTool.
func execToolShared(ctx context.Context, byName map[string]ToolDef, call ToolCall) string {
	tool, ok := byName[call.Name]
	if !ok {
		return fmt.Sprintf(`{"error":"unknown tool %q"}`, call.Name)
	}
	out, err := tool.Handler(ctx, call.Args)
	if err != nil {
		b, _ := json.Marshal(map[string]string{"error": err.Error()})
		return string(b)
	}
	return out
}
