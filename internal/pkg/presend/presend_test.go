package presend

import (
	"strings"
	"testing"
)

func codes(fs []Finding) string {
	var c []string
	for _, f := range fs {
		c = append(c, f.Code)
	}
	return strings.Join(c, ",")
}

func TestCleanEmailPasses(t *testing.T) {
	fs := Check(Input{Subject: "Vraag voor Bakkerij Jansen", HTML: `<p>Hoi Jan, kort idee. <a href="https://kindwell.nl/case">Voorbeeld</a> <a href="https://t.example/unsub/x">Afmelden</a></p>`,
		VerificationStatus: "valid", MaxWords: 50, MaxLinks: 1, OwnedDomains: []string{"kindwell.nl"},
		IgnoreLinks: []string{"https://t.example/unsub/"}, CheckFooter: true, FooterReady: true})
	if len(fs) != 0 {
		t.Fatalf("clean email flagged: %v", fs)
	}
}

func TestEveryCheck(t *testing.T) {
	fs := Check(Input{
		Subject:            "Gratis kans voor {{company}}",
		HTML:               `<p>Hoi [[ai:intro]] <a href="https://kindwell.nl">a</a> <a href="https://calendly.com/x">b</a> <a href="mailto:x@y.nl">c</a></p>`,
		VerificationStatus: "unknown", EmailConfidence: "guess",
		BannedPhrases: []string{"gratis"}, MaxWords: 3, MaxLinks: 1, OwnedDomains: []string{"kindwell.nl"},
		CheckFooter: true,
	})
	want := "undeliverable_address,missing_footer,unfilled_merge_tag,banned_phrase,too_long,too_many_links,foreign_link"
	if got := codes(fs); got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
	if !strings.Contains(Summary(fs), "calendly.com") {
		t.Fatalf("summary %s", Summary(fs))
	}
}

func TestLimitsOffAndPlainText(t *testing.T) {
	fs := Check(Input{Plain: "Hoi, zie https://calendly.com/x en https://kindwell.nl", VerificationStatus: "valid", MaxLinks: -1})
	if len(fs) != 0 {
		t.Fatalf("checks with no limits flagged: %v", fs)
	}
	fs = Check(Input{Plain: "Hoi, zie https://calendly.com/x", MaxLinks: 0, OwnedDomains: []string{"kindwell.nl"}})
	if got := codes(fs); got != "too_many_links,foreign_link" {
		t.Fatalf("plain links: %s", got)
	}
}
