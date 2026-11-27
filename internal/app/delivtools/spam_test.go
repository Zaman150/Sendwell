package delivtools

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/mail"
	"strings"
	"testing"
	"time"
)

// rspamdReply is a trimmed /checkv2 answer captured from rspamd/rspamd:latest.
const rspamdReply = `{"is_skipped":false,"score":7.875000,"required_score":15.0,"action":"add header",
"thresholds":{"reject":15.0,"add header":6.0,"greylist":4.0},
"symbols":{
"SUBJ_ALL_CAPS":{"name":"SUBJ_ALL_CAPS","score":1.575000,"metric_score":3.0,"description":"Subject contains mostly capital letters","options":["21"]},
"MISSING_MID":{"name":"MISSING_MID","score":2.500000,"metric_score":2.500000,"description":"Message-ID header is missing"},
"MIME_HTML_ONLY":{"name":"MIME_HTML_ONLY","score":0.200000,"metric_score":0.200000,"description":"Message has only an HTML part"},
"SOME_NEW_RULE":{"name":"SOME_NEW_RULE","score":0.5,"metric_score":0.5,"description":"A rule this build does not know"},
"URIBL_BLACK":{"name":"URIBL_BLACK","score":3.0,"metric_score":7.5},
"R_DKIM_NA":{"name":"R_DKIM_NA","score":0.0,"metric_score":0.0,"description":"Missing DKIM signature"},
"BAYES_HAM":{"name":"BAYES_HAM","score":-2.1,"metric_score":-3.0}
},"messages":{},"urls":["bit.ly"],"emails":[],"message-id":"undef"}`

func TestRspamdClientAndExplanations(t *testing.T) {
	var gotBody, gotSettings, gotFrom string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/checkv2" {
			http.NotFound(w, r)
			return
		}
		b, _ := io.ReadAll(r.Body)
		gotBody, gotSettings, gotFrom = string(b), r.Header.Get("Settings"), r.Header.Get("From")
		_, _ = io.WriteString(w, rspamdReply)
	}))
	defer srv.Close()

	s := New(Options{Resolver: newFake(), Rspamd: NewRspamdClient(srv.URL+"/", "", srv.Client())})
	rep := s.CheckSpam(context.Background(), "BUY NOW", "Hello there, quick question about your team.", "me@acme.com")

	if rep.Engine != EngineRspamd || rep.Score != 7.88 || rep.SpamThreshold != 6 || rep.RequiredScore != 15 || rep.Verdict != SeverityCritical {
		t.Fatalf("report = %+v", rep)
	}
	if !strings.Contains(rep.ActionText, "junk") {
		t.Errorf("action text = %q", rep.ActionText)
	}
	if rep.Symbols[0].Name != "URIBL_BLACK" || !strings.Contains(rep.Symbols[0].Explain, "URI blocklist") {
		t.Errorf("prefix explanation missing: %+v", rep.Symbols[0])
	}
	var unknown, zero bool
	for _, sym := range rep.Symbols {
		if sym.Name == "SOME_NEW_RULE" && sym.Explain == "A rule this build does not know" {
			unknown = true
		}
		if sym.Score == 0 {
			zero = true
		}
	}
	if !unknown || zero {
		t.Errorf("symbols = %+v", rep.Symbols)
	}
	if len(rep.Helped) != 1 || rep.Helped[0].Name != "BAYES_HAM" {
		t.Errorf("helped = %+v", rep.Helped)
	}
	if gotFrom != "me@acme.com" || !strings.Contains(gotSettings, "hfilter") {
		t.Errorf("headers from=%q settings=%q", gotFrom, gotSettings)
	}
	msg, err := mail.ReadMessage(strings.NewReader(gotBody))
	if err != nil || msg.Header.Get("Message-Id") == "" || msg.Header.Get("Date") == "" || msg.Header.Get("Subject") != "BUY NOW" {
		t.Fatalf("message sent to rspamd is not well formed: %v %v", err, msg)
	}
	if rep.ContentScore == 0 {
		t.Errorf("content rules should run alongside rspamd")
	}
}

func TestSpamFallsBackWithoutRspamd(t *testing.T) {
	s := New(Options{Resolver: newFake()})
	rep := s.CheckSpam(context.Background(), "Quick question", "Hi Sam, saw your post about hiring. Worth a chat?", "")
	if rep.Engine != EngineRules || rep.RspamdConfigured || !strings.Contains(rep.Notice, "not configured") || rep.Verdict != SeverityOK {
		t.Fatalf("report = %+v", rep)
	}
	bad := s.CheckSpam(context.Background(), "FREE MONEY!!!", "ACT NOW!!! 100% FREE guaranteed winner, click here, buy now, limited time offer!!!", "")
	if bad.Verdict == SeverityOK || len(bad.ContentIssues) == 0 {
		t.Fatalf("spammy copy passed: %+v", bad)
	}
}

func TestSpamFallsBackWhenRspamdFails(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	defer srv.Close()
	s := New(Options{Resolver: newFake(), Rspamd: NewRspamdClient(srv.URL, "", srv.Client())})
	rep := s.CheckSpam(context.Background(), "Hello", "Short note.", "")
	if rep.Engine != EngineRules || !rep.RspamdFailed || !rep.RspamdConfigured {
		t.Fatalf("report = %+v", rep)
	}
}

func TestBuildMessage(t *testing.T) {
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	raw := BuildMessage("Hi\r\nBcc: victim@example.com", "<p>Hello <a href=\"https://acme.com\">there</a></p>", "", now)
	msg, err := mail.ReadMessage(strings.NewReader(string(raw)))
	if err != nil {
		t.Fatal(err)
	}
	if msg.Header.Get("Bcc") != "" || !strings.Contains(msg.Header.Get("Subject"), "Bcc") {
		t.Fatalf("header injection: %v", msg.Header)
	}
	if !strings.HasPrefix(msg.Header.Get("Content-Type"), "multipart/alternative") || msg.Header.Get("From") != placeholderFrom {
		t.Fatalf("headers = %v", msg.Header)
	}
	plain := BuildMessage("Grüße", "plain text body", "me@acme.com", now)
	pm, _ := mail.ReadMessage(strings.NewReader(string(plain)))
	if !strings.HasPrefix(pm.Header.Get("Subject"), "=?utf-8?q?") || !strings.HasSuffix(pm.Header.Get("Message-Id"), "@acme.com>") {
		t.Fatalf("plain headers = %v", pm.Header)
	}
}

func TestLimiter(t *testing.T) {
	l := NewLimiter(2, time.Minute)
	now := time.Unix(1000, 0)
	l.now = func() time.Time { return now }
	if ok, _ := l.Allow("a"); !ok {
		t.Fatal("first hit refused")
	}
	l.Allow("a")
	if ok, retry := l.Allow("a"); ok || retry < 1 {
		t.Fatalf("third hit allowed (retry %d)", retry)
	}
	if ok, _ := l.Allow("b"); !ok {
		t.Fatal("another address shares the budget")
	}
	now = now.Add(time.Minute)
	if ok, _ := l.Allow("a"); !ok {
		t.Fatal("window did not reset")
	}
	l.maxKeys = 2
	if ok, _ := l.Allow("d"); !ok {
		t.Fatal("expired keys should be swept to make room")
	}
	if ok, _ := l.Allow("c"); ok {
		t.Fatal("a full table of live keys must fail closed")
	}
}

func TestSpamVerdictTakesTheWorseReading(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"score":1.5,"required_score":15,"action":"no action","thresholds":{"add header":6},"symbols":{}}`)
	}))
	defer srv.Close()
	s := New(Options{Resolver: newFake(), Rspamd: NewRspamdClient(srv.URL, "", srv.Client())})
	rep := s.CheckSpam(context.Background(), "FREE MONEY!!! ACT NOW", "Click here to claim your FREE prize now!!! 100% guaranteed, act now, buy now", "")
	if rep.Engine != EngineRspamd || rep.Verdict != SeverityCritical {
		t.Fatalf("a clean Rspamd score hid a failing content score: %+v", rep)
	}
}
