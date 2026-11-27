package delivtools

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"testing"
)

func rsaRecord(t *testing.T, bits int) string {
	t.Helper()
	k, err := rsa.GenerateKey(rand.Reader, bits)
	if err != nil {
		t.Fatal(err)
	}
	der, _ := x509.MarshalPKIXPublicKey(&k.PublicKey)
	return "v=DKIM1; k=rsa; p=" + base64.StdEncoding.EncodeToString(der)
}

func TestDKIMSelectors(t *testing.T) {
	r := newFake()
	r.txt["google._domainkey.acme.com"] = []string{rsaRecord(t, 2048)}
	r.txt["selector1._domainkey.acme.com"] = []string{rsaRecord(t, 1024) + "; t=y"}
	r.txt["default._domainkey.acme.com"] = []string{"v=DKIM1; p="}
	r.txt["custom._domainkey.acme.com"] = []string{"v=DKIM1; k=ed25519; p=" + base64.StdEncoding.EncodeToString(make([]byte, 32))}
	s := testService(r, nil)
	rep := s.CheckDKIM(context.Background(), "acme.com", "custom")
	if len(rep.Selectors) != 6 {
		t.Fatalf("selectors = %d", len(rep.Selectors))
	}
	by := map[string]SelectorResult{}
	for _, sr := range rep.Selectors {
		by[sr.Selector] = sr
	}
	if g := by["google"]; !g.Found || g.KeyBits != 2048 || g.KeyType != "rsa" {
		t.Errorf("google = %+v", g)
	}
	if s1 := by["selector1"]; s1.KeyBits != 1024 || !s1.Testing {
		t.Errorf("selector1 = %+v", s1)
	}
	if d := by["default"]; !d.Found || !d.Revoked {
		t.Errorf("default = %+v", d)
	}
	if c := by["custom"]; c.KeyType != "ed25519" || c.KeyBits != 256 {
		t.Errorf("custom = %+v", c)
	}
	for _, want := range []struct{ sev, title string }{
		{SeverityOK, "selector google"}, {SeverityWarning, "1024-bit"}, {SeverityInfo, "test mode"}, {SeverityWarning, "revoked"},
	} {
		if !hasFinding(rep.Findings, want.sev, want.title) {
			t.Errorf("missing %s %q in %+v", want.sev, want.title, rep.Findings)
		}
	}
}

func TestDKIMNothingFoundIsNotProofOfAbsence(t *testing.T) {
	s := testService(newFake(), nil)
	rep := s.CheckDKIM(context.Background(), "acme.com", "mine")
	if !hasFinding(rep.Findings, SeverityWarning, "No DKIM key found at the selectors we tried") ||
		!hasFinding(rep.Findings, SeverityWarning, "Selector mine has no DKIM key") {
		t.Fatalf("findings = %+v", rep.Findings)
	}
}

func TestDKIMDiscoveredSelector(t *testing.T) {
	r := newFake()
	r.txt["zoho._domainkey.acme.com"] = []string{rsaRecord(t, 2048)}
	s := testService(r, nil)
	s.discoverDKIM = func(context.Context, string) []string { return []string{"zoho", "google"} }
	rep := s.CheckDKIM(context.Background(), "acme.com", "")
	last := rep.Selectors[len(rep.Selectors)-1]
	if last.Selector != "zoho" || !last.Discovered || rep.Verdict != SeverityOK {
		t.Fatalf("report = %+v", rep)
	}
}

func TestDKIMLookupFailureIsNotMissing(t *testing.T) {
	r := newFake()
	for _, sel := range append(DefaultDKIMSelectors, "mine") {
		r.fail[sel+"._domainkey.acme.com"] = true
	}
	rep := testService(r, nil).CheckDKIM(context.Background(), "acme.com", "mine")
	if rep.Verdict != SeverityInfo || !hasFinding(rep.Findings, SeverityInfo, "could not look up DKIM") {
		t.Fatalf("findings = %+v", rep.Findings)
	}
}
