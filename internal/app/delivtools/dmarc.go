package delivtools

import (
	"context"
	"strconv"
	"strings"

	"golang.org/x/net/publicsuffix"
)

// DMARCReport is the policy a receiver applies to the domain's mail.
type DMARCReport struct {
	Found           bool     `json:"found"`
	Record          string   `json:"record,omitempty"`
	RecordDomain    string   `json:"record_domain,omitempty"`
	Inherited       bool     `json:"inherited"`
	RecordCount     int      `json:"record_count"`
	Policy          string   `json:"policy,omitempty"`
	SubdomainPolicy string   `json:"subdomain_policy,omitempty"`
	Pct             int      `json:"pct"`
	RUA             []string `json:"rua,omitempty"`
	RUF             []string `json:"ruf,omitempty"`
	ADKIM           string   `json:"adkim,omitempty"`
	ASPF            string   `json:"aspf,omitempty"`
	LookupFailed    bool     `json:"lookup_failed"`
}

func dmarcRecords(txts []string) []string {
	var out []string
	for _, t := range txts {
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(t)), "v=dmarc1") {
			out = append(out, strings.TrimSpace(t))
		}
	}
	return out
}

// parseDMARCTags splits a record into lowercased tag names and trimmed values.
func parseDMARCTags(record string) map[string]string {
	tags := map[string]string{}
	for _, part := range strings.Split(record, ";") {
		k, v, ok := strings.Cut(part, "=")
		if !ok {
			continue
		}
		tags[strings.ToLower(strings.TrimSpace(k))] = strings.TrimSpace(v)
	}
	return tags
}

func splitURIs(v string) []string {
	var out []string
	for _, u := range strings.Split(v, ",") {
		if u = strings.TrimSpace(u); u != "" {
			out = append(out, u)
		}
	}
	return out
}

// checkDMARC reads the domain's DMARC record, falling back to the
// organizational domain as RFC 7489 section 6.6.3 does.
func (s *Service) checkDMARC(ctx context.Context, domain string) (DMARCReport, []Finding) {
	rep := DMARCReport{Pct: 100}
	lookup := func(d string) ([]string, bool) {
		txts, err := s.lookupTXT(ctx, "_dmarc."+d)
		if err != nil && !notFound(err) {
			return nil, false
		}
		return dmarcRecords(txts), true
	}
	recs, ok := lookup(domain)
	rep.RecordDomain = domain
	if ok && len(recs) == 0 {
		if org, err := publicsuffix.EffectiveTLDPlusOne(domain); err == nil && org != domain {
			if orgRecs, orgOK := lookup(org); orgOK && len(orgRecs) > 0 {
				recs, rep.RecordDomain, rep.Inherited = orgRecs, org, true
			} else if !orgOK {
				ok = false
			}
		}
	}
	if !ok {
		rep.LookupFailed = true
		return rep, []Finding{{Severity: SeverityInfo, Area: "dmarc", Title: "We could not read your DMARC record right now",
			Detail: "The DNS lookup timed out or failed.", Fix: "Try again in a minute."}}
	}
	rep.RecordCount = len(recs)
	if len(recs) == 0 {
		return rep, []Finding{{Severity: SeverityCritical, Area: "dmarc", Title: "No DMARC record found",
			Detail: "Gmail and Yahoo require a DMARC record from bulk senders, and without one you get no reports about who sends as you.",
			Fix:    "Publish a TXT record at _dmarc." + domain + " such as \"v=DMARC1; p=none; rua=mailto:dmarc@" + domain + "\", then tighten p once reports look clean."}}
	}
	rep.Found = true
	rep.Record = recs[0]
	tags := parseDMARCTags(rep.Record)
	rep.Policy = strings.ToLower(tags["p"])
	rep.SubdomainPolicy = strings.ToLower(tags["sp"])
	rep.ADKIM = strings.ToLower(tags["adkim"])
	rep.ASPF = strings.ToLower(tags["aspf"])
	rep.RUA = splitURIs(tags["rua"])
	rep.RUF = splitURIs(tags["ruf"])
	if v, ok := tags["pct"]; ok {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 && n <= 100 {
			rep.Pct = n
		}
	}

	var out []Finding
	if rep.Inherited {
		out = append(out, Finding{Severity: SeverityInfo, Area: "dmarc", Title: "DMARC is inherited from " + rep.RecordDomain,
			Detail: "This subdomain has no record of its own, so the parent domain's policy applies."})
	}
	if len(recs) > 1 {
		out = append(out, Finding{Severity: SeverityCritical, Area: "dmarc", Title: "More than one DMARC record found",
			Detail: "Receivers ignore DMARC entirely when there is more than one record.",
			Fix:    "Keep one record at _dmarc." + rep.RecordDomain + " and delete the rest."})
	}
	policy := rep.Policy
	if rep.Inherited && rep.SubdomainPolicy != "" {
		policy = rep.SubdomainPolicy
	}
	switch policy {
	case "reject", "quarantine":
		out = append(out, Finding{Severity: SeverityOK, Area: "dmarc", Title: "DMARC policy is " + policy})
	case "none":
		out = append(out, Finding{Severity: SeverityWarning, Area: "dmarc", Title: "DMARC policy is none (monitoring only)",
			Detail: "This meets the Gmail and Yahoo minimum, but spoofed mail using your domain is still delivered.",
			Fix:    "Once your reports show every legitimate sender passing, move to p=quarantine, then p=reject."})
	default:
		out = append(out, Finding{Severity: SeverityCritical, Area: "dmarc", Title: "DMARC record has no valid p= policy",
			Detail: "Without p=none, quarantine or reject the record is invalid.",
			Fix:    "Add p=none right after v=DMARC1."})
	}
	if rep.Pct < 100 && (policy == "reject" || policy == "quarantine") {
		out = append(out, Finding{Severity: SeverityInfo, Area: "dmarc", Title: "DMARC applies to " + strconv.Itoa(rep.Pct) + "% of failing mail",
			Fix: "Raise pct to 100 (or remove it) once you are confident in the policy."})
	}
	if len(rep.RUA) == 0 {
		out = append(out, Finding{Severity: SeverityWarning, Area: "dmarc", Title: "DMARC has no rua address for reports",
			Detail: "Without aggregate reports you cannot see who is sending as your domain or whether your own mail passes.",
			Fix:    "Add rua=mailto:dmarc@" + rep.RecordDomain + " (or the address of a DMARC report service)."})
	} else {
		out = append(out, Finding{Severity: SeverityOK, Area: "dmarc", Title: "DMARC aggregate reports are enabled"})
	}
	return rep, out
}
