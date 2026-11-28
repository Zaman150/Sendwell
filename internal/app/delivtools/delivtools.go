// Package delivtools runs the public deliverability checks (domain, DKIM,
// blocklist, spam score) behind Sendwell's unauthenticated tools pages.
//
// Every input is untrusted: names are validated before any lookup, no address
// outside the public internet is ever dialled, and every network call is
// bounded by a timeout. Control-plane only; never call it from a worker.
package delivtools

import (
	"context"
	"crypto/x509"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/warmbly/warmbly/internal/pkg/dnsauth"
	"github.com/warmbly/warmbly/internal/pkg/safehttp"
)

// Severity values, ordered from best to worst.
const (
	SeverityOK       = "ok"
	SeverityInfo     = "info"
	SeverityWarning  = "warning"
	SeverityCritical = "critical"
)

// Finding is one plain-language result line with what to do about it.
type Finding struct {
	Severity string `json:"severity"`
	Area     string `json:"area"`
	Title    string `json:"title"`
	Detail   string `json:"detail,omitempty"`
	Fix      string `json:"fix,omitempty"`
}

// Resolver is the subset of *net.Resolver the checks use, injectable for tests.
type Resolver interface {
	LookupTXT(ctx context.Context, name string) ([]string, error)
	LookupMX(ctx context.Context, name string) ([]*net.MX, error)
	LookupIP(ctx context.Context, network, host string) ([]net.IP, error)
}

// Branding is what the public pages show around the tools.
type Branding struct {
	Brand  string `json:"brand"`
	Accent string `json:"accent"`
	CTAURL string `json:"cta_url,omitempty"`
}

// Service runs the checks. The zero value is not usable; build it with New.
type Service struct {
	resolver Resolver
	// dial opens TCP connections for the STARTTLS probe.
	dial func(ctx context.Context, network, addr string) (net.Conn, error)
	// publicIP decides whether an address may be dialled or reported on.
	publicIP func(net.IP) bool
	// smtpPort is 25 in production; tests point it at a local listener.
	smtpPort string
	// rootCAs overrides the system roots for certificate verification (tests).
	rootCAs *x509.CertPool
	// heloName is the name we introduce ourselves with in EHLO.
	heloName string
	// discoverDKIM finds selectors from provider hints (dnsauth), injectable.
	discoverDKIM func(ctx context.Context, domain string) []string

	blocklists []Blocklist
	keys       BlocklistKeys

	rspamd     *RspamdClient
	branding   Branding
	smtpBudget chan struct{}
}

// Options configures New. Zero values pick production defaults.
type Options struct {
	Resolver   Resolver
	Blocklists []Blocklist
	Keys       BlocklistKeys
	Rspamd     *RspamdClient
	Branding   Branding
	HeloName   string
}

// New builds a Service from explicit options.
func New(o Options) *Service {
	r := o.Resolver
	if r == nil {
		r = net.DefaultResolver
	}
	helo := o.HeloName
	if helo == "" {
		helo = "deliverability-check.invalid"
	}
	if o.Branding.Brand == "" {
		o.Branding.Brand = "Sendwell"
	}
	if o.Branding.Accent == "" {
		o.Branding.Accent = defaultAccent
	}
	dialer := &net.Dialer{Timeout: smtpDialTimeout}
	return &Service{
		resolver: r,
		dial:     dialer.DialContext,
		publicIP: func(ip net.IP) bool { return !safehttp.IsBlockedIP(ip) },
		smtpPort: "25",
		heloName: helo,
		discoverDKIM: func(ctx context.Context, domain string) []string {
			return dnsauth.Check(ctx, domain, nil).DKIMSelectors
		},
		blocklists: o.Blocklists,
		keys:       o.Keys,
		rspamd:     o.Rspamd,
		branding:   o.Branding,
		// Bounds concurrent SMTP probes so the tool cannot become a port-25 scanner.
		smtpBudget: make(chan struct{}, maxConcurrentSMTPChecks),
	}
}

// Environment variables read by NewFromEnv.
const (
	EnvRspamdURL      = "RSPAMD_URL"
	EnvRspamdPassword = "RSPAMD_PASSWORD"
	EnvBrand          = "SENDWELL_TOOLS_BRAND"
	EnvAccent         = "SENDWELL_TOOLS_ACCENT"
	EnvCTAURL         = "SENDWELL_TOOLS_CTA_URL"
	EnvBlocklists     = "SENDWELL_TOOLS_BLOCKLISTS"
	EnvHeloName       = "SENDWELL_TOOLS_HELO_NAME"
	EnvSpamhausDQSKey = "SPAMHAUS_DQS_KEY"
	EnvAbusixKey      = "ABUSIX_KEY"
)

const (
	defaultAccent           = "#F26A1B"
	maxConcurrentSMTPChecks = 8
)

// NewFromEnv builds the production Service from the environment.
func NewFromEnv() *Service {
	keys := BlocklistKeys{
		SpamhausDQS: strings.TrimSpace(os.Getenv(EnvSpamhausDQSKey)),
		Abusix:      strings.TrimSpace(os.Getenv(EnvAbusixKey)),
	}
	var rc *RspamdClient
	if u := strings.TrimSpace(os.Getenv(EnvRspamdURL)); u != "" {
		rc = NewRspamdClient(u, os.Getenv(EnvRspamdPassword), &http.Client{Timeout: rspamdTimeout})
	}
	return New(Options{
		Blocklists: SelectBlocklists(os.Getenv(EnvBlocklists), keys),
		Keys:       keys,
		Rspamd:     rc,
		Branding:   BrandingFromEnv(os.Getenv),
		HeloName:   strings.TrimSpace(os.Getenv(EnvHeloName)),
	})
}

// BrandingFromEnv reads the brand, accent and CTA, dropping unsafe values.
func BrandingFromEnv(get func(string) string) Branding {
	b := Branding{Brand: "Sendwell", Accent: defaultAccent}
	if v := strings.TrimSpace(get(EnvBrand)); v != "" && len(v) <= 60 && !strings.ContainsAny(v, "<>\"'`\r\n") {
		b.Brand = v
	}
	if v := strings.TrimSpace(get(EnvAccent)); validHexColor(v) {
		b.Accent = v
	}
	if v := strings.TrimSpace(get(EnvCTAURL)); validCTAURL(v) {
		b.CTAURL = v
	}
	return b
}

// Branding returns the configured brand for the public config endpoint.
func (s *Service) Branding() Branding { return s.branding }

// RspamdConfigured reports whether a spam check uses Rspamd.
func (s *Service) RspamdConfigured() bool { return s.rspamd != nil }

// Blocklists returns the lists a blocklist check queries.
func (s *Service) Blocklists() []Blocklist { return s.blocklists }

const (
	lookupTimeout   = 4 * time.Second
	smtpDialTimeout = 8 * time.Second
	smtpTotalBudget = 20 * time.Second
	rspamdTimeout   = 15 * time.Second
)

func (s *Service) lookupTXT(ctx context.Context, name string) ([]string, error) {
	c, cancel := context.WithTimeout(ctx, lookupTimeout)
	defer cancel()
	return s.resolver.LookupTXT(c, name)
}

func (s *Service) lookupMX(ctx context.Context, name string) ([]*net.MX, error) {
	c, cancel := context.WithTimeout(ctx, lookupTimeout)
	defer cancel()
	return s.resolver.LookupMX(c, name)
}

func (s *Service) lookupIP(ctx context.Context, host string) ([]net.IP, error) {
	c, cancel := context.WithTimeout(ctx, lookupTimeout)
	defer cancel()
	return s.resolver.LookupIP(c, "ip", host)
}

// notFound reports a DNS answer that proves the name has no records.
func notFound(err error) bool {
	if err == nil {
		return false
	}
	if de, ok := err.(*net.DNSError); ok {
		return de.IsNotFound
	}
	return false
}

// PublicIP reports whether an address is on the public internet.
func (s *Service) PublicIP(ip net.IP) bool { return s.publicIP(ip) }
