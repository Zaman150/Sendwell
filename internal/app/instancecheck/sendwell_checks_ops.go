package instancecheck

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Sendwell: production checks for one VPS (tracking HTTPS, the public API
// address, failed sends, and the Rspamd and Ollama sidecars).

const docsDeploy = "/deploy.md#health-checks"

// Thresholds for failed campaign sends over the last 24 hours.
const (
	failedSendsMin       = 5
	failedSendsWarnShare = 0.10
	failedSendsErrShare  = 0.50
)

func opsChecks() []check {
	return []check{
		{id: "tracking_https", run: checkTrackingHTTPS},
		{id: "api_public_url_public", run: checkAPIPublicURLPublic},
		{id: "failed_sends", run: checkFailedSends},
		{id: "rspamd_unreachable", run: checkRspamd},
		{id: "ollama_unreachable", run: checkOllama},
	}
}

// opsClient is shared by the sidecar probes; each check also runs under perCheckTimeout.
var opsClient = &http.Client{Timeout: 3 * time.Second}

// checkTrackingHTTPS catches a tracking host that answers only over plain
// HTTP: campaign mail always links over https, so every pixel and click fails.
func checkTrackingHTTPS(ctx context.Context, _ Deps, _ Input) *Finding {
	domain := strings.TrimRight(env("TRACKING_DOMAIN"), "/")
	if domain == "" || strings.Contains(domain, "://") || isLoopbackHost(domain) {
		return nil
	}
	if probeHTTP(ctx, "https://"+domain+"/health") || ctx.Err() != nil {
		return nil
	}
	if !probeHTTP(ctx, "http://"+domain+"/health") {
		return nil // tracking_domain_unreachable already says it is down
	}
	return result(CategoryURLs, SeverityError, "The tracking domain has no working HTTPS",
		fmt.Sprintf("%s answers over http but not https. Campaign mail links to https://%s, so opens, clicks and "+
			"unsubscribe links fail for every recipient. Point the domain at this server and let Caddy obtain its "+
			"certificate, then check https://%s/health in a browser.", domain, domain, domain),
		docsDeploy)
}

// checkAPIPublicURLPublic: unsubscribe links fall back to API_PUBLIC_URL, so
// it must be an https address the internet can reach. A server cannot see
// itself from outside, so this checks what it can: scheme, a public address,
// and that the URL answers.
func checkAPIPublicURLPublic(ctx context.Context, _ Deps, _ Input) *Finding {
	raw := env("API_PUBLIC_URL")
	if raw == "" {
		return result(CategoryURLs, SeverityError, "API_PUBLIC_URL is not set",
			"Unsubscribe links, mailbox sign-in callbacks and webhook verification are built on API_PUBLIC_URL. "+
				"Set it to the public https address of the API, for example https://api.example.com.", docsDeploy)
	}
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" {
		return result(CategoryURLs, SeverityError, "API_PUBLIC_URL is not a URL",
			fmt.Sprintf("API_PUBLIC_URL is %q. Set it to the public https address of the API.", raw), docsDeploy)
	}
	if isLoopbackHost(u.Hostname()) {
		return nil // a local install; nothing outside can follow its links anyway
	}
	if u.Scheme != "https" {
		return result(CategoryURLs, SeverityWarning, "API_PUBLIC_URL is not https",
			fmt.Sprintf("API_PUBLIC_URL is %s. Unsubscribe links built on it are sent in the clear and many mail "+
				"clients warn on them. Serve the API over https and update the variable.", raw), docsDeploy)
	}
	if ip := net.ParseIP(u.Hostname()); ip != nil && !publicIP(ip) {
		return privateAPIFinding(raw)
	}
	if ips, err := net.DefaultResolver.LookupIP(ctx, "ip", u.Hostname()); err == nil && len(ips) > 0 && !anyPublic(ips) {
		return privateAPIFinding(raw)
	} else if err != nil && ctx.Err() == nil {
		return result(CategoryURLs, SeverityError, "API_PUBLIC_URL does not resolve",
			fmt.Sprintf("%s does not resolve in DNS, so no recipient can open an unsubscribe link. Add an A record "+
				"pointing at this server.", u.Hostname()), docsDeploy)
	}
	if probeHTTP(ctx, strings.TrimRight(raw, "/")+"/health") || ctx.Err() != nil {
		return nil
	}
	return result(CategoryURLs, SeverityError, "API_PUBLIC_URL did not answer",
		fmt.Sprintf("%s/health did not answer from this server. Unsubscribe links depend on it. Check the DNS "+
			"record, the firewall (ports 80 and 443) and Caddy, and test the address from another network.",
			strings.TrimRight(raw, "/")), docsDeploy)
}

func privateAPIFinding(raw string) *Finding {
	return result(CategoryURLs, SeverityError, "API_PUBLIC_URL points at a private address",
		fmt.Sprintf("%s resolves only to private addresses, so nobody outside your network can open the "+
			"unsubscribe links in campaign mail. Point it at this server's public IP.", raw), docsDeploy)
}

func publicIP(ip net.IP) bool {
	return !(ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsUnspecified() || ip.IsMulticast())
}

func anyPublic(ips []net.IP) bool {
	for _, ip := range ips {
		if publicIP(ip) {
			return true
		}
	}
	return false
}

// checkFailedSends reads the last day of campaign sends: a worker failure
// walks a send back and stamps failed_at, a success keeps sent_at.
func checkFailedSends(ctx context.Context, d Deps, _ Input) *Finding {
	if d.DB == nil {
		return nil
	}
	var failed, sent int
	err := d.DB.QueryRow(ctx, `
		SELECT COUNT(*) FILTER (WHERE failed_at > NOW() - INTERVAL '24 hours'),
		       COUNT(*) FILTER (WHERE sent_at > NOW() - INTERVAL '24 hours')
		  FROM campaign_contact_progress
		 WHERE failed_at > NOW() - INTERVAL '24 hours' OR sent_at > NOW() - INTERVAL '24 hours'`).Scan(&failed, &sent)
	if err != nil {
		return nil
	}
	return failedSendsFinding(failed, sent)
}

func failedSendsFinding(failed, sent int) *Finding {
	if failed < failedSendsMin {
		return nil
	}
	share := float64(failed) / float64(failed+sent)
	if share < failedSendsWarnShare {
		return nil
	}
	sev := SeverityWarning
	if share >= failedSendsErrShare {
		sev = SeverityError
	}
	return result(CategoryMail, sev, "Campaign sends are failing",
		fmt.Sprintf("%d of %d campaign sends in the last 24 hours failed (%.0f%%). Failed sends are retried, then the "+
			"lead is marked failed. Open Mailboxes for the error on each mailbox: an expired password or app "+
			"password, a provider limit, or a worker that cannot reach the mail server.", failed, failed+sent, share*100),
		docsDeploy)
}

// checkRspamd probes the spam-score sidecar the public tools use.
func checkRspamd(ctx context.Context, _ Deps, _ Input) *Finding {
	base := strings.TrimRight(env("RSPAMD_URL"), "/")
	if base == "" {
		return nil
	}
	body, ok := getBody(ctx, base+"/ping")
	if ok && strings.Contains(strings.ToLower(body), "pong") {
		return nil
	}
	if ctx.Err() != nil {
		return nil
	}
	return result(CategoryWorkers, SeverityWarning, "Rspamd is not answering",
		fmt.Sprintf("RSPAMD_URL is %s but %s/ping did not answer pong, so the public spam-score tool cannot score "+
			"mail. Start it with: docker compose --profile rspamd up -d", base, base), docsDeploy)
}

// checkOllama probes the local model server when AI runs on it, and that the model is pulled.
func checkOllama(ctx context.Context, _ Deps, _ Input) *Finding {
	base, model, ok := ollamaTarget()
	if !ok {
		return nil
	}
	body, reached := getBody(ctx, base+"/api/tags")
	if !reached {
		if ctx.Err() != nil {
			return nil
		}
		return result(CategoryWorkers, SeverityWarning, "Ollama is not answering",
			fmt.Sprintf("AI runs on a local Ollama at %s, which did not answer, so tagging, drafts and the "+
				"assistant fail (or use the hosted fallback if one is set). Start it with: docker compose "+
				"--profile ollama up -d", base), docsDeploy)
	}
	if model == "" || ollamaHasModel(body, model) {
		return nil
	}
	return result(CategoryWorkers, SeverityWarning, "The AI model is not pulled",
		fmt.Sprintf("Ollama is running but has no %s, so every AI call fails. Pull it with: docker compose exec "+
			"ollama ollama pull %s", model, model), docsDeploy)
}

// ollamaTarget mirrors the provider defaulting: Ollama when AI_PROVIDER says so,
// or when neither a provider nor a key is set.
func ollamaTarget() (base, model string, ok bool) {
	provider := strings.ToLower(env("AI_PROVIDER"))
	if provider != "ollama" && (provider != "" || env("AI_API_KEY") != "") {
		return "", "", false
	}
	base = env("AI_BASE_URL")
	if base == "" {
		base = "http://localhost:11434/v1"
	}
	base = strings.TrimSuffix(strings.TrimRight(base, "/"), "/v1")
	model = env("AI_MODEL")
	if model == "" {
		model = "llama3.1"
	}
	return base, model, true
}

// ollamaHasModel reads /api/tags; a bare name matches its :latest tag.
func ollamaHasModel(body, model string) bool {
	var tags struct {
		Models []struct {
			Name string `json:"name"`
		} `json:"models"`
	}
	if json.Unmarshal([]byte(body), &tags) != nil {
		return true // an answer we cannot read is not evidence the model is missing
	}
	want := model
	if !strings.Contains(want, ":") {
		want += ":latest"
	}
	for _, m := range tags.Models {
		if m.Name == model || m.Name == want {
			return true
		}
	}
	return false
}

func getBody(ctx context.Context, rawURL string) (string, bool) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", false
	}
	resp, err := opsClient.Do(req)
	if err != nil {
		return "", false
	}
	defer func() { _ = resp.Body.Close() }()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	return string(b), resp.StatusCode < 400
}
