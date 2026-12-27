CREATE TABLE IF NOT EXISTS origin_declarations (
    id BIGSERIAL PRIMARY KEY,
    product_id BIGINT NOT NULL UNIQUE REFERENCES lead_products(id) ON DELETE CASCADE,
    firm_id BIGINT NOT NULL DEFAULT 0,
    origin_country VARCHAR(16) NOT NULL DEFAULT '',
    destination_country VARCHAR(16) NOT NULL DEFAULT '',
    hs_code VARCHAR(32) NOT NULL DEFAULT '',
    fta_name VARCHAR(200) NOT NULL DEFAULT '',
    qualification_basis VARCHAR(40) NOT NULL DEFAULT 'unsure',
    non_originating_pct DOUBLE PRECISION NULL,
    ctc_met BOOLEAN NOT NULL DEFAULT FALSE,
    direct_transport_met BOOLEAN NOT NULL DEFAULT FALSE,
    coo_requested BOOLEAN NOT NULL DEFAULT FALSE,
    notes TEXT NOT NULL DEFAULT '',
    declared_by_user_id BIGINT NOT NULL DEFAULT 0,
    declared_by_name VARCHAR(150) NOT NULL DEFAULT '',
    declaration_sha256 VARCHAR(64) NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_origin_declarations_firm
    ON origin_declarations(firm_id);
