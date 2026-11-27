// Package poolgate holds new warmup threads until a pool is big and varied
// enough to be worth warming in (Sendwell).
package poolgate

import (
	"context"
	"sync"
	"time"

	"github.com/rs/zerolog/log"

	"github.com/warmbly/warmbly/internal/app/instancesettings"
	"github.com/warmbly/warmbly/internal/models"
	"github.com/warmbly/warmbly/internal/repository"
)

// cacheTTL bounds how stale a verdict may be; a warmup task reads it on every send.
const cacheTTL = time.Minute

// Settings is the part of the settings service the gate reads.
type Settings interface {
	PoolGate(ctx context.Context) instancesettings.WarmupPoolGate
}

// Evaluate is the verdict for one pool's makeup under the instance's minimums.
func Evaluate(poolType string, m models.WarmupPoolMakeup, g instancesettings.WarmupPoolGate) models.WarmupPoolReadiness {
	r := models.WarmupPoolReadiness{
		PoolType:                  poolType,
		Enabled:                   g.Enabled,
		Makeup:                    m,
		MinMailboxes:              g.MinMailboxes,
		MinWorkspaces:             g.MinWorkspaces,
		MinDomains:                g.MinDomains,
		RequireGoogleAndMicrosoft: g.RequireGoogleAndMicrosoft,
	}
	if m.Mailboxes < g.MinMailboxes {
		r.Missing = append(r.Missing, models.PoolGateMissingMailboxes)
	}
	if m.Workspaces < g.MinWorkspaces {
		r.Missing = append(r.Missing, models.PoolGateMissingWorkspaces)
	}
	if m.Domains < g.MinDomains {
		r.Missing = append(r.Missing, models.PoolGateMissingDomains)
	}
	if g.RequireGoogleAndMicrosoft && m.Google == 0 {
		r.Missing = append(r.Missing, models.PoolGateMissingGoogle)
	}
	if g.RequireGoogleAndMicrosoft && m.Microsoft == 0 {
		r.Missing = append(r.Missing, models.PoolGateMissingMicrosoft)
	}
	r.Ready = !g.Enabled || len(r.Missing) == 0
	return r
}

// Gate answers readiness per pool type from a one-minute cache.
type Gate struct {
	repo     repository.WarmupPoolGateRepository
	settings Settings

	mu     sync.Mutex
	cached map[string]cachedVerdict
}

type cachedVerdict struct {
	verdict models.WarmupPoolReadiness
	at      time.Time
}

// New builds the gate.
func New(repo repository.WarmupPoolGateRepository, settings Settings) *Gate {
	return &Gate{repo: repo, settings: settings, cached: map[string]cachedVerdict{}}
}

// Readiness is the pool's verdict. A failed read keeps the last verdict, and
// with none the pool waits: a database error must not start a small pool.
func (g *Gate) Readiness(ctx context.Context, poolType string) models.WarmupPoolReadiness {
	g.mu.Lock()
	c, ok := g.cached[poolType]
	g.mu.Unlock()
	if ok && time.Since(c.at) < cacheTTL {
		return c.verdict
	}
	policy := instancesettings.DefaultWarmupPoolGate()
	if g.settings != nil {
		policy = g.settings.PoolGate(ctx)
	}
	makeup, err := g.repo.Makeup(ctx, poolType)
	if err != nil {
		log.Warn().Err(err).Str("pool_type", poolType).Msg("warmup pool gate: makeup read failed")
		if ok {
			return c.verdict
		}
		return models.WarmupPoolReadiness{PoolType: poolType, Enabled: policy.Enabled, Ready: !policy.Enabled}
	}
	verdict := Evaluate(poolType, makeup, policy)
	if opened, err := g.repo.RecordCheck(ctx, poolType, verdict.Ready); err == nil {
		verdict.OpenedAt = opened
	} else {
		log.Warn().Err(err).Str("pool_type", poolType).Msg("warmup pool gate: state write failed")
		if ok {
			verdict.OpenedAt = c.verdict.OpenedAt
		}
	}
	g.mu.Lock()
	g.cached[poolType] = cachedVerdict{verdict: verdict, at: time.Now()}
	g.mu.Unlock()
	return verdict
}

// OpenedAt is when the pool first met its minimum, nil while it never has.
func (g *Gate) OpenedAt(ctx context.Context, poolType string) *time.Time {
	return g.Readiness(ctx, poolType).OpenedAt
}

// Breakdown is the admin view of a pool's members.
func (g *Gate) Breakdown(ctx context.Context, poolType string) (models.WarmupPoolBreakdown, error) {
	return g.repo.Breakdown(ctx, poolType)
}
