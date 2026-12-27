-- 000025_zero_ai_compliance_ssot.down.sql

DROP TABLE IF EXISTS wto_eping_caches;
DROP INDEX IF EXISTS idx_product_archetypes_review_status;
ALTER TABLE product_archetypes DROP COLUMN IF EXISTS source_authority;
ALTER TABLE product_archetypes DROP COLUMN IF EXISTS review_status;

ALTER TABLE lead_products DROP COLUMN IF EXISTS dismissed_advisories;
ALTER TABLE lead_products DROP COLUMN IF EXISTS custom_doc_slots;
ALTER TABLE lead_products DROP COLUMN IF EXISTS has_wood_packaging;
ALTER TABLE lead_products DROP COLUMN IF EXISTS is_sample;
