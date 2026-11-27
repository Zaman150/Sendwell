package ghl

import (
	"context"
	"net/http"
	"strconv"
	"sync"
	"time"
)

const (
	// DefaultBurst stays under HighLevel's documented 100 requests per 10 seconds, leaving room for other clients of the location.
	DefaultBurst = 80
	// DefaultWindow is HighLevel's documented burst interval.
	DefaultWindow = 10 * time.Second
	// headerReserve is how many burst requests are left alone before pausing for the rest of the window.
	headerReserve = 3
)

// Limiter paces requests per HighLevel location with a sliding window, and pauses a location when the rate-limit headers say it is nearly spent.
type Limiter struct {
	mu      sync.Mutex
	max     int
	window  time.Duration
	now     func() time.Time
	sleep   func(ctx context.Context, d time.Duration) error
	buckets map[string]*bucket
}

type bucket struct {
	sent        []time.Time
	max         int
	pausedUntil time.Time
}

// NewLimiter paces each location to at most max requests per window.
func NewLimiter(max int, window time.Duration) *Limiter {
	if max <= 0 {
		max = DefaultBurst
	}
	if window <= 0 {
		window = DefaultWindow
	}
	return &Limiter{max: max, window: window, now: time.Now, sleep: sleepCtx, buckets: map[string]*bucket{}}
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func (l *Limiter) bucket(key string) *bucket {
	b, ok := l.buckets[key]
	if !ok {
		b = &bucket{max: l.max}
		l.buckets[key] = b
	}
	return b
}

// Wait blocks until key may send one more request.
func (l *Limiter) Wait(ctx context.Context, key string) error {
	for {
		l.mu.Lock()
		now := l.now()
		b := l.bucket(key)
		cut := 0
		for cut < len(b.sent) && now.Sub(b.sent[cut]) >= l.window {
			cut++
		}
		b.sent = b.sent[cut:]
		var wait time.Duration
		switch {
		case now.Before(b.pausedUntil):
			wait = b.pausedUntil.Sub(now)
		case len(b.sent) >= b.max:
			wait = b.sent[0].Add(l.window).Sub(now)
		default:
			b.sent = append(b.sent, now)
			l.mu.Unlock()
			return nil
		}
		l.mu.Unlock()
		if err := l.sleep(ctx, wait); err != nil {
			return err
		}
	}
}

// Pause holds key for d.
func (l *Limiter) Pause(key string, d time.Duration) {
	if d <= 0 {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	b := l.bucket(key)
	if until := l.now().Add(d); until.After(b.pausedUntil) {
		b.pausedUntil = until
	}
}

// Observe reads HighLevel's rate-limit headers: a lower X-RateLimit-Max lowers the pace, and a nearly spent window pauses the location.
func (l *Limiter) Observe(key string, h http.Header) {
	if max := headerInt(h, "X-RateLimit-Max"); max > 0 {
		l.mu.Lock()
		if b := l.bucket(key); max < b.max {
			b.max = max
		}
		l.mu.Unlock()
	}
	remaining := headerInt(h, "X-RateLimit-Remaining")
	if h.Get("X-RateLimit-Remaining") != "" && remaining <= headerReserve {
		l.Pause(key, intervalOf(h, l.window))
	}
}

func headerInt(h http.Header, name string) int {
	v, err := strconv.Atoi(h.Get(name))
	if err != nil {
		return -1
	}
	return v
}

// intervalOf is the burst window HighLevel reports, else fallback.
func intervalOf(h http.Header, fallback time.Duration) time.Duration {
	if ms := headerInt(h, "X-RateLimit-Interval-Milliseconds"); ms > 0 {
		return time.Duration(ms) * time.Millisecond
	}
	return fallback
}
