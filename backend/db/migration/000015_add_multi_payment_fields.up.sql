ALTER TABLE lead_products ADD COLUMN IF NOT EXISTS collecting_bank_branch text DEFAULT '';
ALTER TABLE lead_products ADD COLUMN IF NOT EXISTS collecting_bank_address text DEFAULT '';
ALTER TABLE lead_products ADD COLUMN IF NOT EXISTS payment_tenor text DEFAULT '';
ALTER TABLE lead_products ADD COLUMN IF NOT EXISTS payment_reference text DEFAULT '';
ALTER TABLE lead_products ADD COLUMN IF NOT EXISTS payment_verified_at timestamptz;
ALTER TABLE lead_products ADD COLUMN IF NOT EXISTS payment_deposit_percent numeric(5,2) DEFAULT 100;
