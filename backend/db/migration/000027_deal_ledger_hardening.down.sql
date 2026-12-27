-- 000027_deal_ledger_hardening.down.sql
DROP TABLE IF EXISTS deal_audit_packs;
DROP TRIGGER IF EXISTS trg_deal_ledger_immutability ON deal_activities;
DROP FUNCTION IF EXISTS enforce_deal_ledger_immutability();

ALTER TABLE deal_activities DROP COLUMN IF EXISTS retraction_reason;
ALTER TABLE deal_activities DROP COLUMN IF EXISTS retracted_at;
ALTER TABLE deal_activities DROP COLUMN IF EXISTS client_ip;
ALTER TABLE deal_activities DROP COLUMN IF EXISTS status;
