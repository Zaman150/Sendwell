package delivtools

import (
	"context"
	"fmt"
	"net"
	"sort"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/publicsuffix"
)

// List statuses.
const (
	ListStatusListed = "listed"
	ListStatusClear  = "clear"
	ListStatusError  = "error"
)

const (
	maxDomainIPs     = 6
	dnsblConcurrency = 16
)

// CheckedIP is one address checked and where it came from.
type CheckedIP struct {
	IP     string `json:"ip"`
	Source string `json:"source"`
}

// ListResult is one list's answer for one subject (an IP or a domain).
type ListResult struct {
	ListID  string   `json:"list_id"`
	Name    string   `json:"name"`
	Zone    string   `json:"zone"`
	Subject string   `json:"subject"`
	Status  string   `json:"status"`
	Codes   []string `json:"codes,omitempty"`
	Delist  string   `json:"delist,omitempty"`
}

// BlocklistReport is the blocklist check for an IP or a domain.
type BlocklistReport struct {
	Target      string       `json:"target"`
	Kind        string       `json:"kind"`
	CheckedAt   time.Time    `json:"checked_at"`
	Verdict     string       `json:"verdict"`
	IPs         []CheckedIP  `json:"ips"`
	Results     []ListResult `json:"results"`
	ListedCount int          `json:"listed_count"`
	ErrorCount  int          `json:"error_count"`
	Lists       []Blocklist  `json:"lists"`
	SkippedIPv6 int          `json:"skipped_ipv6"`
	Findings    []Finding    `json:"findings"`
}

// CheckBlocklists queries the configured lists for a validated IP or domain.
func (s *Service) CheckBlocklists(ctx context.Context, ip net.IP, domain string) BlocklistReport {
	rep := BlocklistReport{CheckedAt: time.Now().UTC(), Lists: s.blocklists, Results: []ListResult{}}
	if ip != nil {
		rep.Target, rep.Kind = ip.String(), KindIP
		rep.IPs = []CheckedIP{{IP: ip.String(), Source: "entered"}}
	} else {
		rep.Target, rep.Kind = domain, KindDomain
		rep.IPs = s.domainIPs(ctx, domain)
	}

	type job struct {
		list    Blocklist
		subject string
		name    string
	}
	var jobs []job
	for _, b := range s.blocklists {
		zone := b.queryZone(s.keys)
		switch b.Kind {
		case KindIP:
			for _, c := range rep.IPs {
				if net.ParseIP(c.IP).To4() == nil && !b.IPv6 {
					rep.SkippedIPv6++
					continue
				}
				if q := reverseIP(net.ParseIP(c.IP)); q != "" {
					jobs = append(jobs, job{b, c.IP, q + "." + zone})
				}
			}
		case KindDomain:
			if domain != "" {
				org, err := publicsuffix.EffectiveTLDPlusOne(domain)
				if err != nil {
					org = domain
				}
				jobs = append(jobs, job{b, org, org + "." + zone})
			}
		}
	}

	results := make([]ListResult, len(jobs))
	sem := make(chan struct{}, dnsblConcurrency)
	var wg sync.WaitGroup
	for i, j := range jobs {
		wg.Add(1)
		go func(i int, j job) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			status, codes := s.queryList(ctx, j.name)
			results[i] = ListResult{ListID: j.list.ID, Name: j.list.Name, Zone: j.list.Zone, Subject: j.subject,
				Status: status, Codes: codes, Delist: j.list.Delist}
		}(i, j)
	}
	wg.Wait()
	rep.Results = results
	for _, r := range results {
		switch r.Status {
		case ListStatusListed:
			rep.ListedCount++
		case ListStatusError:
			rep.ErrorCount++
		}
	}
	rep.Findings = blocklistFindings(rep)
	rep.Verdict = Worst(rep.Findings)
	return rep
}

// queryList asks one zone about one name. NXDOMAIN is clear; an answer
// counts as a listing only inside 127.0.0.0/8 and outside the error codes.
func (s *Service) queryList(ctx context.Context, name string) (string, []string) {
	ips, err := s.lookupIP4(ctx, name)
	if err != nil {
		if notFound(err) {
			return ListStatusClear, nil
		}
		return ListStatusError, nil
	}
	var codes []string
	for _, ip := range ips {
		v4 := ip.To4()
		if v4 == nil || !listingCode(v4) {
			return ListStatusError, nil
		}
		codes = append(codes, v4.String())
	}
	if len(codes) == 0 {
		return ListStatusClear, nil
	}
	sort.Strings(codes)
	return ListStatusListed, codes
}

// listingCode rejects answers that are refusals, not listings: anything off
// 127/8 (a hijacking resolver), 127.0.0.1 and the 127.255.255.0/24 errors.
func listingCode(v4 net.IP) bool {
	if v4[0] != 127 {
		return false
	}
	if v4[1] == 255 && v4[2] == 255 {
		return false
	}
	return !(v4[1] == 0 && v4[2] == 0 && v4[3] == 1)
}

func (s *Service) lookupIP4(ctx context.Context, name string) ([]net.IP, error) {
	c, cancel := context.WithTimeout(ctx, lookupTimeout)
	defer cancel()
	return s.resolver.LookupIP(c, "ip4", name)
}

// domainIPs collects the public IPv4 addresses behind a domain's MX hosts and
// its own A record, bounded so one check stays a handful of queries.
func (s *Service) domainIPs(ctx context.Context, domain string) []CheckedIP {
	var out []CheckedIP
	seen := map[string]bool{}
	add := func(ips []net.IP, source string, limit int) {
		n := 0
		for _, ip := range ips {
			v4 := ip.To4()
			if v4 == nil || !s.publicIP(v4) || seen[v4.String()] || len(out) >= maxDomainIPs || n >= limit {
				continue
			}
			seen[v4.String()] = true
			out = append(out, CheckedIP{IP: v4.String(), Source: source})
			n++
		}
	}
	if mxs, err := s.lookupMX(ctx, domain); err == nil {
		sort.SliceStable(mxs, func(i, j int) bool { return mxs[i].Pref < mxs[j].Pref })
		for i, mx := range mxs {
			host := strings.TrimSuffix(mx.Host, ".")
			if i >= 3 || host == "" {
				break
			}
			if ips, err := s.lookupIP4(ctx, host); err == nil {
				add(ips, "MX "+strings.ToLower(host), 2)
			}
		}
	}
	if ips, err := s.lookupIP4(ctx, domain); err == nil {
		add(ips, "A record", 2)
	}
	return out
}

// reverseIP builds the DNSBL query label: reversed octets, or nibbles for IPv6.
func reverseIP(ip net.IP) string {
	if ip == nil {
		return ""
	}
	if v4 := ip.To4(); v4 != nil {
		return fmt.Sprintf("%d.%d.%d.%d", v4[3], v4[2], v4[1], v4[0])
	}
	v6 := ip.To16()
	if v6 == nil {
		return ""
	}
	parts := make([]string, 0, 32)
	for i := len(v6) - 1; i >= 0; i-- {
		parts = append(parts, fmt.Sprintf("%x", v6[i]&0x0f), fmt.Sprintf("%x", v6[i]>>4))
	}
	return strings.Join(parts, ".")
}

func blocklistFindings(rep BlocklistReport) []Finding {
	var out []Finding
	if len(rep.IPs) == 0 && rep.Kind == KindDomain {
		out = append(out, Finding{Severity: SeverityInfo, Area: "blocklist", Title: "No public IPv4 address found for " + rep.Target,
			Detail: "We look up the domain's MX hosts and A record; none resolved to a public IPv4 address, so only domain lists were checked."})
	}
	if rep.SkippedIPv6 > 0 {
		out = append(out, Finding{Severity: SeverityInfo, Area: "blocklist", Title: fmt.Sprintf("%d lists were skipped because they only cover IPv4", rep.SkippedIPv6),
			Detail: "Most public blocklists do not list IPv6 addresses. Check the IPv4 address you send from as well."})
	}
	if len(rep.Lists) == 0 {
		out = append(out, Finding{Severity: SeverityInfo, Area: "blocklist", Title: "No blocklists are enabled on this instance"})
		return out
	}
	for _, r := range rep.Results {
		if r.Status != ListStatusListed {
			continue
		}
		fix := "Find and stop the cause first (a compromised account, a bad list, a spike in volume), then request removal"
		if r.Delist != "" {
			fix += " at " + r.Delist
		}
		out = append(out, Finding{Severity: SeverityCritical, Area: "blocklist", Title: r.Subject + " is listed on " + r.Name,
			Detail: "Receivers that use " + r.Name + " may reject or junk mail from it.", Fix: fix + "."})
	}
	if rep.ListedCount == 0 && len(rep.Results) > 0 {
		out = append(out, Finding{Severity: SeverityOK, Area: "blocklist",
			Title: fmt.Sprintf("Not listed on any of the %d lists we checked", len(rep.Lists))})
	}
	if rep.ErrorCount > 0 {
		out = append(out, Finding{Severity: SeverityInfo, Area: "blocklist",
			Title:  fmt.Sprintf("%d lookups did not give a usable answer", rep.ErrorCount),
			Detail: "The list timed out or refused the query. That is not a listing."})
	}
	return out
}
