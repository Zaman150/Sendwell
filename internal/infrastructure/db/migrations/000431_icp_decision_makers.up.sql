-- Sendwell: which decision makers the lead finder looks for first: role keys
-- (owner, executive, manager) and title words such as "marketing".
ALTER TABLE workspace_icp
    ADD COLUMN decision_makers text[] NOT NULL DEFAULT '{}';
