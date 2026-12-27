-- Add Split TT (Partial Advance + Balance Against B/L Copy) tracking fields
ALTER TABLE lead_products ADD COLUMN IF NOT EXISTS balance_payment_reference text DEFAULT '';
ALTER TABLE lead_products ADD COLUMN IF NOT EXISTS balance_payment_verified_at timestamptz;
ALTER TABLE lead_products ADD COLUMN IF NOT EXISTS balance_payment_confirmed boolean DEFAULT false;
ALTER TABLE lead_products ADD COLUMN IF NOT EXISTS telex_release_authorized boolean DEFAULT false;
