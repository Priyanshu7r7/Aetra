DROP INDEX IF EXISTS idx_lead_products_lead_deal_number;
ALTER TABLE lead_products
    ALTER COLUMN deal_number DROP NOT NULL,
    ALTER COLUMN public_id DROP NOT NULL;
ALTER TABLE leads ALTER COLUMN public_id DROP NOT NULL;
ALTER TABLE leads DROP COLUMN IF EXISTS last_deal_number;
