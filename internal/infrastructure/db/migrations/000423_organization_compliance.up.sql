-- Sendwell: the sender identity every campaign email carries (company, address,
-- KvK number), and the data-source line. One row per workspace.
CREATE TABLE organization_compliance (
    organization_id     uuid PRIMARY KEY REFERENCES organizations (id) ON DELETE CASCADE,
    company_name        text NOT NULL DEFAULT '',
    legal_form          text NOT NULL DEFAULT '',
    address_line        text NOT NULL DEFAULT '',
    postcode            text NOT NULL DEFAULT '',
    city                text NOT NULL DEFAULT '',
    country             text NOT NULL DEFAULT 'NL',
    kvk_number          text NOT NULL DEFAULT '',
    vat_number          text NOT NULL DEFAULT '',
    language            text NOT NULL DEFAULT 'nl' CHECK (language IN ('nl', 'en')),
    data_source_enabled boolean NOT NULL DEFAULT true,
    data_source_text    text NOT NULL DEFAULT '',
    updated_by_user_id  uuid REFERENCES users (id) ON DELETE SET NULL,
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now()
);
