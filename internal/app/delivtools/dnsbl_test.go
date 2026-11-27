package delivtools

import (
	"context"
	"net"
	"strings"
	"testing"
)

func TestCatalogDecisionsAreRecorded(t *testing.T) {
	seen := map[string]bool{}
	for _, b := range Catalog {
		if seen[b.ID] {
			t.Errorf("duplicate id %s", b.ID)
		}
		seen[b.ID] = true
		if b.Reason == "" || !strings.HasPrefix(b.Source, "http") {
			t.Errorf("%s has no reason or source", b.ID)
		}
		if b.Kind != KindIP && b.Kind != KindDomain {
			t.Errorf("%s kind %q", b.ID, b.Kind)
		}
	}
	for _, id := range []string{"spamhaus-public", "spamrats", "sorbs", "invaluement"} {
		if b, _ := BlocklistByID(id); b.Policy != PolicyExcluded {
			t.Errorf("%s must be excluded", id)
		}
	}
}

func TestSelectBlocklists(t *testing.T) {
	ids := func(ls []Blocklist) string {
		var out []string
		for _, b := range ls {
			out = append(out, b.ID)
		}
		return strings.Join(out, ",")
	}
	def := SelectBlocklists("", BlocklistKeys{})
	for _, b := range def {
		if b.Policy != PolicyDefault {
			t.Errorf("default set includes %s (%s)", b.ID, b.Policy)
		}
	}
	if len(def) != 8 {
		t.Errorf("default set = %s", ids(def))
	}
	// Excluded and unkeyed lists never pass, whatever the operator asks for.
	got := SelectBlocklists("spamcop,spamrats,sorbs,spamhaus,mailspike,unknown", BlocklistKeys{})
	if ids(got) != "spamcop,mailspike" {
		t.Errorf("explicit = %s", ids(got))
	}
	got = SelectBlocklists("default,-uceprotect1,barracuda", BlocklistKeys{SpamhausDQS: "abc123key"})
	s := ids(got)
	if strings.Contains(s, "uceprotect1") || !strings.Contains(s, "barracuda") || !strings.Contains(s, "spamhaus") || !strings.Contains(s, "spamhaus-dbl") {
		t.Errorf("mixed = %s", s)
	}
	// A key that is not a DNS label is ignored rather than spliced into a name.
	if got := SelectBlocklists("spamhaus", BlocklistKeys{SpamhausDQS: "bad.key"}); len(got) != 0 {
		t.Errorf("bad key accepted: %s", ids(got))
	}
}

func TestReverseIP(t *testing.T) {
	if got := reverseIP(net.ParseIP("1.2.3.4")); got != "4.3.2.1" {
		t.Errorf("v4 = %s", got)
	}
	got := reverseIP(net.ParseIP("2001:db8::1"))
	if !strings.HasPrefix(got, "1.0.0.0.") || !strings.HasSuffix(got, ".8.b.d.0.1.0.0.2") || len(strings.Split(got, ".")) != 32 {
		t.Errorf("v6 = %s", got)
	}
}

func TestCheckBlocklistsIP(t *testing.T) {
	r := newFake()
	r.ip["4.3.2.1.bl.spamcop.net"] = []net.IP{net.ParseIP("127.0.0.2")}
	r.ip["4.3.2.1.psbl.surriel.com"] = []net.IP{net.ParseIP("127.255.255.254")} // refusal, not a listing
	r.fail["4.3.2.1.dnsbl.dronebl.org"] = true
	lists := SelectBlocklists("spamcop,psbl,dronebl,0spam", BlocklistKeys{})
	s := testService(r, lists)
	rep := s.CheckBlocklists(context.Background(), net.ParseIP("1.2.3.4").To4(), "")
	status := map[string]string{}
	for _, res := range rep.Results {
		status[res.ListID] = res.Status
	}
	want := map[string]string{"spamcop": ListStatusListed, "psbl": ListStatusError, "dronebl": ListStatusError, "0spam": ListStatusClear}
	for id, st := range want {
		if status[id] != st {
			t.Errorf("%s = %s, want %s", id, status[id], st)
		}
	}
	if rep.ListedCount != 1 || rep.ErrorCount != 2 || rep.Verdict != SeverityCritical {
		t.Errorf("report = %+v", rep)
	}
	if !hasFinding(rep.Findings, SeverityCritical, "listed on SpamCop") {
		t.Errorf("findings = %+v", rep.Findings)
	}
}

func TestCheckBlocklistsDomain(t *testing.T) {
	r := newFake()
	r.mx["acme.com"] = []*net.MX{{Host: "mx2.acme.com.", Pref: 20}, {Host: "mx1.acme.com.", Pref: 10}}
	r.ip["mx1.acme.com"] = []net.IP{net.ParseIP("5.6.7.8"), net.ParseIP("10.0.0.1")}
	r.ip["mx2.acme.com"] = []net.IP{net.ParseIP("5.6.7.9")}
	r.ip["acme.com"] = []net.IP{net.ParseIP("5.6.7.8"), net.ParseIP("9.9.9.9")}
	keys := BlocklistKeys{SpamhausDQS: "k3y"}
	lists := SelectBlocklists("spamcop,spamhaus-dbl", keys)
	s := New(Options{Resolver: r, Blocklists: lists, Keys: keys})
	rep := s.CheckBlocklists(context.Background(), nil, "acme.com")
	var ips []string
	for _, c := range rep.IPs {
		ips = append(ips, c.IP)
	}
	if strings.Join(ips, ",") != "5.6.7.8,5.6.7.9,9.9.9.9" {
		t.Fatalf("ips = %v (private addresses and duplicates must be dropped, MX first)", ips)
	}
	if !r.asked("acme.com.k3y.dbl.dq.spamhaus.net") {
		t.Fatal("domain list was not queried with the key")
	}
	for _, res := range rep.Results {
		if strings.Contains(res.Zone, "k3y") {
			t.Fatalf("key leaked into the response: %+v", res)
		}
	}
	if rep.ListedCount != 0 || !hasFinding(rep.Findings, SeverityOK, "Not listed") {
		t.Fatalf("report = %+v", rep)
	}
}

func TestCheckBlocklistsIPv6SkipsIPv4OnlyLists(t *testing.T) {
	s := testService(newFake(), SelectBlocklists("spamcop", BlocklistKeys{}))
	rep := s.CheckBlocklists(context.Background(), net.ParseIP("2606:4700::1111"), "")
	if len(rep.Results) != 0 || rep.SkippedIPv6 != 1 || !hasFinding(rep.Findings, SeverityInfo, "only cover IPv4") {
		t.Fatalf("report = %+v", rep)
	}
}
