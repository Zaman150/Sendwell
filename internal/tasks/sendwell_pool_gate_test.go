package tasks

import (
	"context"
	"testing"

	"github.com/warmbly/warmbly/internal/models"
)

type gateStub struct {
	ready bool
	asked []string
}

func (g *gateStub) Readiness(_ context.Context, pool string) models.WarmupPoolReadiness {
	g.asked = append(g.asked, pool)
	return models.WarmupPoolReadiness{PoolType: pool, Ready: g.ready}
}

func TestNewWarmupThreadsWaitForTheirOwnPool(t *testing.T) {
	s := &tasksService{}
	if s.poolWaiting(t.Context(), "premium") {
		t.Fatal("with no gate wired every pool is open")
	}
	g := &gateStub{}
	s.SetWarmupPoolGate(g)
	if !s.poolWaiting(t.Context(), "free") || len(g.asked) != 1 || g.asked[0] != "free" {
		t.Fatalf("the gate was not asked about the sender's pool: %v", g.asked)
	}
	g.ready = true
	if s.poolWaiting(t.Context(), "free") {
		t.Fatal("an open pool still held new threads")
	}
}
