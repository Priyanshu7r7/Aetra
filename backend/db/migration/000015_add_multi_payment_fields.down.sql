ALTER TABLE lead_products DROP COLUMN IF EXISTS collecting_bank_branch;
ALTER TABLE lead_products DROP COLUMN IF EXISTS collecting_bank_address;
ALTER TABLE lead_products DROP COLUMN IF EXISTS payment_tenor;
ALTER TABLE lead_products DROP COLUMN IF EXISTS payment_reference;
ALTER TABLE lead_products DROP COLUMN IF EXISTS payment_verified_at;
ALTER TABLE lead_products DROP COLUMN IF EXISTS payment_deposit_percent;
