package analytics

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/warmbly/warmbly/internal/app/warmupramp"
	"github.com/warmbly/warmbly/internal/models"
	"github.com/warmbly/warmbly/internal/repository"
)

func TestDrawerShowsWhicheverRampHoldsTheMailboxLower(t *testing.T) {
	now := time.Now()
	ramp := warmupramp.NewMailboxRamp{Enabled: true, Steps: []int{5, 10, 20, 30}, StepDays: 7}
	email := &models.Email{ID: uuid.New(), CampaignLimit: 50, CreatedAt: now.Add(-10 * 24 * time.Hour)}
	if n := stricterRampNotice(email, nil, repository.ColdRampState{}, ramp, now); n == nil || n.Ceiling != 10 || n.Source != warmupramp.ColdRampSourceNewMailbox {
		t.Fatalf("fresh mailbox notice = %+v", n)
	}
	graduation := &models.ColdRampInfo{Ceiling: 5, MailboxCap: 50}
	if n := stricterRampNotice(email, graduation, repository.ColdRampState{}, ramp, now); n != graduation {
		t.Fatalf("graduation at 5 is stricter than the schedule at 10: %+v", n)
	}
	email.CreatedAt = now.Add(-60 * 24 * time.Hour)
	if n := stricterRampNotice(email, nil, repository.ColdRampState{}, ramp, now); n != nil {
		t.Fatalf("an old mailbox showed a notice: %+v", n)
	}
}

type poolStub struct{ r models.WarmupPoolReadiness }

func (p poolStub) Readiness(context.Context, string) models.WarmupPoolReadiness { return p.r }

func TestDrawerShowsThePoolOnlyWhileAWarmingMailboxWaits(t *testing.T) {
	start := time.Now().Add(-time.Hour)
	email := &models.Email{ID: uuid.New(), Warmup: &start}
	s := &analyticsService{}
	if s.poolWaiting(t.Context(), email, nil) != nil {
		t.Fatal("no gate wired, yet the drawer showed one")
	}
	s.WireSendwell(nil, poolStub{models.WarmupPoolReadiness{Ready: false, MinMailboxes: 30}})
	if got := s.poolWaiting(t.Context(), email, &models.WarmupHealthInfo{PoolType: "premium"}); got == nil || got.MinMailboxes != 30 {
		t.Fatalf("waiting pool = %+v", got)
	}
	s.WireSendwell(nil, poolStub{models.WarmupPoolReadiness{Ready: true}})
	if s.poolWaiting(t.Context(), email, nil) != nil {
		t.Fatal("an open pool showed a waiting notice")
	}
}
