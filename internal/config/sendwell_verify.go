package config

import (
	"net/url"
	"os"
	"strconv"
	"strings"
)

// Defaults for the Sendwell verification settings below.
const (
	DefaultVerifyMaxAgeDays         = 30
	DefaultVerifyProbesPerDomainMin = 20
	DefaultVerifyProbesPerMin       = 120
)

// VerifyMaxAgeDays is how old a verification verdict may be when a lead gets
// its first email (EMAIL_VERIFY_MAX_AGE_DAYS, 0 turns the recheck off).
func VerifyMaxAgeDays() int {
	return envIntBounded("EMAIL_VERIFY_MAX_AGE_DAYS", DefaultVerifyMaxAgeDays, 0, 365)
}

// VerifyProbeRates are the SMTP probe limits per receiving domain and across
// the instance, per minute (EMAIL_VERIFY_DOMAIN_PER_MINUTE, EMAIL_VERIFY_PER_MINUTE).
func VerifyProbeRates() (perDomain, total int) {
	return envIntBounded("EMAIL_VERIFY_DOMAIN_PER_MINUTE", DefaultVerifyProbesPerDomainMin, 1, 600),
		envIntBounded("EMAIL_VERIFY_PER_MINUTE", DefaultVerifyProbesPerMin, 1, 6000)
}

// VerifyPortCheckHosts overrides the mail servers dialled to tell whether
// outbound port 25 works (EMAIL_VERIFY_PORT_CHECK_HOSTS, comma separated).
func VerifyPortCheckHosts() []string {
	var out []string
	for _, h := range strings.Split(os.Getenv("EMAIL_VERIFY_PORT_CHECK_HOSTS"), ",") {
		if h = strings.TrimSpace(h); h != "" {
			out = append(out, h)
		}
	}
	return out
}

func envIntBounded(key string, def, lo, hi int) int {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return def
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return def
	}
	if n < lo {
		return lo
	}
	if n > hi {
		return hi
	}
	return n
}

// VerifyHeloHost is the name the address probe announces: EMAIL_VERIFY_HELO_HOST,
// else the host of APP_URL.
func VerifyHeloHost() string {
	if h := strings.TrimSpace(os.Getenv("EMAIL_VERIFY_HELO_HOST")); h != "" {
		return h
	}
	if u, err := url.Parse(strings.TrimSpace(os.Getenv("APP_URL"))); err == nil {
		return u.Hostname()
	}
	return ""
}
