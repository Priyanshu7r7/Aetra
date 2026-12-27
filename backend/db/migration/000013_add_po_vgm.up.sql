ALTER TABLE lead_products ADD COLUMN IF NOT EXISTS purchase_order_ref VARCHAR(200);
ALTER TABLE lead_products ADD COLUMN IF NOT EXISTS vgm_method VARCHAR(100) DEFAULT 'Method 2 — Calculation';
