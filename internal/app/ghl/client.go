package ghl

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/warmbly/warmbly/internal/models"
)

const (
	// DefaultBaseURL is HighLevel's API v2 host.
	DefaultBaseURL = "https://services.leadconnectorhq.com"
	// APIVersion is the Version header every v2 call carries.
	APIVersion = "2021-07-28"
	// maxInlineWait is the longest a 429 is waited out inside one call; longer waits go back to the caller.
	maxInlineWait = 15 * time.Second
	maxRetries    = 2
	maxErrorBody  = 64 << 10
)

// TokenSource yields the bearer token for a location; a Marketplace OAuth source can refresh behind it.
type TokenSource interface {
	AccessToken(ctx context.Context) (string, error)
}

// StaticToken is a location-level Private Integration Token.
type StaticToken string

func (t StaticToken) AccessToken(context.Context) (string, error) {
	if strings.TrimSpace(string(t)) == "" {
		return "", errors.New("no HighLevel token")
	}
	return string(t), nil
}

// APIError is a non-2xx answer from HighLevel.
type APIError struct {
	Status     int
	Message    string
	Code       string
	ExistingID string
}

func (e *APIError) Error() string {
	if e.Message == "" {
		return fmt.Sprintf("HighLevel answered %d", e.Status)
	}
	return fmt.Sprintf("HighLevel answered %d: %s", e.Status, e.Message)
}

// RateLimitError is a 429 that was not waited out; RetryAfter is how long HighLevel asks for.
type RateLimitError struct{ RetryAfter time.Duration }

func (e *RateLimitError) Error() string {
	return fmt.Sprintf("HighLevel rate limit reached; retry in %s", e.RetryAfter.Round(time.Second))
}

// Retryable reports whether err may succeed on a later attempt.
func Retryable(err error) bool {
	var rl *RateLimitError
	if errors.As(err, &rl) {
		return true
	}
	var api *APIError
	if errors.As(err, &api) {
		switch {
		case api.Status >= 500, api.Status == http.StatusTooManyRequests, api.Status == http.StatusRequestTimeout,
			api.Status == http.StatusUnauthorized, api.Status == http.StatusForbidden:
			return true
		}
		return false
	}
	return err != nil
}

// Client calls HighLevel API v2, paced per location.
type Client struct {
	BaseURL string
	HTTP    *http.Client
	Limiter *Limiter
}

// NewClient is a client for baseURL, or the production host when empty.
func NewClient(baseURL string) *Client {
	if baseURL == "" {
		baseURL = DefaultBaseURL
	}
	return &Client{
		BaseURL: strings.TrimRight(baseURL, "/"),
		HTTP:    &http.Client{Timeout: 30 * time.Second},
		Limiter: NewLimiter(DefaultBurst, DefaultWindow),
	}
}

func (c *Client) do(ctx context.Context, ts TokenSource, locationID, method, path string, query url.Values, body, out any) error {
	var payload []byte
	if body != nil {
		var err error
		if payload, err = json.Marshal(body); err != nil {
			return err
		}
	}
	token, err := ts.AccessToken(ctx)
	if err != nil {
		return err
	}
	target := c.BaseURL + path
	if len(query) > 0 {
		target += "?" + query.Encode()
	}
	for attempt := 0; ; attempt++ {
		if err := c.Limiter.Wait(ctx, locationID); err != nil {
			return err
		}
		req, err := http.NewRequestWithContext(ctx, method, target, bytes.NewReader(payload))
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Version", APIVersion)
		req.Header.Set("Accept", "application/json")
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := c.HTTP.Do(req)
		if err != nil {
			return fmt.Errorf("HighLevel request failed: %w", err)
		}
		c.Limiter.Observe(locationID, resp.Header)
		if resp.StatusCode == http.StatusTooManyRequests {
			wait := retryWait(resp.Header, c.Limiter.window)
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxErrorBody))
			resp.Body.Close()
			c.Limiter.Pause(locationID, wait)
			if wait > maxInlineWait || attempt >= maxRetries {
				return &RateLimitError{RetryAfter: wait}
			}
			continue
		}
		return readResponse(resp, out)
	}
}

func readResponse(resp *http.Response, out any) error {
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return parseAPIError(resp)
	}
	if out == nil {
		return nil
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("HighLevel sent a response that could not be read: %w", err)
	}
	return nil
}

// retryWait follows HighLevel's guidance: Retry-After if present, the daily reset when the day is spent, else the burst window.
func retryWait(h http.Header, window time.Duration) time.Duration {
	if s, err := strconv.Atoi(strings.TrimSpace(h.Get("Retry-After"))); err == nil && s > 0 {
		return time.Duration(s) * time.Second
	}
	if h.Get("X-RateLimit-Daily-Remaining") == "0" {
		if ms := headerInt(h, "X-RateLimit-Daily-Reset"); ms > 0 {
			return time.Duration(ms) * time.Millisecond
		}
		return time.Hour
	}
	return intervalOf(h, window)
}

func parseAPIError(resp *http.Response) *APIError {
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBody))
	out := &APIError{Status: resp.StatusCode}
	var body struct {
		Message json.RawMessage `json:"message"`
		Error   string          `json:"error"`
		Code    any             `json:"code"`
		Meta    struct {
			ExistingID string `json:"existingId"`
		} `json:"meta"`
	}
	if json.Unmarshal(raw, &body) != nil {
		return out
	}
	var msg string
	var msgs []string
	switch {
	case json.Unmarshal(body.Message, &msg) == nil:
		out.Message = msg
	case json.Unmarshal(body.Message, &msgs) == nil:
		out.Message = strings.Join(msgs, "; ")
	default:
		out.Message = body.Error
	}
	if s, ok := body.Code.(string); ok {
		out.Code = s
	}
	out.ExistingID = body.Meta.ExistingID
	if len(out.Message) > 300 {
		out.Message = out.Message[:300]
	}
	return out
}

// ContactInput is the contact written by an upsert.
type ContactInput struct {
	LocationID  string `json:"locationId"`
	Email       string `json:"email,omitempty"`
	FirstName   string `json:"firstName,omitempty"`
	LastName    string `json:"lastName,omitempty"`
	CompanyName string `json:"companyName,omitempty"`
	Source      string `json:"source,omitempty"`
}

// UpsertContact creates or matches the location's contact by email and returns its id.
// Tags are left out on purpose: the upsert replaces every tag the contact has, so they go through AddTags.
func (c *Client) UpsertContact(ctx context.Context, ts TokenSource, in ContactInput) (string, bool, error) {
	var out struct {
		New     bool `json:"new"`
		Contact struct {
			ID string `json:"id"`
		} `json:"contact"`
	}
	if err := c.do(ctx, ts, in.LocationID, http.MethodPost, "/contacts/upsert", nil, in, &out); err != nil {
		return "", false, err
	}
	if out.Contact.ID == "" {
		return "", false, errors.New("HighLevel returned no contact id")
	}
	return out.Contact.ID, out.New, nil
}

// AddTags adds tags to a contact, keeping the ones it has.
func (c *Client) AddTags(ctx context.Context, ts TokenSource, locationID, contactID string, tags []string) error {
	if len(tags) == 0 {
		return nil
	}
	return c.do(ctx, ts, locationID, http.MethodPost, "/contacts/"+url.PathEscape(contactID)+"/tags", nil,
		map[string][]string{"tags": tags}, nil)
}

// ListPipelines returns the location's opportunity pipelines with their stages.
func (c *Client) ListPipelines(ctx context.Context, ts TokenSource, locationID string) ([]models.GHLPipeline, error) {
	var out struct {
		Pipelines []struct {
			ID     string `json:"id"`
			Name   string `json:"name"`
			Stages []struct {
				ID       string  `json:"id"`
				Name     string  `json:"name"`
				Position float64 `json:"position"`
			} `json:"stages"`
		} `json:"pipelines"`
	}
	if err := c.do(ctx, ts, locationID, http.MethodGet, "/opportunities/pipelines", url.Values{"locationId": {locationID}}, nil, &out); err != nil {
		return nil, err
	}
	pipelines := make([]models.GHLPipeline, 0, len(out.Pipelines))
	for _, p := range out.Pipelines {
		stages := make([]models.GHLStage, 0, len(p.Stages))
		for _, s := range p.Stages {
			stages = append(stages, models.GHLStage{ID: s.ID, Name: s.Name, Position: int(s.Position)})
		}
		pipelines = append(pipelines, models.GHLPipeline{ID: p.ID, Name: p.Name, Stages: stages})
	}
	return pipelines, nil
}

// OpportunityInput is an open opportunity for a contact.
type OpportunityInput struct {
	LocationID      string `json:"locationId"`
	PipelineID      string `json:"pipelineId"`
	PipelineStageID string `json:"pipelineStageId,omitempty"`
	ContactID       string `json:"contactId"`
	Name            string `json:"name"`
	Status          string `json:"status"`
}

// CreateOpportunity opens an opportunity and returns its id. When the contact already has
// one in the pipeline HighLevel refuses with the existing id, which is returned instead.
func (c *Client) CreateOpportunity(ctx context.Context, ts TokenSource, in OpportunityInput) (string, error) {
	if in.Status == "" {
		in.Status = "open"
	}
	if len(in.Name) > 255 {
		in.Name = in.Name[:255]
	}
	var out struct {
		Opportunity struct {
			ID string `json:"id"`
		} `json:"opportunity"`
	}
	err := c.do(ctx, ts, in.LocationID, http.MethodPost, "/opportunities/", nil, in, &out)
	var api *APIError
	if errors.As(err, &api) && api.Status == http.StatusBadRequest && api.ExistingID != "" {
		return api.ExistingID, nil
	}
	if err != nil {
		return "", err
	}
	if out.Opportunity.ID == "" {
		return "", errors.New("HighLevel returned no opportunity id")
	}
	return out.Opportunity.ID, nil
}
