-- 000026_enterprise_deal_ledger.down.sql
-- Reverses migration 000026 cleanly.

DROP TABLE IF EXISTS deal_audit_packs;
DROP TABLE IF EXISTS deal_commitments;
DROP TABLE IF EXISTS deal_note_entries;

DROP TRIGGER IF EXISTS trg_deal_ledger_immutability ON deal_activities;
DROP FUNCTION IF EXISTS enforce_deal_ledger_immutability();

DROP INDEX IF EXISTS idx_deal_activities_prod_class_rec;
DROP INDEX IF EXISTS idx_deal_activities_prod_seq;

ALTER TABLE deal_activities DROP COLUMN IF EXISTS event_hash;
ALTER TABLE deal_activities DROP COLUMN IF EXISTS prev_hash;
ALTER TABLE deal_activities DROP COLUMN IF EXISTS retraction_reason;
ALTER TABLE deal_activities DROP COLUMN IF EXISTS retracted_at;
ALTER TABLE deal_activities DROP COLUMN IF EXISTS amended_from_id;
ALTER TABLE deal_activities DROP COLUMN IF EXISTS is_backdated;
ALTER TABLE deal_activities DROP COLUMN IF EXISTS recorded_at;
ALTER TABLE deal_activities DROP COLUMN IF EXISTS evidence_sha256;
ALTER TABLE deal_activities DROP COLUMN IF EXISTS evidence_file_name;
ALTER TABLE deal_activities DROP COLUMN IF EXISTS evidence_file_path;
ALTER TABLE deal_activities DROP COLUMN IF EXISTS diff_json;
ALTER TABLE deal_activities DROP COLUMN IF EXISTS linked_entity_id;
ALTER TABLE deal_activities DROP COLUMN IF EXISTS linked_entity_type;
ALTER TABLE deal_activities DROP COLUMN IF EXISTS counterparty_contact;
ALTER TABLE deal_activities DROP COLUMN IF EXISTS outcome;
ALTER TABLE deal_activities DROP COLUMN IF EXISTS direction;
ALTER TABLE deal_activities DROP COLUMN IF EXISTS client_ip;
ALTER TABLE deal_activities DROP COLUMN IF EXISTS actor_role;
ALTER TABLE deal_activities DROP COLUMN IF EXISTS actor_name;
ALTER TABLE deal_activities DROP COLUMN IF EXISTS actor_user_id;
ALTER TABLE deal_activities DROP COLUMN IF EXISTS source_engine;
ALTER TABLE deal_activities DROP COLUMN IF EXISTS status;
ALTER TABLE deal_activities DROP COLUMN IF EXISTS visibility;
ALTER TABLE deal_activities DROP COLUMN IF EXISTS event_class;
ALTER TABLE deal_activities DROP COLUMN IF EXISTS seq_no;
