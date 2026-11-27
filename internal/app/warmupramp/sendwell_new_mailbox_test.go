package warmupramp

import (
	"testing"
	"time"
)

func TestNewMailboxRampClimbsByStepAndStopsAtTheMailboxCap(t *testing.T) {
	now := time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)
	ramp := NewMailboxRamp{Enabled: true, Steps: []int{5, 10, 20, 30}, StepDays: 7}
	for _, tc := range []struct {
		age  int
		cap  int
		want int
	}{
		{0, 50, 5}, {6, 50, 5}, {7, 50, 10}, {14, 50, 20}, {21, 50, 30}, {28, 50, 50}, {90, 50, 50},
		{14, 15, 15}, {0, 3, 3},
	} {
		connected := now.Add(-time.Duration(tc.age) * 24 * time.Hour)
		if got := ramp.Ceiling(connected, nil, now, tc.cap); got != tc.want {
			t.Errorf("day %d cap %d: got %d, want %d", tc.age, tc.cap, got, tc.want)
		}
	}
}

func TestNewMailboxRampOffOrUnknownAgeNeverHolds(t *testing.T) {
	now := time.Now()
	for name, ramp := range map[string]NewMailboxRamp{
		"disabled": {Enabled: false, Steps: []int{5}, StepDays: 7},
		"no steps": {Enabled: true, StepDays: 7},
		"no days":  {Enabled: true, Steps: []int{5}},
	} {
		if got := ramp.Ceiling(now, nil, now, 50); got != 50 {
			t.Errorf("%s held the mailbox at %d", name, got)
		}
	}
	on := NewMailboxRamp{Enabled: true, Steps: []int{5}, StepDays: 7}
	if got := on.Ceiling(time.Time{}, nil, now, 50); got != 50 {
		t.Errorf("a mailbox with no connection date was held at %d", got)
	}
}

func TestNewMailboxRampFreezeDelaysTheNextStep(t *testing.T) {
	now := time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)
	ramp := NewMailboxRamp{Enabled: true, Steps: []int{5, 10}, StepDays: 7}
	connected := now.Add(-8 * 24 * time.Hour)
	if got := ramp.Ceiling(connected, nil, now, 50); got != 10 {
		t.Fatalf("clean mailbox on day 8 = %d, want 10", got)
	}
	bounce := now.Add(-4 * 24 * time.Hour)
	if got := ramp.Ceiling(connected, []time.Time{bounce}, now, 50); got != 5 {
		t.Fatalf("a bounce four days ago should cost three days: got %d, want 5", got)
	}
	n := ramp.Notice(connected, []time.Time{now.Add(-time.Hour)}, now, 50)
	if n == nil || !n.Held || n.Source != ColdRampSourceNewMailbox {
		t.Fatalf("a fresh bounce must show the climb as paused: %+v", n)
	}
}

func TestNewMailboxRampNoticeCountsCleanDaysToTheCap(t *testing.T) {
	now := time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)
	ramp := NewMailboxRamp{Enabled: true, Steps: []int{5, 10, 20, 30}, StepDays: 7}
	n := ramp.Notice(now.Add(-3*24*time.Hour), nil, now, 50)
	if n == nil || n.Ceiling != 5 || n.MailboxCap != 50 || n.DaysToFullCap != 25 || n.Held {
		t.Fatalf("day 3 notice = %+v, want 5 of 50 with 25 days to go", n)
	}
	n = ramp.Notice(now.Add(-3*24*time.Hour), nil, now, 20)
	if n == nil || n.DaysToFullCap != 11 {
		t.Fatalf("a cap of 20 is reached at the third step: %+v", n)
	}
	if ramp.Notice(now.Add(-40*24*time.Hour), nil, now, 50) != nil {
		t.Fatal("a finished schedule must not show a notice")
	}
}

func TestPoolAnchorNeverBanksDaysSpentWaiting(t *testing.T) {
	start := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	opened := start.Add(10 * 24 * time.Hour)
	if got := PoolAnchor(start, &opened); !got.Equal(opened) {
		t.Fatalf("a pool that opened after warmup started must anchor the ramp: %v", got)
	}
	epoch := time.Unix(0, 0).UTC()
	if got := PoolAnchor(start, &epoch); !got.Equal(start) {
		t.Fatalf("a pool open before the gate existed keeps the mailbox's own start: %v", got)
	}
	if got := PoolAnchor(start, nil); !got.Equal(start) {
		t.Fatalf("an unknown opening keeps the mailbox's own start: %v", got)
	}
}
