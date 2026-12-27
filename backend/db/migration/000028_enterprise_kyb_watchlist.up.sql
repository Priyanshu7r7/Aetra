-- 000028_enterprise_kyb_watchlist.up.sql
-- Adds fail-closed engine mode & error diagnostics to sanctions logs, KYB metadata to leads, and lead_kyb_documents vault.

ALTER TABLE sanctions_screening_logs
    ADD COLUMN IF NOT EXISTS engine_mode VARCHAR(32) NOT NULL DEFAULT 'LIVE_OPENSANCTIONS',
    ADD COLUMN IF NOT EXISTS error_message TEXT NOT NULL DEFAULT '';

ALTER TABLE leads
    ADD COLUMN IF NOT EXISTS kyb_tier VARCHAR(20) NOT NULL DEFAULT 'STANDARD',
    ADD COLUMN IF NOT EXISTS email_mx_status VARCHAR(24) NOT NULL DEFAULT 'UNCHECKED',
    ADD COLUMN IF NOT EXISTS kyb_checked_at TIMESTAMPTZ;

CREATE TABLE IF NOT EXISTS lead_kyb_documents (
    id BIGSERIAL PRIMARY KEY,
    public_id VARCHAR(32) NOT NULL UNIQUE,
    lead_id BIGINT NOT NULL REFERENCES leads(id) ON DELETE CASCADE,
    firm_id BIGINT NOT NULL DEFAULT 0,
    doc_type VARCHAR(40) NOT NULL,
    file_name VARCHAR(255) NOT NULL,
    file_path VARCHAR(500) NOT NULL,
    is_verified BOOLEAN NOT NULL DEFAULT FALSE,
    verified_by_user_id BIGINT,
    verified_by_name VARCHAR(150) NOT NULL DEFAULT '',
    verified_at TIMESTAMPTZ,
    expires_at TIMESTAMPTZ,
    notes TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_lead_kyb_docs_lead_type ON lead_kyb_documents (lead_id, doc_type, deleted_at);
CREATE INDEX IF NOT EXISTS idx_lead_kyb_docs_firm ON lead_kyb_documents (firm_id);
