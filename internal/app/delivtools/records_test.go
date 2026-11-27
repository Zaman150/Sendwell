package delivtools

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

func TestSPFHealthy(t *testing.T) {
	r := newFake()
	r.txt["acme.com"] = []string{"google-site-verification=x", "v=spf1 include:_spf.google.com -all"}
	r.txt["_spf.google.com"] = []string{"v=spf1 include:_netblocks.google.com ~all"}
	r.txt["_netblocks.google.com"] = []string{"v=spf1 ip4:1.2.3.0/24 ~all"}
	rep, fs := testService(r, nil).checkSPF(context.Background(), "acme.com")
	if !rep.Found || rep.Lookups != 2 || rep.All != "-all" || len(rep.Includes) != 1 {
		t.Fatalf("report = %+v", rep)
	}
	if Worst(fs) != SeverityOK {
		t.Fatalf("healthy SPF produced %+v", fs)
	}
}

func TestSPFTooManyLookups(t *testing.T) {
	r := newFake()
	rec := "v=spf1"
	for i := range 6 {
		name := fmt.Sprintf("s%d.example.net", i)
		rec += " include:" + name
		r.txt[name] = []string{"v=spf1 a mx ~all"}
	}
	r.txt["acme.com"] = []string{rec + " ~all"}
	rep, fs := testService(r, nil).checkSPF(context.Background(), "acme.com")
	if rep.Lookups != 18 {
		t.Fatalf("lookups = %d, want 18", rep.Lookups)
	}
	if !hasFinding(fs, SeverityCritical, "18 DNS lookups") {
		t.Fatalf("missing limit finding: %+v", fs)
	}
}

func TestSPFProblems(t *testing.T) {
	r := newFake()
	r.txt["multi.com"] = []string{"v=spf1 -all", "v=spf1 ~all"}
	r.txt["open.com"] = []string{"v=spf1 ptr +all"}
	r.txt["loop.com"] = []string{"v=spf1 include:loop2.com ~all"}
	r.txt["loop2.com"] = []string{"v=spf1 include:loop.com ~all"}
	r.txt["noall.com"] = []string{"v=spf1 ip4:1.2.3.4"}
	s := testService(r, nil)
	ctx := context.Background()

	if _, fs := s.checkSPF(ctx, "missing.com"); !hasFinding(fs, SeverityCritical, "No SPF record") {
		t.Errorf("missing: %+v", fs)
	}
	if _, fs := s.checkSPF(ctx, "multi.com"); !hasFinding(fs, SeverityCritical, "2 SPF records") {
		t.Errorf("multi: %+v", fs)
	}
	rep, fs := s.checkSPF(ctx, "open.com")
	if rep.All != "+all" || !rep.UsesPTR || !hasFinding(fs, SeverityCritical, "+all") || !hasFinding(fs, SeverityWarning, "ptr") {
		t.Errorf("open: %+v %+v", rep, fs)
	}
	if rep, fs := s.checkSPF(ctx, "loop.com"); !rep.Loop || !hasFinding(fs, SeverityCritical, "loop") {
		t.Errorf("loop: %+v %+v", rep, fs)
	}
	if _, fs := s.checkSPF(ctx, "noall.com"); !hasFinding(fs, SeverityWarning, "no all mechanism") {
		t.Errorf("noall: %+v", fs)
	}
	r.fail["flaky.com"] = true
	if rep, fs := s.checkSPF(ctx, "flaky.com"); !rep.LookupFailed || Worst(fs) != SeverityInfo {
		t.Errorf("a transient failure must not read as missing: %+v %+v", rep, fs)
	}
}

func TestDMARC(t *testing.T) {
	r := newFake()
	r.txt["_dmarc.strict.com"] = []string{"v=DMARC1; p=reject; rua=mailto:d@strict.com; pct=100"}
	r.txt["_dmarc.watch.com"] = []string{"v=DMARC1; p=none"}
	r.txt["_dmarc.parent.com"] = []string{"v=DMARC1; p=reject; sp=quarantine; rua=mailto:a@parent.com,mailto:b@x.com"}
	r.txt["_dmarc.partial.com"] = []string{"v=DMARC1; p=quarantine; pct=25; rua=mailto:d@partial.com"}
	r.txt["_dmarc.bad.com"] = []string{"v=DMARC1; rua=mailto:x@bad.com"}
	s := testService(r, nil)
	ctx := context.Background()

	rep, fs := s.checkDMARC(ctx, "strict.com")
	if rep.Policy != "reject" || len(rep.RUA) != 1 || Worst(fs) != SeverityOK {
		t.Errorf("strict: %+v %+v", rep, fs)
	}
	if _, fs := s.checkDMARC(ctx, "watch.com"); !hasFinding(fs, SeverityWarning, "none") || !hasFinding(fs, SeverityWarning, "no rua") {
		t.Errorf("watch: %+v", fs)
	}
	rep, fs = s.checkDMARC(ctx, "mail.parent.com")
	if !rep.Inherited || rep.RecordDomain != "parent.com" || len(rep.RUA) != 2 || !hasFinding(fs, SeverityOK, "quarantine") {
		t.Errorf("inherited: %+v %+v", rep, fs)
	}
	if rep, fs := s.checkDMARC(ctx, "partial.com"); rep.Pct != 25 || !hasFinding(fs, SeverityInfo, "25%") {
		t.Errorf("pct: %+v %+v", rep, fs)
	}
	if _, fs := s.checkDMARC(ctx, "bad.com"); !hasFinding(fs, SeverityCritical, "no valid p=") {
		t.Errorf("bad: %+v", fs)
	}
	if _, fs := s.checkDMARC(ctx, "none.com"); !hasFinding(fs, SeverityCritical, "No DMARC") {
		t.Errorf("none: %+v", fs)
	}
}

func TestCheckDomainIncompleteWhenLookupsFail(t *testing.T) {
	r := newFake()
	r.fail["acme.com"] = true
	rep := testService(r, nil).CheckDomain(context.Background(), "acme.com")
	if !rep.Incomplete || !strings.Contains(rep.Summary, "incomplete") {
		t.Fatalf("report = %+v", rep)
	}
}
