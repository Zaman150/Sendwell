package inboxtag

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/warmbly/warmbly/internal/repository"
)

type lateRepo struct {
	repository.InboxTagRepository
	calls, readyAfter int
}

func (r *lateRepo) GetByMessageID(context.Context, uuid.UUID, string) (*repository.InboxTagResult, error) {
	r.calls++
	if r.calls < r.readyAfter {
		return nil, nil
	}
	return &repository.InboxTagResult{Kind: KindHumanReply, KindConfidence: 1, Intent: IntentOptOut, IntentConfidence: 1}, nil
}

func TestDraftWaitsForTagging(t *testing.T) {
	repo := &lateRepo{readyAfter: 2}
	g := NewDraftGate(repo)
	ok, why := g.ShouldDraftAfterTagging(context.Background(), uuid.New(), "m1", 10*time.Second)
	if ok || why == "" || repo.calls != 2 {
		t.Fatalf("ok %v why %q calls %d: an opt-out tagged late must not be drafted", ok, why, repo.calls)
	}
	never := &lateRepo{readyAfter: 1 << 30}
	if ok, _ := NewDraftGate(never).ShouldDraftAfterTagging(context.Background(), uuid.New(), "m2", time.Second); !ok {
		t.Fatal("no verdict within the wait should fall back to drafting")
	}
}
