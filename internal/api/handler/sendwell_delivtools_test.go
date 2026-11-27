package handler

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/warmbly/warmbly/internal/app/delivtools"
)

// nxResolver answers NXDOMAIN for every name, so no test touches the network.
type nxResolver struct{}

func nxErr(n string) error { return &net.DNSError{Err: "no such host", Name: n, IsNotFound: true} }

func (nxResolver) LookupTXT(_ context.Context, n string) ([]string, error) { return nil, nxErr(n) }
func (nxResolver) LookupMX(_ context.Context, n string) ([]*net.MX, error) { return nil, nxErr(n) }
func (nxResolver) LookupIP(_ context.Context, _, n string) ([]net.IP, error) {
	return nil, nxErr(n)
}

func delivToolsRouter() *gin.Engine {
	gin.SetMode(gin.TestMode)
	svc := delivtools.New(delivtools.Options{
		Resolver:   nxResolver{},
		Blocklists: delivtools.SelectBlocklists("spamcop", delivtools.BlocklistKeys{}),
		Branding:   delivtools.Branding{Brand: "Acme", Accent: "#123456", CTAURL: "https://acme.com"},
	})
	h := NewDelivToolsHandler(svc)
	r := gin.New()
	g := r.Group("/v1/public/tools")
	g.GET("/config", h.ToolsConfig)
	g.POST("/domain-check", h.DomainCheck)
	g.POST("/dkim-check", h.DKIMCheck)
	g.POST("/blacklist-check", h.BlacklistCheck)
	g.POST("/spam-check", h.SpamCheck)
	return r
}

func postTool(r *gin.Engine, path, body string) (*httptest.ResponseRecorder, map[string]any) {
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/public/tools/"+path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = "203.0.113.7:1234"
	r.ServeHTTP(w, req)
	var out map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w, out
}

func TestDelivToolsRejectsBadInput(t *testing.T) {
	r := delivToolsRouter()
	cases := []struct{ path, body, code string }{
		{"domain-check", `{"domain":"localhost"}`, "invalid_domain"},
		{"domain-check", `{"domain":"<script>.com"}`, "invalid_domain"},
		{"domain-check", `{"domain":"a.com","extra":1}`, "invalid_body"},
		{"domain-check", `{"domain":"a.com"}{"domain":"b.com"}`, "invalid_body"},
		{"domain-check", `{"domain":"` + strings.Repeat("a", 3000) + `"}`, "body_too_large"},
		{"dkim-check", `{"domain":"acme.com","selector":"a.b"}`, "invalid_selector"},
		{"blacklist-check", `{"target":"169.254.169.254"}`, "invalid_target"},
		{"blacklist-check", `{"target":"10.0.0.1"}`, "invalid_target"},
		{"spam-check", `{"subject":"hi","body":""}`, "invalid_message"},
		{"spam-check", `{"subject":"hi\nBcc: x@y.com","body":"x"}`, "invalid_message"},
		{"spam-check", `{"subject":"hi","body":"x","from":"A <a@acme.com>"}`, "invalid_from"},
	}
	for _, tc := range cases {
		w, out := postTool(r, tc.path, tc.body)
		if w.Code != http.StatusBadRequest || out["code"] != tc.code {
			t.Errorf("%s %s: %d %v", tc.path, tc.body[:min(40, len(tc.body))], w.Code, out)
		}
		if strings.Contains(w.Body.String(), "<script>") {
			t.Errorf("response echoed markup: %s", w.Body.String())
		}
	}
}

func TestDelivToolsAnswers(t *testing.T) {
	r := delivToolsRouter()
	if w, out := postTool(r, "domain-check", `{"domain":"Acme.com"}`); w.Code != http.StatusOK || out["domain"] != "acme.com" {
		t.Fatalf("domain: %d %v", w.Code, out)
	}
	if w, out := postTool(r, "blacklist-check", `{"target":"acme.com"}`); w.Code != http.StatusOK || out["kind"] != "domain" {
		t.Fatalf("blacklist: %d %v", w.Code, out)
	}
	w, out := postTool(r, "spam-check", `{"subject":"Quick question","body":"Hi Sam, worth a chat next week?"}`)
	if w.Code != http.StatusOK || out["engine"] != delivtools.EngineRules || out["rspamd_configured"] != false {
		t.Fatalf("spam: %d %v", w.Code, out)
	}

	cw := httptest.NewRecorder()
	r.ServeHTTP(cw, httptest.NewRequest(http.MethodGet, "/v1/public/tools/config", nil))
	var cfg struct {
		Branding   delivtools.Branding `json:"branding"`
		Blocklists []map[string]string `json:"blocklists"`
	}
	if err := json.Unmarshal(cw.Body.Bytes(), &cfg); err != nil || cfg.Branding.Brand != "Acme" || len(cfg.Blocklists) != 1 {
		t.Fatalf("config: %v %s", err, cw.Body.String())
	}
}

func TestDelivToolsRateLimitPerIP(t *testing.T) {
	r := delivToolsRouter()
	var last int
	for range 11 {
		w, _ := postTool(r, "domain-check", `{"domain":"x"}`)
		last = w.Code
	}
	if last != http.StatusTooManyRequests {
		t.Fatalf("11th domain check from one address = %d, want 429", last)
	}
	// Another tool has its own budget.
	if w, _ := postTool(r, "dkim-check", `{"domain":"x"}`); w.Code != http.StatusBadRequest {
		t.Fatalf("dkim budget shared with domain: %d", w.Code)
	}
}
