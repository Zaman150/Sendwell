package handler

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"

	"github.com/warmbly/warmbly/internal/app/delivtools"
	"github.com/warmbly/warmbly/internal/errx"
)

// Public deliverability tools. Unauthenticated: every input is validated, the
// body is capped, responses are JSON only, and each tool has its own per-IP
// budget here on top of the shared Redis per-IP limiter on the route group.
const (
	delivSmallBody = 2 << 10
	delivSpamBody  = 128 << 10

	delivMaxSubject = 998
	delivMaxBody    = 100 << 10

	delivWindow = 10 * time.Minute
)

// DelivToolsHandler serves /v1/public/tools/*.
type DelivToolsHandler struct {
	Tools  *delivtools.Service
	domain *delivtools.Limiter
	lookup *delivtools.Limiter
	spam   *delivtools.Limiter
}

// NewDelivToolsHandler wires the service with the per-tool budgets.
func NewDelivToolsHandler(svc *delivtools.Service) *DelivToolsHandler {
	return &DelivToolsHandler{
		Tools: svc,
		// The domain check opens SMTP connections, so it gets the tightest budget.
		domain: delivtools.NewLimiter(10, delivWindow),
		lookup: delivtools.NewLimiter(30, delivWindow),
		spam:   delivtools.NewLimiter(20, delivWindow),
	}
}

// ToolsConfig returns the brand, accent and call to action for the pages.
func (h *DelivToolsHandler) ToolsConfig(c *gin.Context) {
	type listInfo struct {
		ID     string `json:"id"`
		Name   string `json:"name"`
		Reason string `json:"reason"`
		Source string `json:"source"`
	}
	lists := make([]listInfo, 0, len(h.Tools.Blocklists()))
	for _, b := range h.Tools.Blocklists() {
		lists = append(lists, listInfo{ID: b.ID, Name: b.Name, Reason: b.Reason, Source: b.Source})
	}
	c.Header("Cache-Control", "public, max-age=300")
	c.JSON(http.StatusOK, gin.H{
		"branding":          h.Tools.Branding(),
		"rspamd_configured": h.Tools.RspamdConfigured(),
		"blocklists":        lists,
		"dkim_selectors":    delivtools.DefaultDKIMSelectors,
	})
}

// DomainCheck runs SPF, DMARC, MX and STARTTLS checks for a domain.
func (h *DelivToolsHandler) DomainCheck(c *gin.Context) {
	if !h.allow(c, h.domain) {
		return
	}
	var in struct {
		Domain string `json:"domain"`
	}
	if !decodeToolBody(c, delivSmallBody, &in) {
		return
	}
	domain, err := delivtools.NormalizeDomain(in.Domain)
	if err != nil {
		toolInputError(c, "invalid_domain", err)
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 40*time.Second)
	defer cancel()
	c.JSON(http.StatusOK, h.Tools.CheckDomain(ctx, domain))
}

// DKIMCheck probes the default selectors plus one optional selector.
func (h *DelivToolsHandler) DKIMCheck(c *gin.Context) {
	if !h.allow(c, h.lookup) {
		return
	}
	var in struct {
		Domain   string `json:"domain"`
		Selector string `json:"selector"`
	}
	if !decodeToolBody(c, delivSmallBody, &in) {
		return
	}
	domain, err := delivtools.NormalizeDomain(in.Domain)
	if err != nil {
		toolInputError(c, "invalid_domain", err)
		return
	}
	selector := ""
	if strings.TrimSpace(in.Selector) != "" {
		if selector, err = delivtools.NormalizeSelector(in.Selector); err != nil {
			toolInputError(c, "invalid_selector", err)
			return
		}
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 25*time.Second)
	defer cancel()
	c.JSON(http.StatusOK, h.Tools.CheckDKIM(ctx, domain, selector))
}

// BlacklistCheck queries the enabled DNS blocklists for an IP or a domain.
func (h *DelivToolsHandler) BlacklistCheck(c *gin.Context) {
	if !h.allow(c, h.lookup) {
		return
	}
	var in struct {
		Target string `json:"target"`
	}
	if !decodeToolBody(c, delivSmallBody, &in) {
		return
	}
	ip, domain, err := delivtools.ParseTarget(in.Target, h.Tools.PublicIP)
	if err != nil {
		toolInputError(c, "invalid_target", err)
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 25*time.Second)
	defer cancel()
	c.JSON(http.StatusOK, h.Tools.CheckBlocklists(ctx, ip, domain))
}

// SpamCheck scores a pasted subject and body.
func (h *DelivToolsHandler) SpamCheck(c *gin.Context) {
	if !h.allow(c, h.spam) {
		return
	}
	var in struct {
		Subject string `json:"subject"`
		Body    string `json:"body"`
		From    string `json:"from"`
	}
	if !decodeToolBody(c, delivSpamBody, &in) {
		return
	}
	switch {
	case strings.TrimSpace(in.Body) == "":
		toolInputError(c, "invalid_message", errors.New("paste the body of the email you want to check"))
		return
	case len(in.Subject) > delivMaxSubject || strings.ContainsAny(in.Subject, "\r\n"):
		toolInputError(c, "invalid_message", errors.New("the subject must be one line of at most 998 characters"))
		return
	case len(in.Body) > delivMaxBody:
		toolInputError(c, "invalid_message", errors.New("the body is too long; check at most 100 KB"))
		return
	case !utf8.ValidString(in.Subject) || !utf8.ValidString(in.Body) || strings.ContainsRune(in.Body, 0):
		toolInputError(c, "invalid_message", errors.New("the message contains characters that are not valid text"))
		return
	}
	from, err := delivtools.ParseFrom(in.From)
	if err != nil {
		toolInputError(c, "invalid_from", err)
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 20*time.Second)
	defer cancel()
	c.JSON(http.StatusOK, h.Tools.CheckSpam(ctx, in.Subject, in.Body, from))
}

// allow applies this tool's per-IP budget and answers 429 when it is spent.
func (h *DelivToolsHandler) allow(c *gin.Context, l *delivtools.Limiter) bool {
	ok, retry := l.Allow(c.ClientIP())
	if ok {
		return true
	}
	errx.JSON(c, &errx.Error{Code: errx.TooManyRequests, Message: "Too many checks from this address. Try again in a few minutes.", RetryAfter: retry})
	c.Abort()
	return false
}

// decodeToolBody reads one capped, strict JSON object into dst.
func decodeToolBody(c *gin.Context, limit int64, dst any) bool {
	body := http.MaxBytesReader(c.Writer, c.Request.Body, limit)
	dec := json.NewDecoder(body)
	dec.DisallowUnknownFields()
	err := dec.Decode(dst)
	if err == nil {
		if _, extra := dec.Token(); extra != io.EOF {
			err = errors.New("trailing data")
		}
	}
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			errx.JSON(c, errx.NewWithIdentifier(errx.BadRequest, "body_too_large", "The request is too large."))
		} else {
			errx.JSON(c, errx.NewWithIdentifier(errx.BadRequest, "invalid_body", "The request body must be a JSON object with the documented fields."))
		}
		c.Abort()
		return false
	}
	return true
}

func toolInputError(c *gin.Context, code string, err error) {
	errx.JSON(c, errx.NewWithIdentifier(errx.BadRequest, code, err.Error()))
	c.Abort()
}
