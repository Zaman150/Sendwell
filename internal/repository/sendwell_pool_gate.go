package repository

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/warmbly/warmbly/internal/models"
)

// Sendwell: the warmup pool gate's reads and its one-time opening stamp.

// WarmupPoolGateRepository counts a pool and records when it first opened.
type WarmupPoolGateRepository interface {
	Makeup(ctx context.Context, poolType string) (models.WarmupPoolMakeup, error)
	// RecordCheck stores the first verdict and the moment the pool first opened, and returns that moment.
	RecordCheck(ctx context.Context, poolType string, ready bool) (*time.Time, error)
	Breakdown(ctx context.Context, poolType string) (models.WarmupPoolBreakdown, error)
}

type warmupPoolGateRepository struct {
	db *pgxpool.Pool
}

// NewWarmupPoolGateRepository reads the pool through the same eligibility as partner selection.
func NewWarmupPoolGateRepository(db *pgxpool.Pool) WarmupPoolGateRepository {
	return &warmupPoolGateRepository{db: db}
}

// poolMembersSQL is every mailbox partner selection could write to in pool $1.
var poolMembersSQL = `
	FROM warmup_pool_participants wpp
	JOIN warmup_pools wp ON wp.id = wpp.pool_id
	JOIN email_accounts ea ON ea.id = wpp.email_account_id
	WHERE wp.pool_type = $1 AND ` + partnerEligibleSQL

func (r *warmupPoolGateRepository) Makeup(ctx context.Context, poolType string) (models.WarmupPoolMakeup, error) {
	var m models.WarmupPoolMakeup
	group := recipientGroupSQL("ea")
	err := r.db.QueryRow(ctx, `
		SELECT COUNT(DISTINCT ea.id),
		       COUNT(DISTINCT ea.organization_id),
		       COUNT(DISTINCT lower(split_part(ea.email, '@', 2))),
		       COUNT(DISTINCT ea.id) FILTER (WHERE `+group+` = 'google'),
		       COUNT(DISTINCT ea.id) FILTER (WHERE `+group+` = 'microsoft')
		`+poolMembersSQL, poolType).Scan(&m.Mailboxes, &m.Workspaces, &m.Domains, &m.Google, &m.Microsoft)
	return m, err
}

func (r *warmupPoolGateRepository) RecordCheck(ctx context.Context, poolType string, ready bool) (*time.Time, error) {
	// A pool ready on its very first check was warming before the gate: the epoch keeps its ramps where they were.
	if _, err := r.db.Exec(ctx, `
		INSERT INTO warmup_pool_gate_state (pool_type, opened_at, checked_at)
		VALUES ($1, CASE WHEN $2 THEN 'epoch'::timestamptz END, NOW())
		ON CONFLICT (pool_type) DO UPDATE
		   SET opened_at = COALESCE(warmup_pool_gate_state.opened_at, CASE WHEN $2 THEN NOW() END),
		       checked_at = NOW()
	`, poolType, ready); err != nil {
		return nil, err
	}
	var opened *time.Time
	err := r.db.QueryRow(ctx, `SELECT opened_at FROM warmup_pool_gate_state WHERE pool_type = $1`, poolType).Scan(&opened)
	return opened, err
}

func (r *warmupPoolGateRepository) Breakdown(ctx context.Context, poolType string) (models.WarmupPoolBreakdown, error) {
	var out models.WarmupPoolBreakdown
	queries := []struct {
		key  string
		dest *[]models.NamedCount
	}{
		{`COALESCE((SELECT o.name FROM organizations o WHERE o.id = ea.organization_id), ea.organization_id::text)`, &out.Workspaces},
		{`lower(split_part(ea.email, '@', 2))`, &out.Domains},
		{recipientGroupSQL("ea"), &out.Providers},
	}
	for _, q := range queries {
		rows, err := r.db.Query(ctx, `SELECT `+q.key+` AS name, COUNT(DISTINCT ea.id) `+poolMembersSQL+` GROUP BY 1 ORDER BY 2 DESC, 1 LIMIT 200`, poolType)
		if err != nil {
			return out, err
		}
		list := []models.NamedCount{}
		for rows.Next() {
			var n models.NamedCount
			if err := rows.Scan(&n.Name, &n.Count); err != nil {
				rows.Close()
				return out, err
			}
			list = append(list, n)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return out, err
		}
		*q.dest = list
	}
	return out, nil
}
