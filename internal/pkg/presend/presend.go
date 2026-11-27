// Package presend checks one rendered email before it is sent: merge tags
// that did not fill, banned phrases, length, links, the recipient's address
// and the sender footer. Deterministic, so the same email always gets the
// same answer and a member can see exactly what to fix.
package presend

import (
	"fmt"
	"html"
	"net/url"
	"regexp"
	"strings"
)

// Finding codes.
const (
	CodeUnfilledTag   = "unfilled_merge_tag"
	CodeBannedPhrase  = "banned_phrase"
	CodeTooLong       = "too_long"
	CodeTooManyLinks  = "too_many_links"
	CodeForeignLink   = "foreign_link"
	CodeUndeliverable = "undeliverable_address"
	CodeMissingFooter = "missing_footer"
)

// Finding is one reason an email may not be sent as it is.
type Finding struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Input is the email as it will go out, before tracking rewrites its links.
type Input struct {
	Subject, HTML, Plain string
	// VerificationStatus and EmailConfidence describe the recipient's address.
	VerificationStatus, EmailConfidence string
	BannedPhrases                       []string
	// MaxWords of 0 turns the length check off; MaxLinks of -1 turns the link
	// count off and 0 allows none.
	MaxWords, MaxLinks int
	// OwnedDomains are domains links may point at; empty turns the check off.
	OwnedDomains []string
	// IgnoreLinks are addresses not counted, such as the opt-out link.
	IgnoreLinks []string
	// CheckFooter requires FooterReady (a complete sender identity).
	CheckFooter, FooterReady bool
}

var (
	unfilled = regexp.MustCompile(`\{\{[^{}]{0,80}\}\}|\[\[ai:[^\]]{0,80}\]\]|\{\{|\}\}|\[\[ai:`)
	hrefRe   = regexp.MustCompile(`(?i)href\s*=\s*["']([^"']+)["']`)
	bareURL  = regexp.MustCompile(`https?://[^\s<>"')]+`)
	tagRe    = regexp.MustCompile(`(?s)<[^>]*>`)
)

// Text strips markup to the words a reader sees.
func Text(htmlBody string) string {
	return strings.Join(strings.Fields(html.UnescapeString(tagRe.ReplaceAllString(htmlBody, " "))), " ")
}

func links(in Input) []string {
	var out []string
	if in.HTML != "" {
		for _, m := range hrefRe.FindAllStringSubmatch(in.HTML, -1) {
			out = append(out, html.UnescapeString(m[1]))
		}
	} else {
		out = bareURL.FindAllString(in.Plain, -1)
	}
	var kept []string
	for _, l := range out {
		lower := strings.ToLower(l)
		if !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "https://") {
			continue
		}
		skip := false
		for _, ig := range in.IgnoreLinks {
			if ig != "" && strings.HasPrefix(l, ig) {
				skip = true
				break
			}
		}
		if !skip {
			kept = append(kept, l)
		}
	}
	return kept
}

func owned(host string, domains []string) bool {
	host = strings.TrimPrefix(strings.ToLower(host), "www.")
	for _, d := range domains {
		d = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(d)), "www.")
		if d != "" && (host == d || strings.HasSuffix(host, "."+d)) {
			return true
		}
	}
	return false
}

// Check returns every reason the email may not be sent, in a fixed order.
func Check(in Input) []Finding {
	var out []Finding
	add := func(code, format string, a ...any) {
		out = append(out, Finding{Code: code, Message: fmt.Sprintf(format, a...)})
	}

	switch {
	case in.VerificationStatus == "invalid":
		add(CodeUndeliverable, "The address failed verification.")
	case in.EmailConfidence == "guess" && in.VerificationStatus != "valid":
		add(CodeUndeliverable, "The address is a pattern guess no check has confirmed.")
	}
	if in.CheckFooter && !in.FooterReady {
		add(CodeMissingFooter, "The sender identity footer is missing; complete Settings > Compliance.")
	}
	body := in.Plain
	if body == "" {
		body = Text(in.HTML)
	}
	all := in.Subject + "\n" + in.HTML + "\n" + in.Plain
	if m := unfilled.FindString(all); m != "" {
		add(CodeUnfilledTag, "A merge tag did not fill: %s", strings.TrimSpace(m))
	}
	lowered := strings.ToLower(in.Subject + "\n" + body)
	for _, p := range in.BannedPhrases {
		if p = strings.TrimSpace(p); p != "" && strings.Contains(lowered, strings.ToLower(p)) {
			add(CodeBannedPhrase, "Uses a banned phrase: %q", p)
		}
	}
	if words := len(strings.Fields(body)); in.MaxWords > 0 && words > in.MaxWords {
		add(CodeTooLong, "%d words, more than the limit of %d.", words, in.MaxWords)
	}
	ls := links(in)
	if in.MaxLinks >= 0 && len(ls) > in.MaxLinks {
		add(CodeTooManyLinks, "%d links, more than the limit of %d.", len(ls), in.MaxLinks)
	}
	if len(in.OwnedDomains) > 0 {
		seen := map[string]bool{}
		for _, l := range ls {
			u, err := url.Parse(l)
			if err != nil || u.Hostname() == "" || owned(u.Hostname(), in.OwnedDomains) || seen[u.Hostname()] {
				continue
			}
			seen[u.Hostname()] = true
			add(CodeForeignLink, "Links to %s, a domain you do not own.", u.Hostname())
		}
	}
	return out
}

// Summary joins findings into one line for a hold reason.
func Summary(fs []Finding) string {
	msgs := make([]string, 0, len(fs))
	for _, f := range fs {
		msgs = append(msgs, f.Message)
	}
	s := strings.Join(msgs, " ")
	if r := []rune(s); len(r) > 480 {
		s = string(r[:480])
	}
	return s
}
