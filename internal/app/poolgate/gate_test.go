package poolgate

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/warmbly/warmbly/internal/app/instancesettings"
	"github.com/warmbly/warmbly/internal/models"
)

func TestEvaluateNamesEveryShortfall(t *testing.T) {
	g := instancesettings.DefaultWarmupPoolGate()
	r := Evaluate("premium", models.WarmupPoolMakeup{Mailboxes: 12, Workspaces: 2, Domains: 5, Google: 12}, g)
	want := []string{models.PoolGateMissingMailboxes, models.PoolGateMissingWorkspaces, models.PoolGateMissingMicrosoft}
	if r.Ready || !reflect.DeepEqual(r.Missing, want) {
		t.Fatalf("verdict = %+v", r)
	}
	full := Evaluate("premium", models.WarmupPoolMakeup{Mailboxes: 30, Workspaces: 3, Domains: 5, Google: 1, Microsoft: 1}, g)
	if !full.Ready || len(full.Missing) != 0 {
		t.Fatalf("a pool at every minimum must open: %+v", full)
	}
	g.RequireGoogleAndMicrosoft = false
	if r := Evaluate("premium", models.WarmupPoolMakeup{Mailboxes: 30, Workspaces: 3, Domains: 5}, g); !r.Ready {
		t.Fatalf("provider mix was required after it was switched off: %+v", r)
	}
	g.Enabled = false
	if r := Evaluate("premium", models.WarmupPoolMakeup{Mailboxes: 2}, g); !r.Ready || len(r.Missing) == 0 {
		t.Fatalf("a disabled gate opens the pool but still reports what is missing: %+v", r)
	}
}

type repoStub struct {
	makeup   models.WarmupPoolMakeup
	err      error
	opened   *time.Time
	reads    int
	recorded []bool
}

func (r *repoStub) Makeup(context.Context, string) (models.WarmupPoolMakeup, error) {
	r.reads++
	return r.makeup, r.err
}

func (r *repoStub) RecordCheck(_ context.Context, _ string, ready bool) (*time.Time, error) {
	r.recorded = append(r.recorded, ready)
	return r.opened, nil
}

func (r *repoStub) Breakdown(context.Context, string) (models.WarmupPoolBreakdown, error) {
	return models.WarmupPoolBreakdown{}, nil
}

type settingsStub struct {
	gate instancesettings.WarmupPoolGate
}

func (s settingsStub) PoolGate(context.Context) instancesettings.WarmupPoolGate { return s.gate }

func TestGateWaitsWhenItHasNeverReadThePool(t *testing.T) {
	repo := &repoStub{err: errors.New("database down")}
	g := New(repo, settingsStub{instancesettings.DefaultWarmupPoolGate()})
	if g.Readiness(t.Context(), "premium").Ready {
		t.Fatal("a failed first read must not open a pool")
	}
	if len(repo.recorded) != 0 {
		t.Fatal("a failed read recorded a verdict")
	}
}

func TestGateCachesAndKeepsTheLastVerdictOnAFailedRead(t *testing.T) {
	opened := time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)
	repo := &repoStub{makeup: models.WarmupPoolMakeup{Mailboxes: 40, Workspaces: 4, Domains: 8, Google: 20, Microsoft: 20}, opened: &opened}
	g := New(repo, settingsStub{instancesettings.DefaultWarmupPoolGate()})
	first := g.Readiness(t.Context(), "premium")
	if !first.Ready || first.OpenedAt == nil || !first.OpenedAt.Equal(opened) || !reflect.DeepEqual(repo.recorded, []bool{true}) {
		t.Fatalf("first verdict = %+v, recorded %v", first, repo.recorded)
	}
	g.Readiness(t.Context(), "premium")
	if repo.reads != 1 {
		t.Fatalf("a second read inside a minute hit the database: %d reads", repo.reads)
	}
	g.cached["premium"] = cachedVerdict{verdict: first, at: time.Now().Add(-2 * cacheTTL)}
	repo.err = errors.New("database down")
	if again := g.Readiness(t.Context(), "premium"); !again.Ready || again.OpenedAt == nil {
		t.Fatalf("a failed refresh dropped the last verdict: %+v", again)
	}
	if g.OpenedAt(t.Context(), "free") != nil {
		t.Fatal("a pool never read has no opening")
	}
}
