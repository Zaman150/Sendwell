-- Sendwell: when each warmup pool first met its minimum size. A pool that was
-- already big enough on its first check is stamped at the epoch, so ramps that
-- were running before the gate existed keep their progress.
CREATE TABLE IF NOT EXISTS warmup_pool_gate_state (
    pool_type  text PRIMARY KEY,
    opened_at  timestamptz,
    checked_at timestamptz NOT NULL DEFAULT NOW()
);
