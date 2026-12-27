-- 000025_zero_ai_compliance_ssot.up.sql
-- Adds exemption flags, buyer-added custom document slots, advisory dismissals, NTM review status, and WTO ePing cache.

ALTER TABLE lead_products ADD COLUMN IF NOT EXISTS is_sample BOOLEAN DEFAULT FALSE;
ALTER TABLE lead_products ADD COLUMN IF NOT EXISTS has_wood_packaging BOOLEAN;
ALTER TABLE lead_products ADD COLUMN IF NOT EXISTS custom_doc_slots JSONB DEFAULT '[]'::jsonb;
ALTER TABLE lead_products ADD COLUMN IF NOT EXISTS dismissed_advisories JSONB DEFAULT '[]'::jsonb;

ALTER TABLE product_archetypes ADD COLUMN IF NOT EXISTS review_status VARCHAR(24) DEFAULT 'approved';
ALTER TABLE product_archetypes ADD COLUMN IF NOT EXISTS source_authority VARCHAR(120) DEFAULT '';
CREATE INDEX IF NOT EXISTS idx_product_archetypes_review_status ON product_archetypes (destination_country, hs_code_prefix, review_status);

CREATE TABLE IF NOT EXISTS wto_eping_caches (
    id SERIAL PRIMARY KEY,
    country_iso VARCHAR(8) NOT NULL,
    hs_prefix VARCHAR(12) NOT NULL,
    payload_json JSONB,
    fetched_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ DEFAULT NOW(),
    updated_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_wto_country_hs ON wto_eping_caches (country_iso, hs_prefix);
CREATE INDEX IF NOT EXISTS idx_wto_eping_fetched_at ON wto_eping_caches (fetched_at);
