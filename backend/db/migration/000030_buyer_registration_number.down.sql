-- 000030_buyer_registration_number.down.sql
ALTER TABLE leads DROP COLUMN IF EXISTS registration_number;
