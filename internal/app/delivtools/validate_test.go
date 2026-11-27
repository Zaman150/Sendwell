package delivtools

import (
	"errors"
	"net"
	"testing"

	"github.com/warmbly/warmbly/internal/pkg/safehttp"
)

func TestNormalizeDomain(t *testing.T) {
	ok := map[string]string{
		"Example.COM":       "example.com",
		" mail.acme.io. ":   "mail.acme.io",
		"bücher.de":         "xn--bcher-kva.de",
		"sub.example.co.uk": "sub.example.co.uk",
	}
	for in, want := range ok {
		got, err := NormalizeDomain(in)
		if err != nil || got != want {
			t.Errorf("NormalizeDomain(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	bad := []string{"", "localhost", "example", "1.2.3.4", "http://example.com", "a b.com", "-bad.com", "bad-.com",
		"user@example.com", "co.uk", "foo.test", "x.local", "a..com", "example.com/path", "[::1]"}
	for _, in := range bad {
		if _, err := NormalizeDomain(in); err == nil {
			t.Errorf("NormalizeDomain(%q) accepted", in)
		}
	}
	if _, err := NormalizeDomain("printer.local"); !errors.Is(err, ErrReservedDomain) {
		t.Errorf("reserved suffix should say so, got %v", err)
	}
}

func TestNormalizeSelector(t *testing.T) {
	for _, s := range []string{"google", "s1", "Selector-2", "k1"} {
		if _, err := NormalizeSelector(s); err != nil {
			t.Errorf("selector %q refused: %v", s, err)
		}
	}
	for _, s := range []string{"", "a.b", "-x", "x-", "a_b", "has space", "x;y", string(make([]byte, 64))} {
		if _, err := NormalizeSelector(s); err == nil {
			t.Errorf("selector %q accepted", s)
		}
	}
}

func TestParseTarget(t *testing.T) {
	public := func(ip net.IP) bool { return !safehttp.IsBlockedIP(ip) }
	ip, d, err := ParseTarget("8.8.8.8", public)
	if err != nil || ip.String() != "8.8.8.8" || d != "" {
		t.Fatalf("public IP: %v %q %v", ip, d, err)
	}
	if _, d, err = ParseTarget("Example.com", public); err != nil || d != "example.com" {
		t.Fatalf("domain: %q %v", d, err)
	}
	for _, in := range []string{"127.0.0.1", "10.1.2.3", "169.254.169.254", "::1", "fd00::1", "192.168.0.1", "100.64.0.1"} {
		if _, _, err := ParseTarget(in, public); !errors.Is(err, ErrPrivateTarget) {
			t.Errorf("%s should be refused as private, got %v", in, err)
		}
	}
	for _, in := range []string{"", "not a host", "1.2.3", "http://x.com"} {
		if _, _, err := ParseTarget(in, public); err == nil {
			t.Errorf("%q accepted", in)
		}
	}
}

func TestParseFrom(t *testing.T) {
	if v, err := ParseFrom(""); err != nil || v != "" {
		t.Fatalf("empty from should be allowed")
	}
	if v, err := ParseFrom("me@acme.com"); err != nil || v != "me@acme.com" {
		t.Fatalf("valid from refused: %v", err)
	}
	for _, in := range []string{"Me <me@acme.com>", "me@acme.com\r\nBcc: x@y.com", "a@b", "x@y.test", "nope"} {
		if _, err := ParseFrom(in); err == nil {
			t.Errorf("%q accepted", in)
		}
	}
}

func TestBrandingFromEnv(t *testing.T) {
	env := map[string]string{EnvBrand: "Acme Mail", EnvAccent: "#112233", EnvCTAURL: "https://acme.com/start"}
	b := BrandingFromEnv(func(k string) string { return env[k] })
	if b.Brand != "Acme Mail" || b.Accent != "#112233" || b.CTAURL != "https://acme.com/start" {
		t.Fatalf("branding = %+v", b)
	}
	env = map[string]string{EnvBrand: "<script>", EnvAccent: "red", EnvCTAURL: "javascript:alert(1)"}
	b = BrandingFromEnv(func(k string) string { return env[k] })
	if b.Brand != "Sendwell" || b.Accent != defaultAccent || b.CTAURL != "" {
		t.Fatalf("unsafe branding kept: %+v", b)
	}
}
