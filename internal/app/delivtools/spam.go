package delivtools

import (
	"context"
	"fmt"
	"math"
	"sort"
	"time"

	"github.com/warmbly/warmbly/internal/pkg/warmlint"
)

// Spam check engines.
const (
	EngineRspamd = "rspamd"
	EngineRules  = "content_rules"
)

const (
	maxShownSymbols = 12
	maxHelpedShown  = 5
)

// SymbolExplanation is one Rspamd rule that fired, in plain words.
type SymbolExplanation struct {
	Name    string   `json:"name"`
	Score   float64  `json:"score"`
	Explain string   `json:"explain"`
	Fix     string   `json:"fix,omitempty"`
	Options []string `json:"options,omitempty"`
}

// SpamReport is the spam check result.
type SpamReport struct {
	Engine           string              `json:"engine"`
	RspamdConfigured bool                `json:"rspamd_configured"`
	RspamdFailed     bool                `json:"rspamd_failed"`
	Notice           string              `json:"notice,omitempty"`
	Score            float64             `json:"score"`
	RequiredScore    float64             `json:"required_score"`
	SpamThreshold    float64             `json:"spam_threshold"`
	Action           string              `json:"action,omitempty"`
	ActionText       string              `json:"action_text,omitempty"`
	Verdict          string              `json:"verdict"`
	Symbols          []SymbolExplanation `json:"symbols"`
	Helped           []SymbolExplanation `json:"helped"`
	ContentScore     int                 `json:"content_score"`
	ContentIssues    []warmlint.Issue    `json:"content_issues"`
	CheckedAt        time.Time           `json:"checked_at"`
}

// CheckSpam scores a pasted message with Rspamd when configured, and always
// with the built-in content rules.
func (s *Service) CheckSpam(ctx context.Context, subject, body, from string) SpamReport {
	rep := SpamReport{RspamdConfigured: s.rspamd != nil, Symbols: []SymbolExplanation{}, Helped: []SymbolExplanation{}, CheckedAt: time.Now().UTC()}
	html, plain := "", body
	if looksHTML(body) {
		html, plain = body, ""
	}
	lint := warmlint.Score(subject, html, plain)
	rep.ContentScore, rep.ContentIssues = lint.Score, lint.Issues

	if s.rspamd != nil {
		c, cancel := context.WithTimeout(ctx, rspamdTimeout)
		defer cancel()
		res, err := s.rspamd.Check(c, BuildMessage(subject, body, from, time.Now()), from)
		if err == nil {
			s.fillRspamd(&rep, res)
			// A stock Rspamd without Bayes or URI lists can miss obvious copy problems, so the worse reading wins.
			rep.Verdict = Worst([]Finding{{Severity: rep.Verdict}, {Severity: contentVerdict(lint.Score)}})
			return rep
		}
		rep.RspamdFailed = true
		rep.Notice = "The Rspamd spam filter did not answer, so this score comes from our built-in content rules only."
	} else {
		rep.Notice = "Rspamd is not configured on this instance, so this score comes from our built-in content rules only."
	}
	rep.Engine = EngineRules
	rep.Score = float64(lint.Score)
	rep.RequiredScore = 100
	rep.Verdict = contentVerdict(lint.Score)
	return rep
}

func contentVerdict(score int) string {
	switch {
	case score >= 80:
		return SeverityOK
	case score >= 60:
		return SeverityWarning
	default:
		return SeverityCritical
	}
}

func (s *Service) fillRspamd(rep *SpamReport, res *RspamdResult) {
	rep.Engine = EngineRspamd
	rep.Score = round2(res.Score)
	rep.RequiredScore = round2(res.RequiredScore)
	rep.SpamThreshold = rep.RequiredScore
	if v, ok := res.Thresholds["add header"]; ok && v > 0 {
		rep.SpamThreshold = round2(v)
	}
	rep.Action = res.Action
	rep.ActionText = actionText(res.Action)
	switch res.Action {
	case "no action":
		rep.Verdict = SeverityOK
		if rep.SpamThreshold > 0 && res.Score >= rep.SpamThreshold/2 {
			rep.Verdict = SeverityWarning
		}
	case "greylist":
		rep.Verdict = SeverityWarning
	default:
		rep.Verdict = SeverityCritical
	}

	syms := make([]RspamdSymbol, 0, len(res.Symbols))
	for name, sym := range res.Symbols {
		if sym.Name == "" {
			sym.Name = name
		}
		syms = append(syms, sym)
	}
	sort.Slice(syms, func(i, j int) bool {
		if syms[i].Score != syms[j].Score {
			return syms[i].Score > syms[j].Score
		}
		return syms[i].Name < syms[j].Name
	})
	for _, sym := range syms {
		if sym.Score > 0 && len(rep.Symbols) < maxShownSymbols {
			rep.Symbols = append(rep.Symbols, explain(sym))
		}
	}
	for i := len(syms) - 1; i >= 0 && len(rep.Helped) < maxHelpedShown; i-- {
		if syms[i].Score < 0 {
			rep.Helped = append(rep.Helped, explain(syms[i]))
		}
	}
}

func explain(sym RspamdSymbol) SymbolExplanation {
	h := explainSymbol(sym.Name, sym.Description)
	opts := sym.Options
	if len(opts) > 5 {
		opts = opts[:5]
	}
	return SymbolExplanation{Name: sym.Name, Score: round2(sym.Score), Explain: h.Explain, Fix: h.Fix, Options: opts}
}

func round2(f float64) float64 { return math.Round(f*100) / 100 }

// ScoreLabel renders a score for logs and tests.
func (r SpamReport) ScoreLabel() string {
	return fmt.Sprintf("%.2f / %.2f (%s)", r.Score, r.SpamThreshold, r.Action)
}
