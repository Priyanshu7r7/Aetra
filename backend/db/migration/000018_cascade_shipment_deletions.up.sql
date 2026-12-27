-- 000018_cascade_shipment_deletions.up.sql
-- Ensure cascade deletion of shipment line items and containers when parent shipment is deleted

ALTER TABLE shipment_line_items DROP CONSTRAINT IF EXISTS fk_shipments_line_items;
ALTER TABLE shipment_line_items ADD CONSTRAINT fk_shipments_line_items 
    FOREIGN KEY (shipment_id) REFERENCES shipments(id) ON DELETE CASCADE;

ALTER TABLE shipment_containers DROP CONSTRAINT IF EXISTS fk_shipments_containers;
ALTER TABLE shipment_containers ADD CONSTRAINT fk_shipments_containers 
    FOREIGN KEY (shipment_id) REFERENCES shipments(id) ON DELETE CASCADE;
