package config

import "testing"

func TestVerifyMaxAgeDays(t *testing.T) {
	for raw, want := range map[string]int{"": 30, "14": 14, "0": 0, "-3": 0, "9999": 365, "soon": 30} {
		t.Setenv("EMAIL_VERIFY_MAX_AGE_DAYS", raw)
		if got := VerifyMaxAgeDays(); got != want {
			t.Errorf("%q: got %d, want %d", raw, got, want)
		}
	}
}

func TestVerifyProbeRatesAndHosts(t *testing.T) {
	t.Setenv("EMAIL_VERIFY_DOMAIN_PER_MINUTE", "")
	t.Setenv("EMAIL_VERIFY_PER_MINUTE", "0")
	if d, g := VerifyProbeRates(); d != 20 || g != 1 {
		t.Fatalf("rates %d %d", d, g)
	}
	t.Setenv("EMAIL_VERIFY_PORT_CHECK_HOSTS", " mx.a.com, ,mx.b.com ")
	if h := VerifyPortCheckHosts(); len(h) != 2 || h[1] != "mx.b.com" {
		t.Fatalf("hosts %v", h)
	}
}
