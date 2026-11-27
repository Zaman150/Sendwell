package scheduler

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/warmbly/warmbly/internal/app/warmupramp"
	"github.com/warmbly/warmbly/internal/models"
)

// Sendwell: the new-mailbox cold schedule and the warmup pool's opening date.

// capByNewMailbox names the new-mailbox schedule as the clamp that set a cap.
const capByNewMailbox = "new_mailbox_ramp"

// PoolOpenings reports when a warmup pool first met its minimum; poolgate.Gate satisfies it.
type PoolOpenings interface {
	OpenedAt(ctx context.Context, poolType string) *time.Time
}

// WireNewMailboxRamp attaches the instance's new-mailbox schedule. Nil keeps every mailbox at its own cap.
func (s *schedulerService) WireNewMailboxRamp(src warmupramp.NewMailboxRampSource) {
	s.newRamp = src
}

// WirePoolOpenings attaches the pool gate, so warmup ramps count from the pool's opening.
func (s *schedulerService) WirePoolOpenings(p PoolOpenings) {
	s.poolOpenings = p
}

// SendwellAware is the optional capability main uses to attach both.
type SendwellAware interface {
	WireNewMailboxRamp(src warmupramp.NewMailboxRampSource)
	WirePoolOpenings(p PoolOpenings)
}

func (s *schedulerService) newMailboxRamp(ctx context.Context) warmupramp.NewMailboxRamp {
	if s.newRamp == nil {
		return warmupramp.NewMailboxRamp{}
	}
	return s.newRamp.NewMailboxRamp(ctx)
}

// warmupAnchor is when a mailbox's warmup ramp counts from: its own start, or
// its pool's opening when that came later.
func (s *schedulerService) warmupAnchor(ctx context.Context, a *models.Email, poolType string, fallback time.Time) time.Time {
	start := fallback
	if a.Warmup != nil {
		start = *a.Warmup
	}
	if s.poolOpenings == nil || poolType == "" {
		return start
	}
	return warmupramp.PoolAnchor(start, s.poolOpenings.OpenedAt(ctx, poolType))
}

// newMailboxCeiling is the schedule's cap for one mailbox today, never above cur.
func (p *campaignPass) newMailboxCeiling(acct models.Email, cur int, now time.Time) int {
	return p.newRamp.Ceiling(acct.CreatedAt, p.coldRamp[acct.ID].Placements, now, cur)
}

// newMailboxIDs is the never-warmed mailboxes still inside the schedule, whose
// bounces, complaints and placements pause their climb.
func newMailboxIDs(accounts []models.Email, ramp warmupramp.NewMailboxRamp, now time.Time) []uuid.UUID {
	length := ramp.Length()
	if length == 0 {
		return nil
	}
	var ids []uuid.UUID
	for _, a := range accounts {
		if a.Warmup == nil && !a.CreatedAt.IsZero() && now.Sub(a.CreatedAt) < length+warmupramp.LookbackWindow {
			ids = append(ids, a.ID)
		}
	}
	return ids
}
