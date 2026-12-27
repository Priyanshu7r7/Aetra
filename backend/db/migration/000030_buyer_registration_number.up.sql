-- 000030_buyer_registration_number.up.sql
-- Adds registration_number (Trade License / CR No / Company Reg No) for number-first buyer verification.

ALTER TABLE leads
    ADD COLUMN IF NOT EXISTS registration_number VARCHAR(120) NOT NULL DEFAULT '';
