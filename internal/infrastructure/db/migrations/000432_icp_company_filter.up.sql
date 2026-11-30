-- Sendwell: the company side of the ideal customer profile (size, revenue,
-- type, founded, technologies) and title words that rule a person out.
ALTER TABLE workspace_icp
    ADD COLUMN company_filter jsonb NOT NULL DEFAULT '{}'::jsonb,
    ADD COLUMN exclude_titles text[] NOT NULL DEFAULT '{}';
