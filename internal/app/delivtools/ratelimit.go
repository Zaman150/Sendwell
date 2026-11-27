package delivtools

import (
	"sync"
	"time"
)

// Limiter is an in-process fixed-window counter per key. It is the tools' own
// tighter budget, layered under the shared Redis per-IP limiter on the route.
type Limiter struct {
	mu      sync.Mutex
	limit   int
	window  time.Duration
	maxKeys int
	now     func() time.Time
	hits    map[string]*window
}

type window struct {
	start time.Time
	n     int
}

// NewLimiter allows limit hits per key per window.
func NewLimiter(limit int, per time.Duration) *Limiter {
	return &Limiter{limit: limit, window: per, maxKeys: 50000, now: time.Now, hits: map[string]*window{}}
}

// Allow records a hit and reports whether it is within budget, plus the
// seconds until the window resets.
func (l *Limiter) Allow(key string) (bool, int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	w, ok := l.hits[key]
	if !ok || now.Sub(w.start) >= l.window {
		if !ok && len(l.hits) >= l.maxKeys {
			l.sweep(now)
			if len(l.hits) >= l.maxKeys {
				// Full of live keys: fail closed rather than grow without bound.
				return false, int(l.window.Seconds())
			}
		}
		w = &window{start: now}
		l.hits[key] = w
	}
	w.n++
	retry := int((l.window - now.Sub(w.start)).Seconds())
	if retry < 1 {
		retry = 1
	}
	return w.n <= l.limit, retry
}

func (l *Limiter) sweep(now time.Time) {
	for k, w := range l.hits {
		if now.Sub(w.start) >= l.window {
			delete(l.hits, k)
		}
	}
}
