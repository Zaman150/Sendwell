package delivtools

import (
	"context"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// DefaultDKIMSelectors are the selectors every DKIM check probes.
var DefaultDKIMSelectors = []string{"google", "selector1", "selector2", "default", "k1"}

// SelectorResult is what one selector published.
type SelectorResult struct {
	Selector string `json:"selector"`
	Found    bool   `json:"found"`
	Record   string `json:"record,omitempty"`
	KeyType  string `json:"key_type,omitempty"`
	KeyBits  int    `json:"key_bits,omitempty"`
	Revoked  bool   `json:"revoked"`
	Testing  bool   `json:"testing"`
	// Discovered marks a selector found through the domain's provider hints.
	Discovered   bool `json:"discovered"`
	LookupFailed bool `json:"lookup_failed"`
}

// DKIMReport is the DKIM check for one domain.
type DKIMReport struct {
	Domain    string           `json:"domain"`
	CheckedAt time.Time        `json:"checked_at"`
	Verdict   string           `json:"verdict"`
	Selectors []SelectorResult `json:"selectors"`
	Findings  []Finding        `json:"findings"`
}

// CheckDKIM probes the default selectors plus an optional validated one, and
// asks dnsauth for any selector the domain's provider is known to use.
func (s *Service) CheckDKIM(ctx context.Context, domain, extra string) DKIMReport {
	rep := DKIMReport{Domain: domain, CheckedAt: time.Now().UTC()}
	selectors := slices.Clone(DefaultDKIMSelectors)
	if extra != "" && !slices.Contains(selectors, extra) {
		selectors = append(selectors, extra)
	}
	rep.Selectors = make([]SelectorResult, len(selectors))
	var discovered []string
	var wg sync.WaitGroup
	for i, sel := range selectors {
		wg.Add(1)
		go func(i int, sel string) {
			defer wg.Done()
			rep.Selectors[i] = s.lookupSelector(ctx, domain, sel)
		}(i, sel)
	}
	if s.discoverDKIM != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c, cancel := context.WithTimeout(ctx, 15*time.Second)
			defer cancel()
			discovered = s.discoverDKIM(c, domain)
		}()
	}
	wg.Wait()
	for _, sel := range discovered {
		if slices.Contains(selectors, sel) || len(rep.Selectors) >= 12 {
			continue
		}
		r := s.lookupSelector(ctx, domain, sel)
		if r.Found {
			r.Discovered = true
			rep.Selectors = append(rep.Selectors, r)
		}
	}
	rep.Findings = dkimFindings(domain, extra, rep.Selectors)
	rep.Verdict = Worst(rep.Findings)
	return rep
}

func (s *Service) lookupSelector(ctx context.Context, domain, sel string) SelectorResult {
	r := SelectorResult{Selector: sel}
	txts, err := s.lookupTXT(ctx, sel+"._domainkey."+domain)
	if err != nil && !notFound(err) {
		r.LookupFailed = true
		return r
	}
	// Long keys arrive split into several strings; Go joins each record's
	// strings, so each element is one complete record.
	for _, t := range txts {
		tags := parseDMARCTags(t)
		v := strings.ToLower(tags["v"])
		_, hasP := tags["p"]
		if (v != "" && v != "dkim1") || !hasP {
			continue
		}
		r.Found = true
		r.Record = truncate(strings.TrimSpace(t), 600)
		r.KeyType = strings.ToLower(tags["k"])
		if r.KeyType == "" {
			r.KeyType = "rsa"
		}
		r.Testing = slices.Contains(strings.Split(strings.ToLower(strings.ReplaceAll(tags["t"], " ", "")), ":"), "y")
		p := strings.Join(strings.Fields(tags["p"]), "")
		if p == "" {
			r.Revoked = true
			break
		}
		r.KeyBits = keyBits(r.KeyType, p)
		break
	}
	return r
}

// keyBits returns the public key size, 0 when it cannot be parsed.
func keyBits(keyType, p string) int {
	der, err := base64.StdEncoding.DecodeString(p)
	if err != nil {
		return 0
	}
	if keyType == "ed25519" {
		if len(der) == 32 {
			return 256
		}
		return 0
	}
	if pub, err := x509.ParsePKIXPublicKey(der); err == nil {
		if k, ok := pub.(*rsa.PublicKey); ok {
			return k.N.BitLen()
		}
	}
	if k, err := x509.ParsePKCS1PublicKey(der); err == nil {
		return k.N.BitLen()
	}
	return 0
}

func dkimFindings(domain, extra string, sels []SelectorResult) []Finding {
	var out []Finding
	working, failed := 0, 0
	for _, r := range sels {
		switch {
		case !r.Found:
			if r.LookupFailed {
				failed++
			}
			if r.Selector == extra && extra != "" {
				if r.LookupFailed {
					out = append(out, Finding{Severity: SeverityInfo, Area: "dkim", Title: "Could not look up selector " + r.Selector, Detail: "The lookup failed; try again in a minute."})
					continue
				}
				out = append(out, Finding{Severity: SeverityWarning, Area: "dkim", Title: "Selector " + r.Selector + " has no DKIM key",
					Detail: "No DKIM key is published at " + r.Selector + "._domainkey." + domain + ".",
					Fix:    "Check the selector name in your provider's DKIM settings (it is the s= value in a sent message's DKIM-Signature header)."})
			}
		case r.Revoked:
			out = append(out, Finding{Severity: SeverityWarning, Area: "dkim", Title: "Selector " + r.Selector + " is revoked (empty key)",
				Detail: "Mail signed with this selector fails DKIM.", Fix: "Remove the record, or publish the current key if you still sign with it."})
		default:
			working++
			switch {
			case r.KeyType == "rsa" && r.KeyBits > 0 && r.KeyBits < 1024:
				out = append(out, Finding{Severity: SeverityCritical, Area: "dkim", Title: "Selector " + r.Selector + " uses a weak key", Detail: strconv.Itoa(r.KeyBits) + "-bit RSA keys are rejected by major providers.",
					Fix: "Rotate to a 2048-bit key."})
			case r.KeyType == "rsa" && r.KeyBits > 0 && r.KeyBits < 2048:
				out = append(out, Finding{Severity: SeverityWarning, Area: "dkim", Title: "Selector " + r.Selector + " uses a 1024-bit key",
					Detail: "It still verifies, but 2048 bits is the current recommendation.", Fix: "Rotate to a 2048-bit key when your provider allows it."})
			default:
				out = append(out, Finding{Severity: SeverityOK, Area: "dkim", Title: "DKIM key found at selector " + r.Selector})
			}
			if r.Testing {
				out = append(out, Finding{Severity: SeverityInfo, Area: "dkim", Title: "Selector " + r.Selector + " is in test mode (t=y)",
					Detail: "Some receivers treat test-mode signatures as unsigned.", Fix: "Remove t=y once signing works."})
			}
		}
	}
	if working == 0 && failed == len(sels) {
		return append(out, Finding{Severity: SeverityInfo, Area: "dkim", Title: "We could not look up DKIM right now", Fix: "Try again in a minute."})
	}
	if working == 0 {
		out = append(out, Finding{Severity: SeverityWarning, Area: "dkim", Title: "No DKIM key found at the selectors we tried",
			Detail: "DKIM selectors cannot be listed from DNS, so this does not prove DKIM is missing. Gmail and Yahoo require DKIM from bulk senders.",
			Fix:    "Enter the selector from your provider's DKIM settings, or from the s= value of a DKIM-Signature header in a message you sent."})
	}
	return out
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
