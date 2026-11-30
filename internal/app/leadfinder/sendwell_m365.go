package leadfinder

import (
	"context"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// M365Check confirms a worked-out address on a Microsoft 365 domain, where
// the mail server accepts every recipient so an SMTP check cannot tell, by
// whether the person's OneDrive exists (as email-sleuth does): a 401 or 403 on
// the OneDrive path means the account exists. A 404 proves nothing (a user
// who never opened OneDrive has none), so only a hit is used. Opt-in with
// LEAD_FINDER_M365_CHECK=on.
type M365Check struct {
	Client *http.Client
	// Scheme is https; tests use http.
	Scheme string
	lookup func(ctx context.Context, host string) ([]*net.MX, error)

	mu      sync.Mutex
	next    time.Time
	tenants map[string]string
}

// NewM365Check returns nil unless on.
func NewM365Check(on bool) *M365Check {
	if !on {
		return nil
	}
	return &M365Check{
		Client: &http.Client{Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
		Scheme: "https", lookup: net.DefaultResolver.LookupMX, tenants: map[string]string{},
	}
}

func (m *M365Check) wait(ctx context.Context) bool {
	m.mu.Lock()
	at := m.next
	if now := time.Now(); at.Before(now) {
		at = now
	}
	m.next = at.Add(500 * time.Millisecond)
	m.mu.Unlock()
	select {
	case <-ctx.Done():
		return false
	case <-time.After(time.Until(at)):
		return true
	}
}

func (m *M365Check) status(ctx context.Context, u string) int {
	if !m.wait(ctx) {
		return 0
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return 0
	}
	req.Header.Set("User-Agent", "Mozilla/5.0")
	resp, err := m.Client.Do(req)
	if err != nil {
		return 0
	}
	_ = resp.Body.Close()
	return resp.StatusCode
}

// tenant is the domain's SharePoint tenant name, or empty when the domain's
// mail is not on Microsoft 365 or no tenant name guessed from it exists.
func (m *M365Check) tenant(ctx context.Context, domain string) string {
	m.mu.Lock()
	t, done := m.tenants[domain]
	m.mu.Unlock()
	if done {
		return t
	}
	mx, err := m.lookup(ctx, domain)
	onM365 := false
	for _, r := range mx {
		if strings.HasSuffix(strings.TrimSuffix(strings.ToLower(r.Host), "."), ".mail.protection.outlook.com") {
			onM365 = true
		}
	}
	if err == nil && onM365 {
		label := domain
		if i := strings.LastIndexByte(label, '.'); i > 0 {
			label = label[:i]
		}
		for _, guess := range []string{strings.NewReplacer(".", "", "-", "").Replace(label), strings.NewReplacer(".", "", "-", "").Replace(domain)} {
			if guess == "" {
				continue
			}
			if code := m.status(ctx, m.Scheme+"://"+guess+"-my.sharepoint.com/"); code != 0 && code != http.StatusNotFound {
				t = guess
				break
			}
		}
	}
	if ctx.Err() == nil {
		m.mu.Lock()
		m.tenants[domain] = t
		m.mu.Unlock()
	}
	return t
}

// Confirm returns the first address in list whose OneDrive exists.
func (m *M365Check) Confirm(ctx context.Context, domain string, list []string) (string, bool) {
	if m == nil {
		return "", false
	}
	domain = strings.ToLower(domain)
	t := m.tenant(ctx, domain)
	if t == "" {
		return "", false
	}
	under := strings.NewReplacer(".", "_", "-", "_")
	for _, email := range list {
		at := strings.LastIndexByte(email, '@')
		if at <= 0 || !strings.EqualFold(email[at+1:], domain) {
			continue
		}
		u := m.Scheme + "://" + t + "-my.sharepoint.com/personal/" + under.Replace(strings.ToLower(email[:at])) + "_" + under.Replace(domain) + "/_layouts/15/onedrive.aspx"
		if code := m.status(ctx, u); code == http.StatusForbidden || code == http.StatusUnauthorized {
			return email, true
		}
	}
	return "", false
}
