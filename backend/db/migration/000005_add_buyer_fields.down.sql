ALTER TABLE lead_products DROP CONSTRAINT IF EXISTS fk_lead_products_buyer;
ALTER TABLE lead_products DROP COLUMN IF EXISTS acknowledged_by_buyer_id;
ALTER TABLE lead_products DROP COLUMN IF EXISTS buyer_acknowledged_at;

ALTER TABLE users DROP COLUMN IF EXISTS country;
ALTER TABLE users DROP COLUMN IF EXISTS company_name;
