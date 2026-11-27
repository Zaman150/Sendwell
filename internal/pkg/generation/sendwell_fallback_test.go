package generation

import (
	"context"
	"errors"
	"testing"
)

type fakeProvider struct {
	Provider
	name, model string
	err         error
	gotModel    string
	calls       int
}

func (f *fakeProvider) ModelForTier(bool) string { return f.model }
func (f *fakeProvider) Name() string             { return f.name }
func (f *fakeProvider) IsLocal() bool            { return f.name == "local" }
func (f *fakeProvider) Complete(_ context.Context, req CompletionRequest) (*WritingResult, error) {
	f.calls++
	f.gotModel = req.Model
	if f.err != nil {
		return nil, f.err
	}
	return &WritingResult{Text: f.name}, nil
}

func TestFallbackAnswersWhenPrimaryFails(t *testing.T) {
	local := &fakeProvider{name: "local", model: "qwen2.5:3b", err: errors.New("connection refused")}
	hosted := &fakeProvider{name: "hosted", model: "gpt-mini"}
	p := WithFallback(local, hosted)
	res, err := p.Complete(context.Background(), CompletionRequest{Model: p.ModelForTier(true)})
	if err != nil || res.Text != "hosted" || hosted.gotModel != "gpt-mini" {
		t.Fatalf("res %+v err %v model %q", res, err, hosted.gotModel)
	}
	if !p.IsLocal() || p.Name() != "local" {
		t.Fatal("wrapper must report the primary")
	}
	local.err = nil
	hosted.calls = 0
	if res, _ := p.Complete(context.Background(), CompletionRequest{}); res.Text != "local" || hosted.calls != 0 {
		t.Fatal("fallback called while the primary works")
	}
}

func TestFallbackNotUsedForCancelOrApproval(t *testing.T) {
	local := &fakeProvider{name: "local", err: ErrApprovalRequired}
	hosted := &fakeProvider{name: "hosted"}
	p := WithFallback(local, hosted)
	if _, err := p.Complete(context.Background(), CompletionRequest{}); !errors.Is(err, ErrApprovalRequired) || hosted.calls != 0 {
		t.Fatal("approval pause sent to the fallback")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	local.err = context.Canceled
	if _, err := p.Complete(ctx, CompletionRequest{}); err == nil || hosted.calls != 0 {
		t.Fatal("cancelled call sent to the fallback")
	}
}

func TestFallbackStreams(t *testing.T) {
	local := &fakeProvider{name: "local", err: errors.New("down")}
	hosted := &fakeProvider{name: "hosted"}
	p := WithFallback(local, hosted).(StreamCompleter)
	var got string
	if _, err := p.CompleteStream(context.Background(), CompletionRequest{}, func(d string) { got += d }); err != nil || got != "hosted" {
		t.Fatalf("stream got %q %v", got, err)
	}
}

func TestDefaultProviderName(t *testing.T) {
	if DefaultProviderName("", "") != "ollama" || DefaultProviderName("", "sk-x") != "openai" || DefaultProviderName(" Groq ", "") != "groq" {
		t.Fatal("default provider")
	}
	if WithFallback(nil, nil) != nil {
		t.Fatal("nil providers")
	}
	if FallbackFromEnv(&fakeProvider{}, nil, func(string) string { return "" }).(*fakeProvider) == nil {
		t.Fatal("no fallback configured should return the primary")
	}
}
