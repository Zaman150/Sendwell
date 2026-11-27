package analytics

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/warmbly/warmbly/internal/app/warmupramp"
	"github.com/warmbly/warmbly/internal/models"
	"github.com/warmbly/warmbly/internal/repository"
)

// Sendwell: the mailbox drawer shows the new-mailbox schedule and a pool that
// is still below its minimum.

// PoolReadiness is the warmup pool gate; poolgate.Gate satisfies it.
type PoolReadiness interface {
	Readiness(ctx context.Context, poolType string) models.WarmupPoolReadiness
}

type sendwellDeps struct {
	newRamp warmupramp.NewMailboxRampSource
	pool    PoolReadiness
}

// SendwellAware is the optional capability main uses to attach both.
type SendwellAware interface {
	WireSendwell(ramp warmupramp.NewMailboxRampSource, pool PoolReadiness)
}

// WireSendwell attaches the new-mailbox schedule and the pool gate to every status read.
func (s *analyticsService) WireSendwell(ramp warmupramp.NewMailboxRampSource, pool PoolReadiness) {
	s.sendwell = sendwellDeps{newRamp: ramp, pool: pool}
}

func (s *analyticsService) newMailboxRamp(ctx context.Context) warmupramp.NewMailboxRamp {
	if s.sendwell.newRamp == nil {
		return warmupramp.NewMailboxRamp{}
	}
	return s.sendwell.newRamp.NewMailboxRamp(ctx)
}

// freshMailboxIDs is the never-warmed mailboxes the schedule may still hold.
func freshMailboxIDs(emails []models.Email, ramp warmupramp.NewMailboxRamp, now time.Time) []uuid.UUID {
	length := ramp.Length()
	if length == 0 {
		return nil
	}
	var ids []uuid.UUID
	for _, e := range emails {
		if e.Warmup == nil && e.CampaignLimit > 0 && !e.CreatedAt.IsZero() && now.Sub(e.CreatedAt) < length+warmupramp.LookbackWindow {
			ids = append(ids, e.ID)
		}
	}
	return ids
}

// stricterRampNotice is whichever of graduation and the new-mailbox schedule holds the mailbox lower.
func stricterRampNotice(email *models.Email, graduation *models.ColdRampInfo, state repository.ColdRampState, ramp warmupramp.NewMailboxRamp, now time.Time) *models.ColdRampInfo {
	if email.CampaignLimit <= 0 {
		return graduation
	}
	fresh := ramp.Notice(email.CreatedAt, state.Placements, now, email.CampaignLimit)
	if fresh == nil || (graduation != nil && graduation.Ceiling <= fresh.Ceiling) {
		return graduation
	}
	return fresh
}

// poolWaiting is the pool's verdict for a warming mailbox whose pool is below its minimum, else nil.
func (s *analyticsService) poolWaiting(ctx context.Context, email *models.Email, health *models.WarmupHealthInfo) *models.WarmupPoolReadiness {
	if s.sendwell.pool == nil || !email.IsWarmingActive() {
		return nil
	}
	poolType := string(models.WarmupPoolPremium)
	if health != nil && health.PoolType != "" {
		poolType = health.PoolType
	}
	r := s.sendwell.pool.Readiness(ctx, poolType)
	if r.Ready {
		return nil
	}
	return &r
}

// warmupAnchor is when the mailbox's warmup ramp counts from, matching the scheduler.
func (s *analyticsService) warmupAnchor(ctx context.Context, email *models.Email, health *models.WarmupHealthInfo) time.Time {
	start := *email.Warmup
	if s.sendwell.pool == nil {
		return start
	}
	poolType := string(models.WarmupPoolPremium)
	if health != nil && health.PoolType != "" {
		poolType = health.PoolType
	}
	return warmupramp.PoolAnchor(start, s.sendwell.pool.Readiness(ctx, poolType).OpenedAt)
}
