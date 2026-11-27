package emailverify

import (
	"context"
	"strings"
	"sync"
	"time"
)

// Default SMTP probe pacing: per receiving domain and across the instance.
const (
	DefaultProbesPerDomainPerMinute = 20
	DefaultProbesPerMinute          = 120
	// DefaultProbeMaxWait is the longest a probe waits for its slot before
	// the address is left for a later pass instead.
	DefaultProbeMaxWait = 20 * time.Second
)

// ProbeLimits paces SMTP probes; a zero rate disables that limit.
type ProbeLimits struct {
	PerDomainPerMinute int
	PerMinute          int
	MaxWait            time.Duration
}

func (l ProbeLimits) withDefaults() ProbeLimits {
	if l.MaxWait <= 0 {
		l.MaxWait = DefaultProbeMaxWait
	}
	return l
}

// probeLimiter spaces probes evenly: each key keeps the earliest moment its
// next probe may start. In process: the verification job runs on one backend.
type probeLimiter struct {
	limits ProbeLimits
	mu     sync.Mutex
	global time.Time
	domain map[string]time.Time
}

func newProbeLimiter(l ProbeLimits) *probeLimiter {
	return &probeLimiter{limits: l.withDefaults(), domain: map[string]time.Time{}}
}

func interval(perMinute int) time.Duration {
	if perMinute <= 0 {
		return 0
	}
	return time.Minute / time.Duration(perMinute)
}

// reserve books the next slot for domain and returns how long to wait for it.
// ok is false, and nothing is booked, when the wait would exceed MaxWait.
func (p *probeLimiter) reserve(domain string, now time.Time) (wait time.Duration, ok bool) {
	domain = strings.ToLower(strings.TrimSpace(domain))
	di, gi := interval(p.limits.PerDomainPerMinute), interval(p.limits.PerMinute)
	p.mu.Lock()
	defer p.mu.Unlock()

	at := now
	if gi > 0 && p.global.After(at) {
		at = p.global
	}
	if next, seen := p.domain[domain]; di > 0 && seen && next.After(at) {
		at = next
	}
	wait = at.Sub(now)
	if wait > p.limits.MaxWait {
		return wait, false
	}
	if gi > 0 {
		p.global = at.Add(gi)
	}
	if di > 0 {
		p.domain[domain] = at.Add(di)
	}
	p.prune(now)
	return wait, true
}

// prune drops domains whose slot has passed, so the map stays the size of
// the domains probed in the last minute.
func (p *probeLimiter) prune(now time.Time) {
	if len(p.domain) < 4096 {
		return
	}
	for d, next := range p.domain {
		if !next.After(now) {
			delete(p.domain, d)
		}
	}
}

// awaitSlot waits for the domain's next probe slot. False means the slot is
// too far off (or ctx ended) and the probe should not run on this pass.
func (v *SMTPVerifier) awaitSlot(ctx context.Context, domain string) bool {
	if v.limiter == nil {
		return true
	}
	wait, ok := v.limiter.reserve(domain, time.Now())
	if !ok {
		return false
	}
	if wait <= 0 {
		return true
	}
	t := time.NewTimer(wait)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}
