package tasks

import (
	"context"
	"math/rand"
	"time"

	"github.com/rs/zerolog/log"

	"github.com/warmbly/warmbly/internal/models"
)

// WarmupPoolGate is the Sendwell pool minimum; poolgate.Gate satisfies it.
type WarmupPoolGate interface {
	Readiness(ctx context.Context, poolType string) models.WarmupPoolReadiness
}

// SetWarmupPoolGate wires the pool minimum. Nil leaves every pool open.
func (s *tasksService) SetWarmupPoolGate(g WarmupPoolGate) {
	s.poolGate = g
}

// poolWaiting reports whether a new warmup thread must wait for the pool to grow.
func (s *tasksService) poolWaiting(ctx context.Context, poolType string) bool {
	if s.poolGate == nil {
		return false
	}
	r := s.poolGate.Readiness(ctx, poolType)
	if !r.Ready {
		log.Info().Str("pool_type", poolType).Int("mailboxes", r.Makeup.Mailboxes).Int("min_mailboxes", r.MinMailboxes).Strs("missing", r.Missing).Msg("warmup new thread held: pool below its minimum")
	}
	return !r.Ready
}

// poolRecheckTime is when a mailbox waiting for its pool asks again.
func poolRecheckTime() time.Time {
	return time.Now().Add(time.Duration(60+rand.Intn(60)) * time.Minute)
}
