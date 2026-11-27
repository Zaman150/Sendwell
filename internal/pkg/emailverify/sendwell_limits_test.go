package emailverify

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"
)

func TestProbeLimiterSpacesOneDomain(t *testing.T) {
	l := newProbeLimiter(ProbeLimits{PerDomainPerMinute: 6, MaxWait: time.Minute})
	now := time.Unix(1_700_000_000, 0)
	for i, want := range []time.Duration{0, 10 * time.Second, 20 * time.Second} {
		wait, ok := l.reserve("Example.com", now)
		if !ok || wait != want {
			t.Fatalf("probe %d: wait %v ok %v, want %v", i, wait, ok, want)
		}
	}
	if wait, ok := l.reserve("other.org", now); !ok || wait != 0 {
		t.Fatalf("another domain waited %v", wait)
	}
}

func TestProbeLimiterGlobalCapCoversEveryDomain(t *testing.T) {
	l := newProbeLimiter(ProbeLimits{PerMinute: 2, MaxWait: time.Minute})
	now := time.Unix(1_700_000_000, 0)
	if wait, _ := l.reserve("a.com", now); wait != 0 {
		t.Fatalf("first probe waited %v", wait)
	}
	if wait, _ := l.reserve("b.com", now); wait != 30*time.Second {
		t.Fatalf("second probe waited %v, want 30s", wait)
	}
}

func TestProbeLimiterDefersInsteadOfWaitingLong(t *testing.T) {
	l := newProbeLimiter(ProbeLimits{PerDomainPerMinute: 1, MaxWait: 5 * time.Second})
	now := time.Unix(1_700_000_000, 0)
	if _, ok := l.reserve("a.com", now); !ok {
		t.Fatal("first probe refused")
	}
	if _, ok := l.reserve("a.com", now); ok {
		t.Fatal("a probe a minute away was booked")
	}
	// A refusal books nothing, so the slot is free once the minute passes.
	if wait, ok := l.reserve("a.com", now.Add(time.Minute)); !ok || wait != 0 {
		t.Fatalf("after a minute: wait %v ok %v", wait, ok)
	}
}

func TestProbeLimiterOffWhenRatesAreZero(t *testing.T) {
	l := newProbeLimiter(ProbeLimits{})
	now := time.Now()
	for i := 0; i < 100; i++ {
		if wait, ok := l.reserve("a.com", now); !ok || wait != 0 {
			t.Fatalf("probe %d limited with no limits set", i)
		}
	}
}

func TestAwaitSlotStopsWithContext(t *testing.T) {
	v := New(Config{HeloHost: "verify.example.com", Limits: ProbeLimits{PerDomainPerMinute: 2, MaxWait: time.Minute}})
	if !v.awaitSlot(context.Background(), "a.com") {
		t.Fatal("first slot refused")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if v.awaitSlot(ctx, "a.com") {
		t.Fatal("a cancelled wait reported a slot")
	}
}

// greetingDialer answers one connection with the given greeting.
func greetingDialer(greeting string) func(context.Context, string, string) (net.Conn, error) {
	return func(context.Context, string, string) (net.Conn, error) {
		client, server := net.Pipe()
		go func() {
			_, _ = server.Write([]byte(greeting))
			buf := make([]byte, 16)
			_, _ = server.Read(buf)
			_ = server.Close()
		}()
		return client, nil
	}
}

func TestPortWatchOpenOnGreeting(t *testing.T) {
	w := newPortWatch([]string{"mx.example.com"})
	w.dial = greetingDialer("220 mx.example.com ESMTP\r\n")
	st := w.check(context.Background())
	if !st.Checked || !st.Open || st.Blocked() {
		t.Fatalf("state %+v, want open", st)
	}
}

func TestPortWatchBlockedWhenNothingAnswers(t *testing.T) {
	w := newPortWatch([]string{"mx1.example.com", "mx2.example.com"})
	w.dial = func(context.Context, string, string) (net.Conn, error) { return nil, errors.New("i/o timeout") }
	st := w.check(context.Background())
	if !st.Blocked() || st.Detail == "" {
		t.Fatalf("state %+v, want blocked with a reason", st)
	}
}

func TestPortWatchNeedsA220(t *testing.T) {
	w := newPortWatch([]string{"mx.example.com"})
	w.dial = greetingDialer("554 no service\r\n")
	if st := w.check(context.Background()); !st.Blocked() {
		t.Fatalf("a 554 greeting counted as open: %+v", st)
	}
}

func TestPortStateUncheckedIsNotBlocked(t *testing.T) {
	if (PortState{}).Blocked() {
		t.Fatal("an unfinished check reported blocked")
	}
}
