-- Sendwell: a workspace's ideal customer profile, the buying signals it counts,
-- how many people per company to find, and the pre-send checker's limits.
CREATE TABLE workspace_icp (
    organization_id    uuid PRIMARY KEY REFERENCES organizations (id) ON DELETE CASCADE,
    website_url        text NOT NULL DEFAULT '',
    what_we_sell       text NOT NULL DEFAULT '',
    who_buys           text NOT NULL DEFAULT '',
    industries         text[] NOT NULL DEFAULT '{}',
    regions            text[] NOT NULL DEFAULT '{}',
    disqualifiers      text[] NOT NULL DEFAULT '{}',
    signals            text[] NOT NULL DEFAULT '{}',
    people_per_company integer NOT NULL DEFAULT 2 CHECK (people_per_company BETWEEN 1 AND 10),
    banned_phrases     text[] NOT NULL DEFAULT '{}',
    max_words          integer NOT NULL DEFAULT 160 CHECK (max_words BETWEEN 20 AND 1000),
    max_links          integer NOT NULL DEFAULT 2 CHECK (max_links BETWEEN 0 AND 20),
    learned_at         timestamptz,
    updated_by_user_id uuid REFERENCES users (id) ON DELETE SET NULL,
    created_at         timestamptz NOT NULL DEFAULT now(),
    updated_at         timestamptz NOT NULL DEFAULT now()
);
