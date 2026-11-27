package instancesettings

import (
	"context"

	"github.com/warmbly/warmbly/internal/app/warmupramp"
	"github.com/warmbly/warmbly/internal/config"
)

// Sendwell: the new-mailbox cold schedule and the warmup pool's minimum size.

// Bounds on the two Sendwell sections.
const (
	NewMailboxRampStepDaysDefault = 7
	NewMailboxRampStepDaysMax     = 30
	NewMailboxRampStepsMax        = 12

	PoolGateMinMailboxesDefault  = 30
	PoolGateMinWorkspacesDefault = 3
	PoolGateMinDomainsDefault    = 5
	PoolGateMinMax               = 1000
)

// NewMailboxRampStepsDefault is 5 a day in week one, then 10, 20 and 30.
func NewMailboxRampStepsDefault() []int { return []int{5, 10, 20, 30} }

// NewMailboxRamp is the cold schedule every mailbox follows from the day it is connected.
type NewMailboxRamp struct {
	Enabled  bool  `json:"enabled"`
	Steps    []int `json:"steps"`
	StepDays int   `json:"step_days"`
}

// WarmupPoolGate holds warmup's new threads until the pool is big and varied enough.
type WarmupPoolGate struct {
	Enabled                   bool `json:"enabled"`
	MinMailboxes              int  `json:"min_mailboxes"`
	MinWorkspaces             int  `json:"min_workspaces"`
	MinDomains                int  `json:"min_domains"`
	RequireGoogleAndMicrosoft bool `json:"require_google_and_microsoft"`
}

// DefaultNewMailboxRamp is on, with the default schedule.
func DefaultNewMailboxRamp() NewMailboxRamp {
	return NewMailboxRamp{Enabled: true, Steps: NewMailboxRampStepsDefault(), StepDays: NewMailboxRampStepDaysDefault}
}

// DefaultWarmupPoolGate is on: 30 mailboxes, 3 workspaces, 5 domains, Google and Microsoft both present.
func DefaultWarmupPoolGate() WarmupPoolGate {
	return WarmupPoolGate{
		Enabled:                   true,
		MinMailboxes:              PoolGateMinMailboxesDefault,
		MinWorkspaces:             PoolGateMinWorkspacesDefault,
		MinDomains:                PoolGateMinDomainsDefault,
		RequireGoogleAndMicrosoft: true,
	}
}

// Normalize keeps the schedule usable: empty means the default, each step is
// at least one and never lower than the one before.
func (r *NewMailboxRamp) Normalize() {
	if len(r.Steps) == 0 {
		r.Steps = NewMailboxRampStepsDefault()
	}
	if len(r.Steps) > NewMailboxRampStepsMax {
		r.Steps = r.Steps[:NewMailboxRampStepsMax]
	}
	steps := make([]int, len(r.Steps))
	prev := 1
	for i, v := range r.Steps {
		v = min(max(v, prev), config.LimitMax)
		steps[i], prev = v, v
	}
	r.Steps = steps
	if r.StepDays <= 0 {
		r.StepDays = NewMailboxRampStepDaysDefault
	}
	r.StepDays = min(r.StepDays, NewMailboxRampStepDaysMax)
}

// Normalize clamps the minimums; zero and negative mean the default, never "no minimum".
func (g *WarmupPoolGate) Normalize() {
	clamp := func(v, def, lo int) int {
		if v <= 0 {
			return def
		}
		return min(max(v, lo), PoolGateMinMax)
	}
	g.MinMailboxes = clamp(g.MinMailboxes, PoolGateMinMailboxesDefault, 2)
	g.MinWorkspaces = clamp(g.MinWorkspaces, PoolGateMinWorkspacesDefault, 1)
	g.MinDomains = clamp(g.MinDomains, PoolGateMinDomainsDefault, 1)
}

// Policy is the schedule in the form the scheduler reads.
func (r NewMailboxRamp) Policy() warmupramp.NewMailboxRamp {
	return warmupramp.NewMailboxRamp{Enabled: r.Enabled, Steps: append([]int(nil), r.Steps...), StepDays: r.StepDays}
}

// sendwellPatch is the partial update for the two sections.
type sendwellPatch struct {
	NewMailboxRamp *struct {
		Enabled  *bool  `json:"enabled"`
		Steps    *[]int `json:"steps"`
		StepDays *int   `json:"step_days"`
	} `json:"new_mailbox_ramp"`
	WarmupPoolGate *struct {
		Enabled                   *bool `json:"enabled"`
		MinMailboxes              *int  `json:"min_mailboxes"`
		MinWorkspaces             *int  `json:"min_workspaces"`
		MinDomains                *int  `json:"min_domains"`
		RequireGoogleAndMicrosoft *bool `json:"require_google_and_microsoft"`
	} `json:"warmup_pool_gate"`
}

func (p sendwellPatch) apply(doc *Document) {
	if r := p.NewMailboxRamp; r != nil {
		if r.Enabled != nil {
			doc.NewMailboxRamp.Enabled = *r.Enabled
		}
		if r.Steps != nil {
			doc.NewMailboxRamp.Steps = append([]int(nil), (*r.Steps)...)
		}
		if r.StepDays != nil {
			doc.NewMailboxRamp.StepDays = *r.StepDays
		}
	}
	if g := p.WarmupPoolGate; g != nil {
		if g.Enabled != nil {
			doc.WarmupPoolGate.Enabled = *g.Enabled
		}
		if g.MinMailboxes != nil {
			doc.WarmupPoolGate.MinMailboxes = *g.MinMailboxes
		}
		if g.MinWorkspaces != nil {
			doc.WarmupPoolGate.MinWorkspaces = *g.MinWorkspaces
		}
		if g.MinDomains != nil {
			doc.WarmupPoolGate.MinDomains = *g.MinDomains
		}
		if g.RequireGoogleAndMicrosoft != nil {
			doc.WarmupPoolGate.RequireGoogleAndMicrosoft = *g.RequireGoogleAndMicrosoft
		}
	}
}

func (s *service) NewMailboxRamp(ctx context.Context) warmupramp.NewMailboxRamp {
	return s.Get(ctx).NewMailboxRamp.Policy()
}

func (s *service) PoolGate(ctx context.Context) WarmupPoolGate {
	return s.Get(ctx).WarmupPoolGate
}
