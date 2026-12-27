CREATE TABLE IF NOT EXISTS tariff_snapshots (
    id BIGSERIAL PRIMARY KEY,
    product_id BIGINT NOT NULL REFERENCES lead_products(id) ON DELETE CASCADE,
    firm_id BIGINT NOT NULL DEFAULT 0,
    captured_by_user_id BIGINT NOT NULL DEFAULT 0,
    captured_by_name VARCHAR(150) NOT NULL DEFAULT '',
    origin_country VARCHAR(16) NOT NULL DEFAULT '',
    destination_country VARCHAR(16) NOT NULL DEFAULT '',
    hs_code VARCHAR(32) NOT NULL DEFAULT '',
    national_hs_code VARCHAR(32) NOT NULL DEFAULT '',
    duty_kind VARCHAR(24) NOT NULL DEFAULT 'unknown',
    fta_duty_kind VARCHAR(24) NOT NULL DEFAULT '',
    mfn_rate_percent DOUBLE PRECISION NULL,
    fta_rate_percent DOUBLE PRECISION NULL,
    raw_mfn_text TEXT NOT NULL DEFAULT '',
    raw_fta_text TEXT NOT NULL DEFAULT '',
    applied_rate_type VARCHAR(16) NOT NULL DEFAULT '',
    applied_duty_amount DOUBLE PRECISION NULL,
    deal_value DOUBLE PRECISION NOT NULL DEFAULT 0,
    currency VARCHAR(12) NOT NULL DEFAULT 'USD',
    source VARCHAR(40) NOT NULL DEFAULT 'unavailable',
    source_label VARCHAR(120) NOT NULL DEFAULT '',
    data_year INT NOT NULL DEFAULT 0,
    fta_name TEXT NOT NULL DEFAULT '',
    program_matched TEXT NOT NULL DEFAULT '',
    certificate_required TEXT NOT NULL DEFAULT '',
    footnotes_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    note TEXT NOT NULL DEFAULT '',
    snapshot_sha256 VARCHAR(64) NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_tariff_snapshots_product_created
    ON tariff_snapshots(product_id, created_at DESC);

CREATE INDEX IF NOT EXISTS idx_tariff_snapshots_firm
    ON tariff_snapshots(firm_id);
