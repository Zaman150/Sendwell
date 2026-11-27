package warmupramp

import (
	"context"
	"time"

	"github.com/warmbly/warmbly/internal/models"
)

// Sendwell: every mailbox climbs a fixed cold schedule from the day it was
// connected, warmed or not, so a new mailbox never starts at its full cap.

// ColdRampSourceNewMailbox marks a ColdRampInfo produced by the new-mailbox schedule.
const ColdRampSourceNewMailbox = "new_mailbox"

// NewMailboxRamp is the instance's cold schedule for new mailboxes: Steps[i]
// a day during the i-th StepDays block of unfrozen days, then the mailbox's own cap.
type NewMailboxRamp struct {
	Enabled  bool
	Steps    []int
	StepDays int
}

// NewMailboxRampSource resolves the schedule; instancesettings.Service satisfies it.
type NewMailboxRampSource interface {
	NewMailboxRamp(ctx context.Context) NewMailboxRamp
}

// Length is how many unfrozen days the schedule lasts.
func (r NewMailboxRamp) Length() time.Duration {
	if !r.Enabled || r.StepDays <= 0 {
		return 0
	}
	return time.Duration(len(r.Steps)*r.StepDays) * 24 * time.Hour
}

// Ceiling is the mailbox's cold cap today under the schedule, never above mailboxCap.
func (r NewMailboxRamp) Ceiling(connectedAt time.Time, freezes []time.Time, now time.Time, mailboxCap int) int {
	if !r.Enabled || r.StepDays <= 0 || len(r.Steps) == 0 || connectedAt.IsZero() {
		return mailboxCap
	}
	step := Days(connectedAt, freezes, now, FreezeWindow) / r.StepDays
	if step >= len(r.Steps) {
		return mailboxCap
	}
	return min(r.Steps[step], mailboxCap)
}

// Notice explains the schedule holding a mailbox below mailboxCap; nil when it is not.
func (r NewMailboxRamp) Notice(connectedAt time.Time, freezes []time.Time, now time.Time, mailboxCap int) *models.ColdRampInfo {
	ceiling := r.Ceiling(connectedAt, freezes, now, mailboxCap)
	if ceiling >= mailboxCap {
		return nil
	}
	days := Days(connectedAt, freezes, now, FreezeWindow)
	full := len(r.Steps) * r.StepDays
	for i, v := range r.Steps {
		if v >= mailboxCap {
			full = i * r.StepDays
			break
		}
	}
	return &models.ColdRampInfo{
		Ceiling:       ceiling,
		MailboxCap:    mailboxCap,
		DaysToFullCap: max(0, full-days),
		Held:          ColdHeldUntil(connectedAt, freezes, now, FreezeWindow) != nil,
		Source:        ColdRampSourceNewMailbox,
	}
}

// PoolAnchor is when a mailbox's warmup ramp starts counting: its own start, or
// the day its pool first opened when that is later, so days spent waiting for
// the pool are not banked as volume.
func PoolAnchor(warmupStart time.Time, poolOpenedAt *time.Time) time.Time {
	if poolOpenedAt != nil && poolOpenedAt.After(warmupStart) {
		return *poolOpenedAt
	}
	return warmupStart
}
