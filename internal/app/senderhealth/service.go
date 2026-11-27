// Package senderhealth snapshots each mailbox's sender health every hour (its
// 7-day inbox rate at Google, Microsoft and Yahoo, the score the dashboard
// already shows) and alerts by email and Slack when it drops.
package senderhealth

import (
	"context"
	"fmt"
	"math"
	"time"

	"github.com/google/uuid"
	"github.com/rs/zerolog/log"

	"github.com/warmbly/warmbly/internal/models"
	"github.com/warmbly/warmbly/internal/repository"
)

// Thresholds the dashboard and the alert share.
const (
	Green     = 90
	Amber     = 70
	DropAlert = 10
)

// Band names a score for display: "building" until 20 verified deliveries.
func Band(score *int, sample int) string {
	switch {
	case score == nil || sample < models.WarmupPlacementMinSample:
		return "building"
	case *score >= Green:
		return "green"
	case *score >= Amber:
		return "amber"
	default:
		return "red"
	}
}

// Decide is the alert rule: alert once when the score is below 70 after
// falling 10 or more points from its seven-day peak; re-arm at 70 or more.
func Decide(prev repository.SenderHealthState, score *int) (armed, alert bool) {
	armed = prev.AlertArmed
	if score == nil {
		return armed, false
	}
	if *score >= Amber {
		return true, false
	}
	if armed && prev.Peak != nil && *prev.Peak-*score >= DropAlert {
		return false, true
	}
	return armed, false
}

// Rates reads every mailbox's placement window for an organization.
type Rates interface {
	Rates(ctx context.Context, orgID uuid.UUID, senderID *uuid.UUID, since time.Time) (map[uuid.UUID]models.WarmupPlacementWindow, error)
}

// Store is the snapshot store.
type Store interface {
	OrganizationsWithMailboxes(ctx context.Context) ([]uuid.UUID, error)
	State(ctx context.Context, accountID uuid.UUID) (repository.SenderHealthState, error)
	Record(ctx context.Context, orgID, accountID uuid.UUID, at time.Time, score *int, sample int, armed, alerted bool) error
	MailboxAddress(ctx context.Context, accountID uuid.UUID) (string, error)
}

// Notifier raises the alert (email and Slack per each member's preferences).
type Notifier interface {
	NotifyOrg(ctx context.Context, orgID uuid.UUID, perm models.OrganizationPermission, exclude uuid.UUID, category models.NotificationCategory, title, body, link string, meta map[string]any, groupKey string)
}

// Service is the hourly snapshot.
type Service struct {
	Rates    Rates
	Store    Store
	Notifier Notifier
	Now      func() time.Time
}

// Run snapshots every mailbox once.
func (s *Service) Run(ctx context.Context) error {
	now := time.Now().UTC()
	if s.Now != nil {
		now = s.Now()
	}
	orgs, err := s.Store.OrganizationsWithMailboxes(ctx)
	if err != nil {
		return err
	}
	at := now.Truncate(time.Hour)
	for _, org := range orgs {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		windows, err := s.Rates.Rates(ctx, org, nil, models.WarmupPlacementWindowStart(now))
		if err != nil {
			log.Warn().Err(err).Str("organization_id", org.String()).Msg("sender health: rates unavailable")
			continue
		}
		for id, w := range windows {
			s.snapshot(ctx, org, id, at, w.Rate())
		}
	}
	return nil
}

func (s *Service) snapshot(ctx context.Context, org, id uuid.UUID, at time.Time, r models.WarmupPlacementRate) {
	var score *int
	if r.InboxRate != nil {
		v := int(math.Floor(*r.InboxRate))
		score = &v
	}
	prev, err := s.Store.State(ctx, id)
	if err != nil {
		log.Warn().Err(err).Str("email_account_id", id.String()).Msg("sender health: state unavailable")
		return
	}
	armed, alert := Decide(prev, score)
	if err := s.Store.Record(ctx, org, id, at, score, r.Delivered, armed, alert); err != nil {
		log.Warn().Err(err).Str("email_account_id", id.String()).Msg("sender health: could not record")
		return
	}
	if alert && s.Notifier != nil {
		addr, _ := s.Store.MailboxAddress(ctx, id)
		title := fmt.Sprintf("Sender health dropped to %d for %s", *score, addr)
		body := fmt.Sprintf("%s now lands %d%% of its warmup mail in the inbox at Google, Microsoft and Yahoo over the last 7 days, down from %d%%. "+
			"Check its authentication and recent content, and slow its sending until it recovers.", addr, *score, *prev.Peak)
		s.Notifier.NotifyOrg(ctx, org, models.PermManageEmails, uuid.Nil, models.NotifPlacementAlert, title, body, "/app/emails",
			map[string]any{"email_account_id": id.String(), "score": *score, "peak": *prev.Peak}, "sender_health:"+id.String())
	}
}
