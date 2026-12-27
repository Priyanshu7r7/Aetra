-- 000024_enterprise_partial_shipments.down.sql
-- Rollback for Enterprise-Grade Partial Shipment Sequencing & Indexing

DROP INDEX IF EXISTS idx_shipment_line_items_shipment_id;
DROP INDEX IF EXISTS idx_gen_docs_shipment_lookup;
DROP INDEX IF EXISTS idx_shipments_product_seq;

ALTER TABLE shipments DROP COLUMN IF EXISTS shipment_code;
ALTER TABLE shipments DROP COLUMN IF EXISTS shipment_seq;
