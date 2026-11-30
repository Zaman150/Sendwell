-- Sendwell: the lead finder's AI columns, a question asked of every company.
ALTER TABLE workspace_icp
    ADD COLUMN ai_columns jsonb NOT NULL DEFAULT '[]'::jsonb;
