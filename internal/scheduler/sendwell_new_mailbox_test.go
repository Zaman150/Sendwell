package scheduler

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/warmbly/warmbly/internal/app/warmupramp"
	"github.com/warmbly/warmbly/internal/models"
	"github.com/warmbly/warmbly/internal/repository"
)

var testNewRamp = warmupramp.NewMailboxRamp{Enabled: true, Steps: []int{5, 10, 20, 30}, StepDays: 7}

type newRampSourceStub struct{ ramp warmupramp.NewMailboxRamp }

func (s newRampSourceStub) NewMailboxRamp(context.Context) warmupramp.NewMailboxRamp { return s.ramp }

type poolOpeningsStub struct{ at *time.Time }

func (s poolOpeningsStub) OpenedAt(context.Context, string) *time.Time { return s.at }

func TestNewMailboxScheduleHoldsEveryCampaignAndIsNamedInThePlan(t *testing.T) {
	now := time.Now()
	fresh := models.Email{ID: uuid.New(), CampaignLimit: 50, MinWaitTime: 60, CreatedAt: now.Add(-9 * 24 * time.Hour)}
	old := models.Email{ID: uuid.New(), CampaignLimit: 50, MinWaitTime: 60, CreatedAt: now.Add(-60 * 24 * time.Hour)}
	for _, graduation := range []bool{true, false} {
		pass := &campaignPass{
			campaign: &models.Campaign{WarmupGraduation: graduation}, newRamp: testNewRamp, risk: models.OrgRiskTrusted,
			coldRamp: map[uuid.UUID]repository.ColdRampState{},
			health:   map[uuid.UUID]healthRead{fresh.ID: {}, old.ID: {}},
		}
		if c := pass.explainCap(fresh); c.Cap != 10 || c.LimitedBy != capByNewMailbox {
			t.Fatalf("graduation=%v: a nine-day-old mailbox got %+v", graduation, c)
		}
		if c := pass.explainCap(old); c.Cap != 50 {
			t.Fatalf("graduation=%v: a mailbox past the schedule was held at %+v", graduation, c)
		}
		s := &schedulerService{}
		plan := s.planMailbox(t.Context(), pass, fresh, 0, 0, nil, now, 10*3600, now.Add(10*time.Hour))
		if plan.byNewRamp != 40 || plan.byGraduation != 0 || plan.graduation == nil || plan.graduation.Source != warmupramp.ColdRampSourceNewMailbox {
			t.Fatalf("graduation=%v: plan = new %d grad %d notice %+v", graduation, plan.byNewRamp, plan.byGraduation, plan.graduation)
		}
	}
}

func TestNewMailboxScheduleIsProjectedDayByDay(t *testing.T) {
	now := time.Now()
	fresh := models.Email{ID: uuid.New(), CampaignLimit: 50, MinWaitTime: 60, CreatedAt: now.Add(-2 * 24 * time.Hour)}
	p := &projectedSender{acct: fresh, cap: 50, loc: time.UTC, newRamp: testNewRamp}
	mid, spans := workday(time.UTC, now)
	if day := projectSenderDay(p, spans, mid, now, false, -1); day.sends != 5 || day.newRamp != 45 || day.graduation != 0 {
		t.Fatalf("today = %+v", day)
	}
	mid, spans = workday(time.UTC, now.AddDate(0, 0, 30))
	if day := projectSenderDay(p, spans, mid, now, false, -1); day.newRamp != 0 {
		t.Fatalf("a month on the schedule is over: %+v", day)
	}
}

func TestColdRampStatesReadFreezesOnlyForMailboxesOnTheSchedule(t *testing.T) {
	now := time.Now()
	fresh := models.Email{ID: uuid.New(), CampaignLimit: 50, CreatedAt: now.Add(-8 * 24 * time.Hour)}
	bounce := now.Add(-time.Hour)
	repo := coldRampRepositoryStub{states: map[uuid.UUID]repository.ColdRampState{
		fresh.ID: {Placements: []time.Time{bounce}, ConfirmedReplies: 9},
	}}
	s := &schedulerService{warmupRepo: repo, newRamp: newRampSourceStub{testNewRamp}}
	st := s.coldRampStates(t.Context(), []models.Email{fresh})[fresh.ID]
	if len(st.Placements) != 1 || st.ConfirmedReplies != 0 || st.CeilingApplies() {
		t.Fatalf("a never-warmed mailbox took more than its freezes: %+v", st)
	}
	s.newRamp = newRampSourceStub{}
	if st := s.coldRampStates(t.Context(), []models.Email{fresh})[fresh.ID]; len(st.Placements) != 0 {
		t.Fatal("with the schedule off a never-warmed mailbox still read history")
	}
}

func TestWarmupAnchorCountsFromThePoolsOpening(t *testing.T) {
	start := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	opened := start.Add(12 * 24 * time.Hour)
	a := &models.Email{Warmup: &start}
	s := &schedulerService{}
	if got := s.warmupAnchor(t.Context(), a, "premium", time.Now()); !got.Equal(start) {
		t.Fatalf("no gate: %v", got)
	}
	s.poolOpenings = poolOpeningsStub{&opened}
	if got := s.warmupAnchor(t.Context(), a, "premium", time.Now()); !got.Equal(opened) {
		t.Fatalf("gated: %v", got)
	}
	s.poolOpenings = poolOpeningsStub{}
	if got := s.warmupAnchor(t.Context(), a, "premium", time.Now()); !got.Equal(start) {
		t.Fatalf("never opened: %v", got)
	}
}
