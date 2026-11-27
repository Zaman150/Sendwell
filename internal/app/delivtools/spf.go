package delivtools

import (
	"context"
	"fmt"
	"strings"
)

// spfLookupLimit is RFC 7208 section 4.6.4: more DNS-querying terms than this
// is a permanent error, so receivers treat the record as if it were broken.
const (
	spfLookupLimit = 10
	spfVoidLimit   = 2
	// spfMaxFetches bounds our own work on a deeply nested or looping record.
	spfMaxFetches = 25
	spfMaxDepth   = 10
)

// SPFReport is what the domain's SPF record says and costs.
type SPFReport struct {
	Found        bool     `json:"found"`
	Record       string   `json:"record,omitempty"`
	RecordCount  int      `json:"record_count"`
	Lookups      int      `json:"lookups"`
	LookupLimit  int      `json:"lookup_limit"`
	VoidLookups  int      `json:"void_lookups"`
	All          string   `json:"all,omitempty"`
	Redirect     string   `json:"redirect,omitempty"`
	Includes     []string `json:"includes,omitempty"`
	UsesPTR      bool     `json:"uses_ptr"`
	Loop         bool     `json:"loop"`
	Truncated    bool     `json:"truncated"`
	LookupFailed bool     `json:"lookup_failed"`
}

func spfRecords(txts []string) []string {
	var out []string
	for _, t := range txts {
		f := strings.Fields(strings.ToLower(strings.TrimSpace(t)))
		if len(f) > 0 && f[0] == "v=spf1" {
			out = append(out, strings.TrimSpace(t))
		}
	}
	return out
}

// spfWalker counts DNS-querying terms across include and redirect chains.
type spfWalker struct {
	s       *Service
	ctx     context.Context
	fetches int
	lookups int
	voids   int
	ptr     bool
	loop    bool
	trunc   bool
}

func (w *spfWalker) fetch(domain string) (string, bool) {
	if w.fetches >= spfMaxFetches {
		w.trunc = true
		return "", false
	}
	w.fetches++
	txts, err := w.s.lookupTXT(w.ctx, domain)
	recs := spfRecords(txts)
	if err != nil || len(recs) == 0 {
		if err == nil || notFound(err) {
			w.voids++
		}
		return "", false
	}
	return recs[0], true
}

// walk counts the terms in record; visited guards against include loops.
func (w *spfWalker) walk(record string, depth int, visited map[string]bool) {
	if depth > spfMaxDepth {
		w.trunc = true
		return
	}
	for _, term := range strings.Fields(record)[1:] {
		term = strings.ToLower(term)
		mech := strings.TrimLeft(term, "+-~?")
		name, arg, _ := strings.Cut(mech, ":")
		if strings.HasPrefix(mech, "redirect=") {
			name, arg = "redirect", strings.TrimPrefix(mech, "redirect=")
		}
		name, _, _ = strings.Cut(name, "/")
		switch name {
		case "a", "mx", "exists":
			w.lookups++
		case "ptr":
			w.lookups++
			w.ptr = true
		case "include", "redirect":
			w.lookups++
			if arg == "" || strings.Contains(arg, "%") {
				continue
			}
			if visited[arg] {
				w.loop = true
				continue
			}
			visited[arg] = true
			if rec, ok := w.fetch(arg); ok {
				w.walk(rec, depth+1, visited)
			}
		}
	}
}

// checkSPF reads and evaluates the SPF record of domain.
func (s *Service) checkSPF(ctx context.Context, domain string) (SPFReport, []Finding) {
	rep := SPFReport{LookupLimit: spfLookupLimit}
	txts, err := s.lookupTXT(ctx, domain)
	if err != nil && !notFound(err) {
		rep.LookupFailed = true
		return rep, []Finding{{Severity: SeverityInfo, Area: "spf", Title: "We could not read your SPF record right now",
			Detail: "The DNS lookup timed out or failed.", Fix: "Try again in a minute."}}
	}
	recs := spfRecords(txts)
	rep.RecordCount = len(recs)
	if len(recs) == 0 {
		return rep, []Finding{{Severity: SeverityCritical, Area: "spf", Title: "No SPF record found",
			Detail: "Receivers cannot tell which servers may send mail for " + domain + ", and Gmail and Yahoo require SPF from bulk senders.",
			Fix:    "Publish one TXT record on " + domain + " such as \"v=spf1 include:_spf.google.com ~all\", using the include your mail provider documents."}}
	}
	rep.Found = true
	rep.Record = recs[0]

	var out []Finding
	if len(recs) > 1 {
		out = append(out, Finding{Severity: SeverityCritical, Area: "spf", Title: fmt.Sprintf("%d SPF records found, only one is allowed", len(recs)),
			Detail: "With more than one record every receiver treats SPF as broken (permerror).",
			Fix:    "Merge them into a single record that lists every sender, then delete the others."})
	}

	w := &spfWalker{s: s, ctx: ctx}
	visited := map[string]bool{domain: true}
	w.walk(rep.Record, 0, visited)
	rep.Lookups, rep.VoidLookups, rep.UsesPTR, rep.Loop, rep.Truncated = w.lookups, w.voids, w.ptr, w.loop, w.trunc

	for _, term := range strings.Fields(strings.ToLower(rep.Record))[1:] {
		switch {
		case strings.HasPrefix(term, "include:"):
			rep.Includes = append(rep.Includes, strings.TrimPrefix(term, "include:"))
		case strings.HasPrefix(term, "redirect="):
			rep.Redirect = strings.TrimPrefix(term, "redirect=")
		case strings.TrimLeft(term, "+-~?") == "all":
			q := term[:len(term)-3]
			if q == "" {
				q = "+"
			}
			rep.All = q + "all"
		}
	}

	switch {
	case rep.Lookups > spfLookupLimit:
		out = append(out, Finding{Severity: SeverityCritical, Area: "spf", Title: fmt.Sprintf("SPF needs %d DNS lookups, the limit is %d", rep.Lookups, spfLookupLimit),
			Detail: "Past ten lookups receivers stop evaluating and treat SPF as failed, so legitimate mail can fail authentication.",
			Fix:    "Remove includes for services you no longer use, or replace includes with the ip4:/ip6: ranges they publish."})
	case rep.Lookups >= spfLookupLimit-2:
		out = append(out, Finding{Severity: SeverityWarning, Area: "spf", Title: fmt.Sprintf("SPF uses %d of %d DNS lookups", rep.Lookups, spfLookupLimit),
			Detail: "One more sending service could push it over the limit.",
			Fix:    "Prune includes you no longer need before adding another provider."})
	default:
		out = append(out, Finding{Severity: SeverityOK, Area: "spf", Title: fmt.Sprintf("SPF uses %d of %d DNS lookups", rep.Lookups, spfLookupLimit)})
	}
	if rep.VoidLookups > spfVoidLimit {
		out = append(out, Finding{Severity: SeverityWarning, Area: "spf", Title: fmt.Sprintf("%d includes point at names with no SPF record", rep.VoidLookups),
			Detail: "More than two empty lookups is itself an SPF error at many receivers.",
			Fix:    "Remove includes for domains that no longer publish SPF."})
	}
	if rep.Loop {
		out = append(out, Finding{Severity: SeverityCritical, Area: "spf", Title: "SPF includes loop back on themselves",
			Fix: "Remove the include that points back to a record already in the chain."})
	}
	if rep.UsesPTR {
		out = append(out, Finding{Severity: SeverityWarning, Area: "spf", Title: "SPF uses the ptr mechanism",
			Detail: "ptr is deprecated (RFC 7208), slow, and ignored by some receivers.",
			Fix:    "Replace ptr with ip4:/ip6: ranges or the include your provider documents."})
	}
	switch rep.All {
	case "+all":
		out = append(out, Finding{Severity: SeverityCritical, Area: "spf", Title: "SPF ends in +all, which lets anyone send as you",
			Fix: "Change +all to ~all (or -all once you are sure every sender is listed)."})
	case "?all":
		out = append(out, Finding{Severity: SeverityWarning, Area: "spf", Title: "SPF ends in ?all (neutral)",
			Detail: "Neutral gives receivers no guidance about unlisted senders.",
			Fix:    "Use ~all, or -all once every legitimate sender is listed."})
	case "~all", "-all":
		out = append(out, Finding{Severity: SeverityOK, Area: "spf", Title: "SPF ends in " + rep.All})
	default:
		if rep.Redirect == "" {
			out = append(out, Finding{Severity: SeverityWarning, Area: "spf", Title: "SPF has no all mechanism",
				Detail: "Without one, unlisted senders get a neutral result.",
				Fix:    "End the record with ~all."})
		}
	}
	return rep, out
}
