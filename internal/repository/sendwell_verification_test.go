package repository

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/warmbly/warmbly/internal/models"
)

func TestAwaitsRecheck(t *testing.T) {
	now := time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)
	ago := func(d time.Duration) *time.Time { at := now.Add(-d); return &at }
	day := 24 * time.Hour
	maxAge, fresh := 30*day, 180*day
	cases := []struct {
		name string
		v    FirstSendVerification
		want bool
	}{
		{"never checked", FirstSendVerification{}, true},
		{"checked recently", FirstSendVerification{CheckedAt: ago(3 * day)}, false},
		{"checked too long ago", FirstSendVerification{CheckedAt: ago(31 * day)}, true},
		{"a check is queued", FirstSendVerification{CheckedAt: ago(time.Hour), RequestedAt: ago(time.Minute)}, true},
		{"manual verdict stands", FirstSendVerification{CheckedAt: ago(400 * day), Source: "manual"}, false},
		{"recent real mail stands", FirstSendVerification{CheckedAt: ago(90 * day), EvidenceAt: ago(10 * day)}, false},
		{"old real mail does not", FirstSendVerification{CheckedAt: ago(90 * day), EvidenceAt: ago(200 * day)}, true},
	}
	for _, c := range cases {
		if got := c.v.AwaitsRecheck(now, maxAge, fresh); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
	if (FirstSendVerification{}).AwaitsRecheck(now, 0, fresh) {
		t.Error("recheck ran with the setting off")
	}
}

func testRouter(kind string, maxAge time.Duration) *campaignRouter {
	id := uuid.New()
	now := time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)
	return &campaignRouter{
		steps:        []routeStep{{id: id, kind: kind}},
		idxByID:      map[uuid.UUID]int{id: 0},
		entry:        id,
		now:          now,
		dueBy:        now,
		verifyMaxAge: maxAge,
	}
}

func TestFirstEmailWaitsForFreshVerdict(t *testing.T) {
	cr := testRouter("email", 30*24*time.Hour)
	out := cr.route(uuid.New(), uuid.New(), routeInput{})
	if out.Target == nil || !out.AwaitingVerification || out.DueAt == nil || !out.DueAt.After(cr.dueBy) {
		t.Fatalf("unchecked lead was due: %+v", out)
	}

	checked := cr.now.Add(-time.Hour)
	out = cr.route(uuid.New(), uuid.New(), routeInput{verify: FirstSendVerification{CheckedAt: &checked}})
	if out.AwaitingVerification || out.DueAt != nil {
		t.Fatalf("freshly checked lead was held: %+v", out)
	}
}

func TestFollowUpsDoNotWaitForVerdict(t *testing.T) {
	cr := testRouter("email", 30*24*time.Hour)
	last := cr.entry
	sent := cr.now.Add(-48 * time.Hour)
	out := cr.route(uuid.New(), uuid.New(), routeInput{lastSeq: &last, sentAt: &sent, sentIDs: []uuid.UUID{last}})
	if out.AwaitingVerification {
		t.Fatal("a lead already emailed was held for verification")
	}
}

func TestNonEmailFirstStepDoesNotWait(t *testing.T) {
	cr := testRouter("linkedin_invite", 30*24*time.Hour)
	if out := cr.route(uuid.New(), uuid.New(), routeInput{}); out.AwaitingVerification {
		t.Fatal("a non-email step waited for an address check")
	}
}

func TestRecheckOffLeavesFirstEmailDue(t *testing.T) {
	cr := testRouter("email", 0)
	if out := cr.route(uuid.New(), uuid.New(), routeInput{}); out.AwaitingVerification || out.DueAt != nil {
		t.Fatalf("held with the recheck off: %+v", out)
	}
}

func TestOpenEndedHoldIsNotTurnedIntoAWait(t *testing.T) {
	cr := testRouter("email", 30*24*time.Hour)
	held := cr.now.Add(-time.Hour)
	out := cr.route(uuid.New(), uuid.New(), routeInput{pausedAt: &held, pauseSource: string(models.LeadHoldSourceOutOfOffice)})
	if out.AwaitingVerification {
		t.Fatalf("an open-ended hold got a verification due time: %+v", out)
	}
}

func TestNaturalPersonLeadIsNotEmailed(t *testing.T) {
	cr := testRouter("email", 0)
	out := cr.route(uuid.New(), uuid.New(), routeInput{company: "Schilders De Vries VOF"})
	if out.Target != nil || out.BlockedLegalForm != "vof" {
		t.Fatalf("VOF lead routed: %+v", out)
	}
	out = cr.route(uuid.New(), uuid.New(), routeInput{company: "Jansen", legalForm: "Eenmanszaak"})
	if out.Target != nil || out.BlockedLegalForm != "eenmanszaak" {
		t.Fatalf("eenmanszaak lead routed: %+v", out)
	}
	if out = cr.route(uuid.New(), uuid.New(), routeInput{company: "Kindwell B.V."}); out.Target == nil {
		t.Fatal("B.V. lead blocked")
	}
}

func TestNaturalPersonBlockSkipsNonEmailSteps(t *testing.T) {
	cr := testRouter("linkedin_invite", 0)
	if out := cr.route(uuid.New(), uuid.New(), routeInput{legalForm: "vof"}); out.Target == nil {
		t.Fatal("a LinkedIn step was blocked by the email rule")
	}
}

func TestGuessedAddressIsNotEmailed(t *testing.T) {
	cr := testRouter("email", 0)
	if out := cr.route(uuid.New(), uuid.New(), routeInput{emailConfidence: "guess", verificationStatus: "unknown"}); out.Target != nil || !out.BlockedGuess {
		t.Fatalf("guess routed: %+v", out)
	}
	if out := cr.route(uuid.New(), uuid.New(), routeInput{emailConfidence: "guess", verificationStatus: "valid"}); out.Target == nil {
		t.Fatal("a guess a check proved valid was blocked")
	}
	if out := cr.route(uuid.New(), uuid.New(), routeInput{emailConfidence: "risky"}); out.Target == nil {
		t.Fatal("a published address was blocked")
	}
}
