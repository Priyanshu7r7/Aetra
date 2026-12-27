ALTER TABLE lead_products DROP COLUMN IF EXISTS balance_payment_reference;
ALTER TABLE lead_products DROP COLUMN IF EXISTS balance_payment_verified_at;
ALTER TABLE lead_products DROP COLUMN IF EXISTS balance_payment_confirmed;
ALTER TABLE lead_products DROP COLUMN IF EXISTS telex_release_authorized;
