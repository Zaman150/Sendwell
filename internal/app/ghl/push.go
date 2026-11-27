package ghl

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/rs/zerolog/log"

	"github.com/warmbly/warmbly/internal/errx"
	"github.com/warmbly/warmbly/internal/models"
)

const (
	// pushLease is how long one process holds a push before another may take it over.
	pushLease = 5 * time.Minute
	// pushTimeout bounds one push, rate-limit waits included.
	pushTimeout = 2 * time.Minute
	// MaxPushAttempts is how many times a push is tried before it is marked failed.
	MaxPushAttempts = 8
	retryBatch      = 25
	// pushSource is the source HighLevel shows on contacts Sendwell creates.
	pushSource = "Sendwell"
)

// OnEvent is a webhook record sink: a reply whose intent the workspace counts as interested is queued for HighLevel.
func (s *Service) OnEvent(ctx context.Context, orgID uuid.UUID, eventType models.WebhookEventType, data any) {
	if eventType != models.WebhookEventCampaignReplyReceived || orgID == uuid.Nil {
		return
	}
	m, ok := data.(map[string]any)
	if !ok {
		return
	}
	email := strings.ToLower(strings.TrimSpace(str(m, "contact_email")))
	if email == "" {
		return
	}
	row, err := s.repo.GetSettings(ctx, orgID)
	if err != nil {
		log.Warn().Err(err).Str("org_id", orgID.String()).Msg("ghl: load settings for reply")
		return
	}
	if row == nil || !row.Enabled || !pushReady(row) {
		return
	}
	intent := InterestedIntent(row.InterestedIntents, str(m, "ai_intent"), str(m, "intent"))
	if intent == "" {
		return
	}
	p := &models.GHLPush{OrganizationID: orgID, ContactEmail: email, Intent: intent}
	if id, err := uuid.Parse(str(m, "campaign_id")); err == nil {
		p.CampaignID, p.CampaignKey = &id, id.String()
	}
	if id, err := uuid.Parse(str(m, "contact_id")); err == nil {
		p.ContactID = &id
	}
	created, err := s.repo.EnqueuePush(ctx, p)
	if err != nil {
		log.Warn().Err(err).Str("org_id", orgID.String()).Msg("ghl: queue push")
		return
	}
	if created {
		s.kick(p.ID)
	}
}

// InterestedIntent is the first of candidates the workspace counts as interested, or "".
func InterestedIntent(interested []string, candidates ...string) string {
	for _, c := range candidates {
		c = strings.ToLower(strings.TrimSpace(c))
		if c != "" && slices.Contains(interested, c) {
			return c
		}
	}
	return ""
}

func str(m map[string]any, key string) string {
	switch v := m[key].(type) {
	case string:
		return v
	case fmt.Stringer:
		return v.String()
	}
	return ""
}

// kick pushes one row now when a slot is free; otherwise the retry loop picks it up.
func (s *Service) kick(id uuid.UUID) {
	select {
	case s.slots <- struct{}{}:
	default:
		return
	}
	s.spawn(func() {
		defer func() { <-s.slots }()
		ctx, cancel := context.WithTimeout(context.Background(), pushTimeout)
		defer cancel()
		p, err := s.repo.ClaimPush(ctx, id, pushLease)
		if err != nil || p == nil {
			return
		}
		s.process(ctx, p)
	})
}

// RunDue pushes up to one batch of due pushes and reports how many it took.
func (s *Service) RunDue(ctx context.Context) int {
	due, err := s.repo.ClaimDuePushes(ctx, retryBatch, pushLease)
	if err != nil {
		log.Warn().Err(err).Msg("ghl: claim due pushes")
		return 0
	}
	for i := range due {
		pctx, cancel := context.WithTimeout(ctx, pushTimeout)
		s.process(pctx, &due[i])
		cancel()
	}
	return len(due)
}

// StartRetryLoop retries due pushes every interval until ctx ends.
func (s *Service) StartRetryLoop(ctx context.Context, interval time.Duration) {
	if interval <= 0 {
		interval = time.Minute
	}
	go func() {
		t := time.NewTicker(interval)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				s.RunDue(ctx)
			}
		}
	}()
}

// process pushes one claimed row and records the outcome; ids already written are reused on a retry.
func (s *Service) process(ctx context.Context, p *models.GHLPush) {
	p.Attempts++
	row, err := s.repo.GetSettings(ctx, p.OrganizationID)
	if err != nil {
		s.finish(ctx, p, err)
		return
	}
	if row == nil || !row.Enabled || !pushReady(row) {
		p.Status, p.LastError = models.GHLPushSkipped, "HighLevel sync was off when this reply was pushed"
		s.save(ctx, p)
		return
	}
	loc, ts, xerr := s.credentials(ctx, p.OrganizationID, row, "", "")
	if xerr != nil {
		s.finish(ctx, p, xerr)
		return
	}
	s.finish(ctx, p, s.pushTo(ctx, p, row, loc, ts))
}

func (s *Service) pushTo(ctx context.Context, p *models.GHLPush, row *models.GHLSettings, loc string, ts TokenSource) error {
	first, last, company, err := s.repo.ContactDetails(ctx, p.OrganizationID, p.ContactID, p.ContactEmail)
	if err != nil {
		return err
	}
	if p.GHLContactID == "" {
		id, _, err := s.api.UpsertContact(ctx, ts, ContactInput{
			LocationID: loc, Email: p.ContactEmail, FirstName: first, LastName: last, CompanyName: company, Source: pushSource,
		})
		if err != nil {
			return err
		}
		p.GHLContactID = id
		s.progress(ctx, p)
	}
	if err := s.api.AddTags(ctx, ts, loc, p.GHLContactID, row.Tags); err != nil {
		return err
	}
	if p.GHLOpportunityID == "" {
		campaign := ""
		if p.CampaignID != nil {
			if campaign, err = s.repo.CampaignName(ctx, p.OrganizationID, *p.CampaignID); err != nil {
				return err
			}
		}
		id, err := s.api.CreateOpportunity(ctx, ts, OpportunityInput{
			LocationID: loc, PipelineID: row.PipelineID, PipelineStageID: row.PipelineStageID,
			ContactID: p.GHLContactID, Name: OpportunityName(first, last, company, p.ContactEmail, campaign), Status: "open",
		})
		if err != nil {
			return err
		}
		p.GHLOpportunityID = id
		s.progress(ctx, p)
	}
	return nil
}

// OpportunityName is the person (or company, or address), then the campaign.
func OpportunityName(first, last, company, email, campaign string) string {
	who := strings.TrimSpace(strings.TrimSpace(first) + " " + strings.TrimSpace(last))
	if who == "" {
		who = strings.TrimSpace(company)
	}
	if who == "" {
		who = email
	}
	if campaign = strings.TrimSpace(campaign); campaign != "" {
		return who + " - " + campaign
	}
	return who
}

func (s *Service) progress(ctx context.Context, p *models.GHLPush) {
	if err := s.repo.SavePushProgress(ctx, p); err != nil {
		log.Warn().Err(err).Str("push_id", p.ID.String()).Msg("ghl: save push progress")
	}
}

// finish records success, a retry with backoff, or a final failure.
func (s *Service) finish(ctx context.Context, p *models.GHLPush, err error) {
	now := s.now()
	switch {
	case err == nil:
		p.Status, p.LastError, p.PushedAt = models.GHLPushPushed, "", &now
	case Retryable(err) && p.Attempts < MaxPushAttempts:
		p.Status, p.LastError = models.GHLPushPending, pushErrorText(err)
		p.NextAttemptAt = now.Add(Backoff(p.Attempts, err))
	default:
		p.Status, p.LastError = models.GHLPushFailed, pushErrorText(err)
	}
	s.save(ctx, p)
	if serr := s.repo.SetLastPush(ctx, p.OrganizationID, p.LastError, err == nil); serr != nil {
		log.Warn().Err(serr).Str("org_id", p.OrganizationID.String()).Msg("ghl: record last push")
	}
}

func (s *Service) save(ctx context.Context, p *models.GHLPush) {
	// The outcome is written even when the push ran out of time.
	wctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	if err := s.repo.FinishPush(wctx, p); err != nil {
		log.Warn().Err(err).Str("push_id", p.ID.String()).Msg("ghl: finish push")
	}
}

// Backoff grows with the attempt count and never undercuts a rate-limit wait.
func Backoff(attempt int, err error) time.Duration {
	d := time.Duration(attempt*attempt) * time.Minute
	var rl *RateLimitError
	if errors.As(err, &rl) && rl.RetryAfter > d {
		d = rl.RetryAfter
	}
	if d > 6*time.Hour {
		d = 6 * time.Hour
	}
	return d
}

// pushErrorText is the error shown on the push: HighLevel's own words, else a fixed sentence.
func pushErrorText(err error) string {
	var api *APIError
	var rl *RateLimitError
	var xe *errx.Error
	var msg string
	switch {
	case errors.As(err, &api), errors.As(err, &rl):
		msg = err.Error()
	case errors.As(err, &xe) && xe.Code < errx.Internal:
		msg = xe.Message
	default:
		log.Warn().Err(err).Msg("ghl: push failed")
		msg = "Sendwell could not reach HighLevel or read the contact. It will try again."
	}
	if len(msg) > 500 {
		msg = msg[:500]
	}
	return msg
}
