-- 000031_local_gov_watchlists.up.sql
-- Stores free, official live government sanctions lists (US OFAC SDN, UK FCDO, UN SC, EU FSF) locally for fast, zero-key screening.

CREATE TABLE IF NOT EXISTS watchlist_entities (
    id BIGSERIAL PRIMARY KEY,
    source VARCHAR(40) NOT NULL,
    external_id VARCHAR(120) NOT NULL,
    schema VARCHAR(32) NOT NULL DEFAULT 'Company',
    primary_name VARCHAR(500) NOT NULL,
    normalized_name VARCHAR(500) NOT NULL,
    aliases_json TEXT NOT NULL DEFAULT '[]',
    countries_json TEXT NOT NULL DEFAULT '[]',
    programs_json TEXT NOT NULL DEFAULT '[]',
    reg_numbers_json TEXT NOT NULL DEFAULT '[]',
    remarks TEXT NOT NULL DEFAULT '',
    synced_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT idx_watchlist_src_ext UNIQUE (source, external_id)
);

CREATE INDEX IF NOT EXISTS idx_watchlist_schema ON watchlist_entities (schema);
CREATE INDEX IF NOT EXISTS idx_watchlist_norm_name ON watchlist_entities (normalized_name);
CREATE INDEX IF NOT EXISTS idx_watchlist_synced_at ON watchlist_entities (synced_at);
