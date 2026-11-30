package emailverify

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Gravatar is a check that needs no outbound port 25: an address with a
// Gravatar profile was confirmed by its owner, so it receives mail. Only a
// hit is evidence; most real addresses have no profile, so a miss changes
// nothing. Used when the SMTP probe cannot run or cannot tell.
type gravatarCheck struct {
	client *http.Client
	base   string

	mu        sync.Mutex
	pausedTil time.Time
}

func newGravatarCheck() *gravatarCheck {
	return &gravatarCheck{client: &http.Client{Timeout: 5 * time.Second}, base: "https://gravatar.com/avatar/"}
}

// exists reports whether the address has a Gravatar profile; ok is false when Gravatar could not tell.
func (g *gravatarCheck) exists(ctx context.Context, email string) (found, ok bool) {
	if g == nil {
		return false, false
	}
	g.mu.Lock()
	paused := time.Now().Before(g.pausedTil)
	g.mu.Unlock()
	if paused {
		return false, false
	}
	sum := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(email))))
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, g.base+hex.EncodeToString(sum[:])+"?d=404", nil)
	if err != nil {
		return false, false
	}
	resp, err := g.client.Do(req)
	if err != nil {
		return false, false
	}
	_ = resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
		return true, true
	case http.StatusNotFound:
		return false, true
	case http.StatusTooManyRequests:
		g.mu.Lock()
		g.pausedTil = time.Now().Add(10 * time.Minute)
		g.mu.Unlock()
	}
	return false, false
}

// withGravatar upgrades an undecided result whose address has a Gravatar profile.
func (v *SMTPVerifier) withGravatar(ctx context.Context, res Result) Result {
	if res.Status != StatusUnknown || !res.HasMX || v.gravatar == nil {
		return res
	}
	if found, ok := v.gravatar.exists(ctx, res.Email); ok && found {
		res.Status = StatusValid
		res.Reason = "the address has a Gravatar profile its owner confirmed, so it receives mail (" + res.Reason + ")"
		res.Provider = ProviderBuiltin
	}
	return res
}
