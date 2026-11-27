package delivtools

import (
	"errors"
	"net"
	"net/mail"
	"net/url"
	"regexp"
	"strings"

	"golang.org/x/net/idna"
	"golang.org/x/net/publicsuffix"
)

// Validation errors, phrased for the person who typed the value.
var (
	ErrInvalidDomain   = errors.New("enter a domain name such as example.com")
	ErrReservedDomain  = errors.New("that domain is reserved and never resolves on the internet")
	ErrInvalidSelector = errors.New("a DKIM selector is one DNS label: letters, digits and hyphens, up to 63 characters")
	ErrInvalidTarget   = errors.New("enter a public IPv4 or IPv6 address, or a domain name")
	ErrPrivateTarget   = errors.New("only public internet addresses can be checked")
	ErrInvalidFrom     = errors.New("enter a single email address such as you@example.com")
)

var (
	labelRe    = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)
	hexColorRe = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
)

// reservedSuffixes never resolve on the public internet (RFC 2606, 6761, 6762, 8375).
var reservedSuffixes = []string{"test", "example", "invalid", "localhost", "local", "home.arpa", "internal", "lan", "corp"}

// NormalizeDomain returns the ASCII (punycode) form of a user-typed domain, or
// an error when it is not a public, registrable host name.
func NormalizeDomain(in string) (string, error) {
	d := strings.ToLower(strings.TrimSpace(in))
	d = strings.TrimSuffix(d, ".")
	if d == "" || len(d) > 253 || strings.ContainsAny(d, " /\\:@?#[]") {
		return "", ErrInvalidDomain
	}
	if net.ParseIP(d) != nil {
		return "", ErrInvalidDomain
	}
	ascii, err := idna.Lookup.ToASCII(d)
	if err != nil || ascii == "" || len(ascii) > 253 {
		return "", ErrInvalidDomain
	}
	labels := strings.Split(ascii, ".")
	if len(labels) < 2 {
		return "", ErrInvalidDomain
	}
	for _, l := range labels {
		if !labelRe.MatchString(l) {
			return "", ErrInvalidDomain
		}
	}
	// A top-level label is never all digits (RFC 3696), so "1.2.3" is a typo'd IP.
	if strings.Trim(labels[len(labels)-1], "0123456789") == "" {
		return "", ErrInvalidDomain
	}
	for _, s := range reservedSuffixes {
		if ascii == s || strings.HasSuffix(ascii, "."+s) {
			return "", ErrReservedDomain
		}
	}
	// A bare public suffix (co.uk, github.io) has no owner to fix it.
	if _, err := publicsuffix.EffectiveTLDPlusOne(ascii); err != nil {
		return "", ErrInvalidDomain
	}
	return ascii, nil
}

// NormalizeSelector validates a user-entered DKIM selector as one DNS label.
func NormalizeSelector(in string) (string, error) {
	s := strings.ToLower(strings.TrimSpace(in))
	if !labelRe.MatchString(s) {
		return "", ErrInvalidSelector
	}
	return s, nil
}

// ParseTarget reads a blocklist target: a public IP, or a domain.
func ParseTarget(in string, publicIP func(net.IP) bool) (ip net.IP, domain string, err error) {
	t := strings.TrimSpace(in)
	if t == "" || len(t) > 253 {
		return nil, "", ErrInvalidTarget
	}
	if parsed := net.ParseIP(strings.Trim(t, "[]")); parsed != nil {
		if !publicIP(parsed) {
			return nil, "", ErrPrivateTarget
		}
		if v4 := parsed.To4(); v4 != nil {
			parsed = v4
		}
		return parsed, "", nil
	}
	d, err := NormalizeDomain(t)
	if err != nil {
		if errors.Is(err, ErrReservedDomain) {
			return nil, "", err
		}
		return nil, "", ErrInvalidTarget
	}
	return nil, d, nil
}

// ParseFrom validates an optional From address for the spam check.
func ParseFrom(in string) (string, error) {
	t := strings.TrimSpace(in)
	if t == "" {
		return "", nil
	}
	if len(t) > 254 || strings.ContainsAny(t, "\r\n<>\" ,;") {
		return "", ErrInvalidFrom
	}
	a, err := mail.ParseAddress(t)
	if err != nil || a.Name != "" || a.Address != t {
		return "", ErrInvalidFrom
	}
	at := strings.LastIndexByte(t, '@')
	if at <= 0 {
		return "", ErrInvalidFrom
	}
	if _, err := NormalizeDomain(t[at+1:]); err != nil {
		return "", ErrInvalidFrom
	}
	return t, nil
}

func validHexColor(v string) bool { return hexColorRe.MatchString(v) }

// validCTAURL accepts only absolute https URLs (http for localhost in dev).
func validCTAURL(v string) bool {
	if v == "" || len(v) > 500 {
		return false
	}
	u, err := url.Parse(v)
	if err != nil || u.Host == "" || u.User != nil {
		return false
	}
	if u.Scheme == "https" {
		return true
	}
	return u.Scheme == "http" && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1")
}
