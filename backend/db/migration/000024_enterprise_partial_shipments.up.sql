-- 000024_enterprise_partial_shipments.up.sql
-- Enterprise-Grade Partial Shipment Integrity, Immutable Sequencing & Indexing

-- 1. Add immutable sequencing columns to shipments
ALTER TABLE shipments ADD COLUMN IF NOT EXISTS shipment_seq INTEGER;
ALTER TABLE shipments ADD COLUMN IF NOT EXISTS shipment_code VARCHAR(8);

-- 2. Backfill existing shipments per product_id ordered by id ASC
WITH numbered AS (
    SELECT 
        id, 
        ROW_NUMBER() OVER (PARTITION BY product_id ORDER BY id ASC) as seq
    FROM shipments
)
UPDATE shipments s
SET 
    shipment_seq = n.seq,
    shipment_code = CASE 
        WHEN n.seq <= 26 THEN CHR(64 + n.seq::int)
        ELSE CONCAT(CHR(64 + ((n.seq - 1) / 26)::int), CHR(64 + (((n.seq - 1) % 26) + 1)::int))
    END
FROM numbered n
WHERE s.id = n.id;

-- 3. Set default and NOT NULL constraints after backfill
ALTER TABLE shipments ALTER COLUMN shipment_seq SET DEFAULT 1;
ALTER TABLE shipments ALTER COLUMN shipment_seq SET NOT NULL;
ALTER TABLE shipments ALTER COLUMN shipment_code SET DEFAULT 'A';
ALTER TABLE shipments ALTER COLUMN shipment_code SET NOT NULL;

-- 4. Unique constraint per (product_id, shipment_seq) for product-bound shipments
CREATE UNIQUE INDEX IF NOT EXISTS idx_shipments_product_seq 
    ON shipments (product_id, shipment_seq) 
    WHERE product_id IS NOT NULL;

-- 5. High-performance composite lookup index for generated documents by shipment
CREATE INDEX IF NOT EXISTS idx_gen_docs_shipment_lookup 
    ON generated_documents (product_id, doc_type, shipment_id, status);

-- 6. Foreign key index on shipment_line_items for fast shipment loading
CREATE INDEX IF NOT EXISTS idx_shipment_line_items_shipment_id 
    ON shipment_line_items (shipment_id);
