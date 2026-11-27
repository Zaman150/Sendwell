package delivtools

import (
	"context"
	"sync"
	"time"
)

// DomainReport is the full domain check: SPF, DMARC and MX with STARTTLS.
type DomainReport struct {
	Domain    string    `json:"domain"`
	CheckedAt time.Time `json:"checked_at"`
	Verdict   string    `json:"verdict"`
	Summary   string    `json:"summary"`
	// Incomplete marks a report where a lookup failed, so silence is not health.
	Incomplete bool        `json:"incomplete"`
	SPF        SPFReport   `json:"spf"`
	DMARC      DMARCReport `json:"dmarc"`
	MX         MXSummary   `json:"mx"`
	Findings   []Finding   `json:"findings"`
}

// CheckDomain runs the SPF, DMARC and MX checks for a validated domain.
func (s *Service) CheckDomain(ctx context.Context, domain string) DomainReport {
	rep := DomainReport{Domain: domain, CheckedAt: time.Now().UTC()}
	var spfF, dmarcF, mxF []Finding
	var wg sync.WaitGroup
	wg.Add(3)
	go func() { defer wg.Done(); rep.SPF, spfF = s.checkSPF(ctx, domain) }()
	go func() { defer wg.Done(); rep.DMARC, dmarcF = s.checkDMARC(ctx, domain) }()
	go func() { defer wg.Done(); rep.MX, mxF = s.checkMX(ctx, domain) }()
	wg.Wait()
	rep.Findings = append(append(append([]Finding{}, spfF...), dmarcF...), mxF...)
	rep.Verdict = Worst(rep.Findings)
	rep.Summary = summaryFor(rep.Verdict)
	if rep.SPF.LookupFailed || rep.DMARC.LookupFailed || rep.MX.LookupFailed {
		rep.Incomplete = true
		rep.Summary = "Some DNS lookups failed, so this result is incomplete. Try again in a minute."
	}
	return rep
}

// Worst returns the most severe severity in findings ("ok" when empty).
func Worst(findings []Finding) string {
	rank := map[string]int{SeverityOK: 0, SeverityInfo: 1, SeverityWarning: 2, SeverityCritical: 3}
	worst := SeverityOK
	for _, f := range findings {
		if rank[f.Severity] > rank[worst] {
			worst = f.Severity
		}
	}
	return worst
}

func summaryFor(verdict string) string {
	switch verdict {
	case SeverityCritical:
		return "There are problems that will hurt delivery. Fix the critical items first."
	case SeverityWarning:
		return "The basics are in place, with a few things worth tightening."
	default:
		return "Everything we checked looks healthy."
	}
}
