package emailverify

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Sendwell: verification services with a recurring free allowance, so a
// workspace on a host that blocks outbound SMTP still gets real verdicts.
// Reoon gives 20 checks a day, EmailVerify.io 100 a month, Hunter 50 credits a
// month (two checks per credit).

const (
	ProviderReoon         = "reoon"
	ProviderEmailVerifyIO = "emailverifyio"
	ProviderHunter        = "hunter"
)

// keyedGET calls a JSON endpoint whose key travels in the query string, so a
// transport error never carries the URL.
func keyedGET(ctx context.Context, client *http.Client, name, endpoint string, q url.Values) (int, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint+"?"+q.Encode(), nil)
	if err != nil {
		return 0, nil, fmt.Errorf("%s: could not build the request", name)
	}
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			return 0, nil, fmt.Errorf("%s: %s: %w", name, ue.Op, ue.Err)
		}
		return 0, nil, fmt.Errorf("%s unreachable", name)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 256<<10))
	return resp.StatusCode, body, nil
}

func freeTierClient(timeout time.Duration) *http.Client {
	return &http.Client{Timeout: timeout, CheckRedirect: refuseInsecureRedirect}
}

// accountErrorFrom reads a provider's error text as a key or allowance problem.
func accountErrorFrom(name, msg string) error {
	lower := strings.ToLower(msg)
	switch {
	case strings.Contains(lower, "key") || strings.Contains(lower, "unauthori") || strings.Contains(lower, "forbidden"):
		return ErrProviderKey
	case strings.Contains(lower, "credit") || strings.Contains(lower, "balance") || strings.Contains(lower, "quota") ||
		strings.Contains(lower, "limit") || strings.Contains(lower, "usage") || strings.Contains(lower, "insufficient"):
		return ErrProviderCredits
	}
	return fmt.Errorf("%s: %s", name, msg)
}

// applyVerdict sets a normalised external status on a result.
func applyVerdict(res *Result, provider, status string) bool {
	v, ok := NormalizeExternal(provider, status)
	if !ok {
		return false
	}
	res.Status, res.SubStatus = v.Status, v.SubStatus
	res.IsCatchAll = v.SubStatus == SubStatusCatchAll
	return true
}

// Reoon is Reoon Email Verifier's real-time API (power mode).
type Reoon struct {
	apiKey  string
	baseURL string
	client  *http.Client
}

func NewReoon(apiKey, baseURL string) *Reoon {
	if baseURL == "" {
		baseURL = "https://emailverifier.reoon.com"
	}
	return &Reoon{apiKey: strings.TrimSpace(apiKey), baseURL: strings.TrimRight(baseURL, "/"), client: freeTierClient(90 * time.Second)}
}

func (r *Reoon) Check(ctx context.Context, email string) (Result, error) {
	res := Result{Email: strings.ToLower(strings.TrimSpace(email)), CheckedAt: time.Now().UTC(), Status: StatusUnknown, Provider: ProviderReoon}
	q := url.Values{"email": {res.Email}, "key": {r.apiKey}, "mode": {"power"}}
	code, body, err := keyedGET(ctx, r.client, "reoon", r.baseURL+"/api/v1/verify", q)
	if err != nil {
		res.Reason = err.Error()
		return res, err
	}
	var out struct {
		Status       string `json:"status"`
		Reason       string `json:"reason"`
		Message      string `json:"message"`
		MXAccepts    *bool  `json:"mx_accepts_mail"`
		IsCatchAll   bool   `json:"is_catch_all"`
		IsRole       bool   `json:"is_role_account"`
		IsDisposable bool   `json:"is_disposable"`
	}
	_ = json.Unmarshal(body, &out)
	if code == http.StatusUnauthorized || code == http.StatusForbidden {
		res.Reason = "reoon rejected the API key"
		return res, ErrProviderKey
	}
	if out.Status == "error" || code == http.StatusPaymentRequired || code == http.StatusTooManyRequests {
		msg := strings.TrimSpace(out.Reason + " " + out.Message)
		if msg == "" {
			msg = fmt.Sprintf("http %d", code)
		}
		res.Reason = "reoon: " + msg
		return res, accountErrorFrom("reoon", msg)
	}
	if code != http.StatusOK {
		res.Reason = fmt.Sprintf("reoon answered HTTP %d", code)
		return res, fmt.Errorf("reoon: http %d", code)
	}
	if !applyVerdict(&res, ProviderReoon, out.Status) {
		res.Reason = "reoon result not recognised: " + out.Status
		return res, nil
	}
	if out.MXAccepts != nil {
		res.HasMX = *out.MXAccepts
	} else {
		res.HasMX = res.Status != StatusInvalid
	}
	if out.IsCatchAll && res.Status == StatusValid {
		res.Status, res.SubStatus, res.IsCatchAll = StatusRisky, SubStatusCatchAll, true
	}
	res.Reason = "reoon: " + out.Status
	return res, nil
}

// ObservesBalance is true: the balance endpoint reports daily and instant credits.
func (r *Reoon) ObservesBalance() bool { return true }

func (r *Reoon) Account(ctx context.Context) (*int, error) {
	code, body, err := keyedGET(ctx, r.client, "reoon", r.baseURL+"/api/v1/check-account-balance/", url.Values{"key": {r.apiKey}})
	if err != nil {
		return nil, err
	}
	var out struct {
		APIStatus string `json:"api_status"`
		Status    string `json:"status"`
		Reason    string `json:"reason"`
		Daily     int    `json:"remaining_daily_credits"`
		Instant   int    `json:"remaining_instant_credits"`
	}
	_ = json.Unmarshal(body, &out)
	if code == http.StatusUnauthorized || code == http.StatusForbidden {
		return nil, ErrProviderKey
	}
	if out.Status == "error" {
		return nil, accountErrorFrom("reoon", out.Reason)
	}
	if code != http.StatusOK {
		return nil, fmt.Errorf("reoon: http %d", code)
	}
	if out.APIStatus != "" && !strings.EqualFold(out.APIStatus, "active") {
		return nil, ErrProviderKey
	}
	n := out.Daily + out.Instant
	return &n, nil
}

// EmailVerifyIO is EmailVerify.io's real-time validation API.
type EmailVerifyIO struct {
	apiKey  string
	baseURL string
	client  *http.Client
}

func NewEmailVerifyIO(apiKey, baseURL string) *EmailVerifyIO {
	if baseURL == "" {
		baseURL = "https://app.emailverify.io"
	}
	return &EmailVerifyIO{apiKey: strings.TrimSpace(apiKey), baseURL: strings.TrimRight(baseURL, "/"), client: freeTierClient(60 * time.Second)}
}

func (e *EmailVerifyIO) Check(ctx context.Context, email string) (Result, error) {
	res := Result{Email: strings.ToLower(strings.TrimSpace(email)), CheckedAt: time.Now().UTC(), Status: StatusUnknown, Provider: ProviderEmailVerifyIO}
	code, body, err := keyedGET(ctx, e.client, "emailverify.io", e.baseURL+"/api/v1/validate", url.Values{"key": {e.apiKey}, "email": {res.Email}})
	if err != nil {
		res.Reason = err.Error()
		return res, err
	}
	var out struct {
		Status    string `json:"status"`
		SubStatus string `json:"sub_status"`
		Message   string `json:"message"`
		Error     string `json:"error"`
	}
	if json.Unmarshal(body, &out) != nil {
		// Errors come back as a bare sentence.
		out.Message = strings.TrimSpace(string(body))
	}
	if code == http.StatusUnauthorized || code == http.StatusForbidden {
		res.Reason = "emailverify.io rejected the API key"
		return res, ErrProviderKey
	}
	if out.Status == "" {
		msg := strings.TrimSpace(out.Message + " " + out.Error)
		if msg == "" {
			msg = fmt.Sprintf("http %d", code)
		}
		res.Reason = "emailverify.io: " + msg
		return res, accountErrorFrom("emailverify.io", msg)
	}
	if !applyVerdict(&res, ProviderEmailVerifyIO, out.Status) {
		res.Reason = "emailverify.io result not recognised: " + out.Status
		return res, nil
	}
	sub := vocabKey(out.SubStatus)
	switch {
	case strings.Contains(sub, "nodns") || strings.Contains(sub, "nomx"):
		res.SubStatus = SubStatusNoMX
	case strings.Contains(sub, "quota") || strings.Contains(sub, "full"):
		res.SubStatus = SubStatusMailboxFull
	}
	res.HasMX = res.SubStatus != SubStatusNoMX
	res.Reason = "emailverify.io: " + out.Status
	if out.SubStatus != "" {
		res.Reason += " (" + out.SubStatus + ")"
	}
	return res, nil
}

func (e *EmailVerifyIO) ObservesBalance() bool { return true }

func (e *EmailVerifyIO) Account(ctx context.Context) (*int, error) {
	code, body, err := keyedGET(ctx, e.client, "emailverify.io", e.baseURL+"/api/v2/check-account-balance", url.Values{"key": {e.apiKey}})
	if err != nil {
		return nil, err
	}
	var out struct {
		APIStatus string `json:"api_status"`
		Credits   *int   `json:"available_credits"`
		Message   string `json:"message"`
	}
	if json.Unmarshal(body, &out) != nil {
		out.Message = strings.TrimSpace(string(body))
	}
	if code == http.StatusUnauthorized || code == http.StatusForbidden {
		return nil, ErrProviderKey
	}
	if out.Credits == nil {
		msg := out.Message
		if msg == "" {
			msg = fmt.Sprintf("http %d", code)
		}
		return nil, accountErrorFrom("emailverify.io", msg)
	}
	if out.APIStatus != "" && !strings.EqualFold(out.APIStatus, "enabled") {
		return nil, ErrProviderKey
	}
	return out.Credits, nil
}

// Hunter is Hunter.io's Email Verifier.
type Hunter struct {
	apiKey  string
	baseURL string
	client  *http.Client
	// pending is how long to wait before asking again for a check still running.
	pending time.Duration
}

func NewHunter(apiKey, baseURL string) *Hunter {
	if baseURL == "" {
		baseURL = "https://api.hunter.io"
	}
	return &Hunter{apiKey: strings.TrimSpace(apiKey), baseURL: strings.TrimRight(baseURL, "/"), client: freeTierClient(40 * time.Second), pending: 4 * time.Second}
}

type hunterErrors struct {
	Errors []struct {
		ID      string `json:"id"`
		Code    int    `json:"code"`
		Details string `json:"details"`
	} `json:"errors"`
}

func (h hunterErrors) text() string {
	var parts []string
	for _, e := range h.Errors {
		parts = append(parts, strings.TrimSpace(e.ID+" "+e.Details))
	}
	return strings.Join(parts, "; ")
}

func (h *Hunter) Check(ctx context.Context, email string) (Result, error) {
	res := Result{Email: strings.ToLower(strings.TrimSpace(email)), CheckedAt: time.Now().UTC(), Status: StatusUnknown, Provider: ProviderHunter}
	q := url.Values{"email": {res.Email}, "api_key": {h.apiKey}}
	var (
		code int
		body []byte
		err  error
	)
	// A slow mail server answers 202 first; asking again costs nothing.
	for attempt := 0; attempt < 4; attempt++ {
		code, body, err = keyedGET(ctx, h.client, "hunter", h.baseURL+"/v2/email-verifier", q)
		if err != nil {
			res.Reason = err.Error()
			return res, err
		}
		if code != http.StatusAccepted {
			break
		}
		select {
		case <-ctx.Done():
			res.Reason = "hunter: still verifying"
			return res, nil
		case <-time.After(h.pending):
		}
	}
	var errs hunterErrors
	_ = json.Unmarshal(body, &errs)
	switch {
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		res.Reason = "hunter rejected the API key"
		return res, ErrProviderKey
	case code == http.StatusTooManyRequests:
		res.Reason = "hunter: " + errs.text()
		// 429 is both the per-second limit and an exhausted plan.
		if t := strings.ToLower(errs.text()); strings.Contains(t, "usage") || strings.Contains(t, "credit") || strings.Contains(t, "plan") {
			return res, ErrProviderCredits
		}
		return res, fmt.Errorf("hunter: rate limited")
	case code == http.StatusAccepted || code == 222:
		res.Reason = "hunter could not get an answer from the mail server yet"
		return res, nil
	case code == 451:
		// The owner asked Hunter to stop processing the address.
		res.Status, res.Reason = StatusInvalid, "hunter: the address owner asked not to be processed"
		return res, nil
	case code == http.StatusBadRequest:
		res.Status, res.SubStatus, res.Reason = StatusInvalid, SubStatusSyntax, "hunter: "+errs.text()
		return res, nil
	case code != http.StatusOK:
		res.Reason = fmt.Sprintf("hunter answered HTTP %d", code)
		return res, fmt.Errorf("hunter: http %d", code)
	}
	var out struct {
		Data struct {
			Status     string `json:"status"`
			Result     string `json:"result"`
			Disposable bool   `json:"disposable"`
			MXRecords  bool   `json:"mx_records"`
			SMTPCheck  bool   `json:"smtp_check"`
			AcceptAll  bool   `json:"accept_all"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		res.Reason = "hunter answered with an unreadable body"
		return res, err
	}
	d := out.Data
	status := d.Status
	// Webmail is a category, not a verdict; the SMTP check behind it is.
	if status == "webmail" {
		status = "unknown"
		if d.SMTPCheck && d.Result == "deliverable" {
			status = "valid"
		}
	}
	if !applyVerdict(&res, ProviderHunter, status) {
		res.Reason = "hunter result not recognised: " + d.Status
		return res, nil
	}
	res.HasMX = d.MXRecords
	res.Reason = "hunter: " + d.Status
	return res, nil
}

func (h *Hunter) ObservesBalance() bool { return true }

func (h *Hunter) Account(ctx context.Context) (*int, error) {
	code, body, err := keyedGET(ctx, h.client, "hunter", h.baseURL+"/v2/account", url.Values{"api_key": {h.apiKey}})
	if err != nil {
		return nil, err
	}
	if code == http.StatusUnauthorized || code == http.StatusForbidden {
		return nil, ErrProviderKey
	}
	if code != http.StatusOK {
		var errs hunterErrors
		_ = json.Unmarshal(body, &errs)
		return nil, accountErrorFrom("hunter", fmt.Sprintf("http %d %s", code, errs.text()))
	}
	var out struct {
		Data struct {
			Requests struct {
				Credits *struct {
					Remaining float64 `json:"remaining"`
				} `json:"credits"`
				Verifications *struct {
					Available int `json:"available"`
					Remaining int `json:"remaining"`
				} `json:"verifications"`
			} `json:"requests"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, err
	}
	r := out.Data.Requests
	var n int
	switch {
	case r.Verifications != nil && r.Verifications.Available > 0:
		n = r.Verifications.Remaining
	case r.Credits != nil:
		// A verification costs half a credit.
		n = int(math.Floor(r.Credits.Remaining * 2))
	}
	return &n, nil
}
