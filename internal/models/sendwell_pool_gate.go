package models

import "time"

// Sendwell: what the warmup pool gate counts, and its verdict.

// WarmupPoolMakeup is the eligible receiving mailboxes in one pool.
type WarmupPoolMakeup struct {
	Mailboxes  int `json:"mailboxes"`
	Workspaces int `json:"workspaces"`
	Domains    int `json:"domains"`
	Google     int `json:"google"`
	Microsoft  int `json:"microsoft"`
}

// Reasons a pool is not ready, in WarmupPoolReadiness.Missing.
const (
	PoolGateMissingMailboxes  = "mailboxes"
	PoolGateMissingWorkspaces = "workspaces"
	PoolGateMissingDomains    = "domains"
	PoolGateMissingGoogle     = "google"
	PoolGateMissingMicrosoft  = "microsoft"
)

// WarmupPoolReadiness is whether a pool may start new warmup threads.
type WarmupPoolReadiness struct {
	PoolType                  string           `json:"pool_type"`
	Enabled                   bool             `json:"enabled"`
	Ready                     bool             `json:"ready"`
	Makeup                    WarmupPoolMakeup `json:"makeup"`
	MinMailboxes              int              `json:"min_mailboxes"`
	MinWorkspaces             int              `json:"min_workspaces"`
	MinDomains                int              `json:"min_domains"`
	RequireGoogleAndMicrosoft bool             `json:"require_google_and_microsoft"`
	Missing                   []string         `json:"missing,omitempty"`
	// OpenedAt is when the pool first met the minimum; warmup ramps count from it.
	OpenedAt *time.Time `json:"opened_at,omitempty"`
}

// NamedCount is one row of a pool breakdown.
type NamedCount struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// WarmupPoolBreakdown is the admin view of who is in a pool.
type WarmupPoolBreakdown struct {
	Workspaces []NamedCount `json:"workspaces"`
	Domains    []NamedCount `json:"domains"`
	Providers  []NamedCount `json:"providers"`
}

// The Sendwell new-mailbox schedule as a send-plan limit and an estimate bottleneck.
const (
	SendLimitNewMailboxRamp          = "new_mailbox_ramp"
	EstimateBottleneckNewMailboxRamp = "new_mailbox_ramp"
)
