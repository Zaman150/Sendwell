package senderhealth

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/warmbly/warmbly/internal/models"
	"github.com/warmbly/warmbly/internal/repository"
)

func ip(v int) *int { return &v }

func TestBand(t *testing.T) {
	cases := []struct {
		score  *int
		sample int
		want   string
	}{{nil, 0, "building"}, {ip(95), 12, "building"}, {ip(95), 20, "green"}, {ip(90), 30, "green"}, {ip(89), 30, "amber"}, {ip(70), 30, "amber"}, {ip(69), 30, "red"}}
	for _, c := range cases {
		if got := Band(c.score, c.sample); got != c.want {
			t.Errorf("%v/%d: %s want %s", c.score, c.sample, got, c.want)
		}
	}
}

func TestDecide(t *testing.T) {
	st := func(armed bool, peak *int) repository.SenderHealthState {
		return repository.SenderHealthState{AlertArmed: armed, Peak: peak}
	}
	cases := []struct {
		name         string
		prev         repository.SenderHealthState
		score        *int
		armed, alert bool
	}{
		{"fell 15 below 70", st(true, ip(80)), ip(65), false, true},
		{"fell only 5", st(true, ip(72)), ip(67), true, false},
		{"already alerted", st(false, ip(85)), ip(60), false, false},
		{"recovered re-arms", st(false, ip(85)), ip(75), true, false},
		{"no data", st(true, ip(90)), nil, true, false},
		{"no history", st(true, nil), ip(50), true, false},
	}
	for _, c := range cases {
		if a, al := Decide(c.prev, c.score); a != c.armed || al != c.alert {
			t.Errorf("%s: armed %v alert %v", c.name, a, al)
		}
	}
}

type fakeRates map[uuid.UUID]models.WarmupPlacementWindow

func (f fakeRates) Rates(context.Context, uuid.UUID, *uuid.UUID, time.Time) (map[uuid.UUID]models.WarmupPlacementWindow, error) {
	return f, nil
}

type fakeStore struct {
	org     uuid.UUID
	state   repository.SenderHealthState
	alerted bool
	score   *int
}

func (f *fakeStore) OrganizationsWithMailboxes(context.Context) ([]uuid.UUID, error) {
	return []uuid.UUID{f.org}, nil
}
func (f *fakeStore) State(context.Context, uuid.UUID) (repository.SenderHealthState, error) {
	return f.state, nil
}
func (f *fakeStore) Record(_ context.Context, _, _ uuid.UUID, _ time.Time, score *int, _ int, _, alerted bool) error {
	f.score, f.alerted = score, alerted
	return nil
}
func (f *fakeStore) MailboxAddress(context.Context, uuid.UUID) (string, error) {
	return "jan@kindwell.nl", nil
}

type fakeNotifier struct{ titles []string }

func (n *fakeNotifier) NotifyOrg(_ context.Context, _ uuid.UUID, _ models.OrganizationPermission, _ uuid.UUID, cat models.NotificationCategory, title, _, _ string, _ map[string]any, _ string) {
	if cat == models.NotifPlacementAlert {
		n.titles = append(n.titles, title)
	}
}

func TestRunAlertsOnDrop(t *testing.T) {
	id := uuid.New()
	var w models.WarmupPlacementWindow
	w.Major.Inbox, w.Major.Spam = 13, 7 // 65% over 20 deliveries
	store := &fakeStore{org: uuid.New(), state: repository.SenderHealthState{AlertArmed: true, Peak: ip(85)}}
	n := &fakeNotifier{}
	s := &Service{Rates: fakeRates{id: w}, Store: store, Notifier: n}
	if err := s.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if store.score == nil || *store.score != 65 || !store.alerted || len(n.titles) != 1 {
		t.Fatalf("score %v alerted %v titles %v", store.score, store.alerted, n.titles)
	}
}
