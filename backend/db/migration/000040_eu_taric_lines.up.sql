CREATE TABLE IF NOT EXISTS eu_taric_lines (
    id BIGSERIAL PRIMARY KEY,
    taric_code VARCHAR(16) NOT NULL,
    origin_geo VARCHAR(16) NOT NULL DEFAULT '1011',
    measure_type VARCHAR(24) NOT NULL DEFAULT 'MFN',
    duty_expr TEXT NOT NULL DEFAULT '',
    duty_kind VARCHAR(24) NOT NULL DEFAULT 'unknown',
    duty_rate_percent DOUBLE PRECISION NULL,
    fr_vat_percent DOUBLE PRECISION NULL,
    description TEXT NOT NULL DEFAULT '',
    source_tag VARCHAR(64) NOT NULL DEFAULT '',
    valid_from DATE NOT NULL DEFAULT CURRENT_DATE,
    valid_to DATE NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_eu_taric_active_lookup
    ON eu_taric_lines(taric_code, origin_geo)
    WHERE valid_to IS NULL;

CREATE INDEX IF NOT EXISTS idx_eu_taric_code_prefix
    ON eu_taric_lines(taric_code varchar_pattern_ops);

CREATE TABLE IF NOT EXISTS eu_taric_staging (
    taric_code VARCHAR(16) NOT NULL,
    origin_geo VARCHAR(16) NOT NULL DEFAULT '1011',
    measure_type VARCHAR(24) NOT NULL DEFAULT 'MFN',
    duty_expr TEXT NOT NULL DEFAULT '',
    duty_kind VARCHAR(24) NOT NULL DEFAULT 'unknown',
    duty_rate_percent DOUBLE PRECISION NULL,
    fr_vat_percent DOUBLE PRECISION NULL,
    description TEXT NOT NULL DEFAULT '',
    source_tag VARCHAR(64) NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS eu_taric_sync_runs (
    id BIGSERIAL PRIMARY KEY,
    source_tag VARCHAR(64) NOT NULL DEFAULT '',
    source_date VARCHAR(32) NOT NULL DEFAULT '',
    status VARCHAR(24) NOT NULL DEFAULT 'running',
    staged_rows INT NOT NULL DEFAULT 0,
    inserted_rows INT NOT NULL DEFAULT 0,
    retired_rows INT NOT NULL DEFAULT 0,
    error_message TEXT NOT NULL DEFAULT '',
    started_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    finished_at TIMESTAMPTZ NULL
);
