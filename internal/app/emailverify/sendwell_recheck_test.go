package emailverify

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/warmbly/warmbly/internal/errx"
	"github.com/warmbly/warmbly/internal/models"
	verify "github.com/warmbly/warmbly/internal/pkg/emailverify"
	"github.com/warmbly/warmbly/internal/repository"
)

// batchRepo hands out fixed candidates and records what is stored.
type batchRepo struct {
	repository.ContactRepository
	cands []repository.VerificationCandidate

	mu     sync.Mutex
	stored map[string]verify.Status
	stale  []int
}

func (r *batchRepo) ListVerificationCandidates(context.Context, int) ([]repository.VerificationCandidate, *errx.Error) {
	return r.cands, nil
}

func (r *batchRepo) UpdateContactVerification(_ context.Context, id uuid.UUID, res verify.Result, _ verify.Status, _ *time.Time) *errx.Error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.stored == nil {
		r.stored = map[string]verify.Status{}
	}
	for _, c := range r.cands {
		if c.ID == id {
			r.stored[c.Email] = res.Status
		}
	}
	return nil
}

func (r *batchRepo) RequestStaleLeadVerification(_ context.Context, maxAgeDays, _, _ int) (int, error) {
	r.mu.Lock()
	r.stale = append(r.stale, maxAgeDays)
	r.mu.Unlock()
	return 0, nil
}

func (r *batchRepo) VerificationCounts(context.Context, uuid.UUID) (models.ContactVerificationCounts, *errx.Error) {
	return models.ContactVerificationCounts{}, nil
}

// scriptedVerifier answers each address with a fixed result.
type scriptedVerifier map[string]verify.Result

func (s scriptedVerifier) Verify(_ context.Context, email string) verify.Result {
	r := s[email]
	r.Email = email
	return r
}

type recordingSuppressor struct {
	mu   sync.Mutex
	seen map[string]string
}

func (s *recordingSuppressor) SuppressUnverifiable(_ context.Context, _ uuid.UUID, email, reason string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.seen == nil {
		s.seen = map[string]string{}
	}
	s.seen[email] = reason
	return nil
}

func candidates(org uuid.UUID, emails ...string) []repository.VerificationCandidate {
	out := make([]repository.VerificationCandidate, 0, len(emails))
	for _, e := range emails {
		out = append(out, repository.VerificationCandidate{ID: uuid.New(), OrganizationID: org, Email: e})
	}
	return out
}

func TestDeferredProbeIsNotStored(t *testing.T) {
	org := uuid.New()
	repo := &batchRepo{cands: candidates(org, "a@x.com", "b@x.com")}
	v := scriptedVerifier{
		"a@x.com": {Status: verify.StatusValid},
		"b@x.com": {Status: verify.StatusUnknown, Deferred: true},
	}
	s := NewService(repo, Options{Builtin: v})
	n, err := s.VerifyPending(context.Background(), 10)
	if err != nil || n != 1 {
		t.Fatalf("processed %d (%v), want 1", n, err)
	}
	if _, ok := repo.stored["b@x.com"]; ok {
		t.Fatal("a deferred probe was stored as a verdict")
	}
	if repo.stored["a@x.com"] != verify.StatusValid {
		t.Fatalf("stored %v", repo.stored)
	}
}

func TestInvalidAddressIsSuppressed(t *testing.T) {
	org := uuid.New()
	repo := &batchRepo{cands: candidates(org, "gone@x.com", "ok@x.com", "maybe@x.com", "all@catch.com")}
	v := scriptedVerifier{
		"gone@x.com":    {Status: verify.StatusInvalid, Reason: "mailbox does not exist"},
		"ok@x.com":      {Status: verify.StatusValid},
		"maybe@x.com":   {Status: verify.StatusUnknown},
		"all@catch.com": {Status: verify.StatusRisky, SubStatus: verify.SubStatusCatchAll, IsCatchAll: true},
	}
	sup := &recordingSuppressor{}
	s := NewService(repo, Options{Builtin: v, Suppress: sup})
	if _, err := s.VerifyPending(context.Background(), 10); err != nil {
		t.Fatal(err)
	}
	if len(sup.seen) != 1 || sup.seen["gone@x.com"] != "Failed verification: mailbox does not exist" {
		t.Fatalf("suppressed %v, want only gone@x.com", sup.seen)
	}
	if repo.stored["all@catch.com"] != verify.StatusRisky {
		t.Fatalf("catch-all stored as %v, want risky", repo.stored["all@catch.com"])
	}
}

func TestStaleLeadsQueuedOnlyWhenRecheckIsOn(t *testing.T) {
	repo := &batchRepo{}
	NewService(repo, Options{Builtin: scriptedVerifier{}, RecheckDays: 30}).VerifyPending(context.Background(), 10)
	NewService(repo, Options{Builtin: scriptedVerifier{}}).VerifyPending(context.Background(), 10)
	if len(repo.stale) != 1 || repo.stale[0] != 30 {
		t.Fatalf("stale sweeps %v, want one at 30 days", repo.stale)
	}
}

type probeState struct {
	ready bool
	port  verify.PortState
}

func (p probeState) ProbeReady() bool           { return p.ready }
func (p probeState) SMTPPort() verify.PortState { return p.port }

func TestOverviewExplainsWhyTheProbeIsOff(t *testing.T) {
	ctx := context.Background()
	blocked := verify.PortState{Checked: true, Open: false}
	cases := []struct {
		probe     probeState
		ready     bool
		wantsNote bool
	}{
		{probeState{ready: false}, false, true},
		{probeState{ready: true, port: blocked}, false, true},
		{probeState{ready: true, port: verify.PortState{Checked: true, Open: true}}, true, false},
		{probeState{ready: true}, true, false}, // not checked yet
	}
	for i, c := range cases {
		s := NewService(&batchRepo{}, Options{Builtin: scriptedVerifier{}, Probe: c.probe, RecheckDays: 30})
		o, err := s.Overview(ctx, uuid.New())
		if err != nil {
			t.Fatal(err)
		}
		if o.BuiltinReady != c.ready || (o.BuiltinNote != "") != c.wantsNote || o.RecheckDays != 30 {
			t.Errorf("case %d: %+v", i, o)
		}
	}
}
