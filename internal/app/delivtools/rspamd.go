package delivtools

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// rspamdMaxResponse bounds what we read back from Rspamd.
const rspamdMaxResponse = 1 << 20

// rspamdSettings disables the connection checks (hostname, HELO) that a pasted
// message cannot pass because it was never received over SMTP.
const rspamdSettings = `{"groups_disabled":["hfilter"]}`

// RspamdClient talks to a self-hosted Rspamd normal worker (POST /checkv2).
// The URL is operator configuration, never user input.
type RspamdClient struct {
	base     string
	password string
	http     *http.Client
}

// NewRspamdClient builds a client for base (for example http://rspamd:11333).
func NewRspamdClient(base, password string, hc *http.Client) *RspamdClient {
	if hc == nil {
		hc = &http.Client{Timeout: rspamdTimeout}
	}
	return &RspamdClient{base: strings.TrimRight(strings.TrimSpace(base), "/"), password: password, http: hc}
}

// RspamdSymbol is one symbol as Rspamd reports it.
type RspamdSymbol struct {
	Name        string   `json:"name"`
	Score       float64  `json:"score"`
	MetricScore float64  `json:"metric_score"`
	Description string   `json:"description"`
	Options     []string `json:"options"`
}

// RspamdResult is the /checkv2 response.
type RspamdResult struct {
	IsSkipped     bool                    `json:"is_skipped"`
	Score         float64                 `json:"score"`
	RequiredScore float64                 `json:"required_score"`
	Action        string                  `json:"action"`
	Thresholds    map[string]float64      `json:"thresholds"`
	Symbols       map[string]RspamdSymbol `json:"symbols"`
}

// ErrRspamdUnavailable is returned when Rspamd cannot be reached or answers badly.
var ErrRspamdUnavailable = errors.New("rspamd is unavailable")

// Check scans a raw RFC 5322 message. mailFrom is the envelope sender, optional.
func (c *RspamdClient) Check(ctx context.Context, raw []byte, mailFrom string) (*RspamdResult, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/checkv2", bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrRspamdUnavailable, err)
	}
	req.Header.Set("Content-Type", "message/rfc822")
	req.Header.Set("Settings", rspamdSettings)
	if mailFrom != "" {
		req.Header.Set("From", mailFrom)
	}
	if c.password != "" {
		req.Header.Set("Password", c.password)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrRspamdUnavailable, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, rspamdMaxResponse))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrRspamdUnavailable, err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w: status %d", ErrRspamdUnavailable, resp.StatusCode)
	}
	var out RspamdResult
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, fmt.Errorf("%w: bad response", ErrRspamdUnavailable)
	}
	if out.Action == "" {
		return nil, fmt.Errorf("%w: response has no action", ErrRspamdUnavailable)
	}
	return &out, nil
}
