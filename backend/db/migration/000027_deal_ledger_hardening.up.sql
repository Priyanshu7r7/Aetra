-- 000027_deal_ledger_hardening.up.sql
-- Completes enterprise deal ledger columns, canonical TEXT diff storage, hardened trigger, and deal_audit_packs registry.

-- Drop triggers first so schema backfills on historical rows execute cleanly during migration.
DROP TRIGGER IF EXISTS trg_prevent_immutable_deal_activity_mutation ON deal_activities;
DROP TRIGGER IF EXISTS trg_deal_ledger_immutability ON deal_activities;

ALTER TABLE deal_activities ADD COLUMN IF NOT EXISTS status VARCHAR(20) NOT NULL DEFAULT 'ACTIVE';
ALTER TABLE deal_activities ADD COLUMN IF NOT EXISTS client_ip VARCHAR(64) NOT NULL DEFAULT '';
ALTER TABLE deal_activities ADD COLUMN IF NOT EXISTS retracted_at TIMESTAMPTZ;
ALTER TABLE deal_activities ADD COLUMN IF NOT EXISTS retraction_reason TEXT NOT NULL DEFAULT '';
ALTER TABLE deal_activities ADD COLUMN IF NOT EXISTS amendment_reason TEXT NOT NULL DEFAULT '';

-- Ensure event_hash holds 64-80 char hashes cleanly and diff_json stays byte-exact canonical TEXT (avoiding JSONB key reordering).
ALTER TABLE deal_activities ALTER COLUMN event_hash TYPE VARCHAR(80);
ALTER TABLE deal_activities ALTER COLUMN diff_json TYPE TEXT USING CASE WHEN diff_json IS NULL THEN '' ELSE diff_json::text END;
ALTER TABLE deal_activities ALTER COLUMN diff_json SET DEFAULT '';
UPDATE deal_activities SET diff_json = '' WHERE diff_json IS NULL;
ALTER TABLE deal_activities ALTER COLUMN diff_json SET NOT NULL;

-- Backfill seq_no / legacy seal hashes for any unsealed rows created prior to migration.
WITH unsealed AS (
    SELECT
        da.id,
        da.product_id,
        COALESCE(
            NULLIF(da.seq_no, 0),
            (SELECT COALESCE(MAX(d2.seq_no), 0) FROM deal_activities d2 WHERE d2.product_id = da.product_id)
            + ROW_NUMBER() OVER (PARTITION BY da.product_id ORDER BY COALESCE(da.created_at, da.occurred_at, NOW()) ASC, da.id ASC)
        ) AS next_seq,
        CASE
            WHEN UPPER(da.platform) IN ('SYSTEM', 'SYSTEM LOG', 'SYSTEM AUDIT') THEN 'SYSTEM_DIFF'
            ELSE COALESCE(NULLIF(da.event_class, ''), 'TRADE_COMMS')
        END AS inferred_class
    FROM deal_activities da
    WHERE COALESCE(da.seq_no, 0) = 0 OR COALESCE(da.event_hash, '') = ''
)
UPDATE deal_activities da
SET
    seq_no = u.next_seq,
    event_class = u.inferred_class,
    visibility = CASE WHEN u.inferred_class IN ('SYSTEM_DIFF', 'COMPLIANCE_AUDIT', 'MILESTONE', 'RETRACTION') THEN 'COMPLIANCE_LOCKED' ELSE 'TRADE_RECORD' END,
    prev_hash = CASE WHEN COALESCE(da.prev_hash, '') = '' THEN 'LEGACY_GENESIS' ELSE da.prev_hash END,
    event_hash = CASE
        WHEN COALESCE(da.event_hash, '') = '' THEN
            'LEGACY_' || SUBSTRING(encode(sha256(convert_to(da.id::text || '|' || da.product_id::text || '|' || u.next_seq::text || '|' || u.inferred_class || '|' || COALESCE(da.summary, ''), 'UTF8')), 'hex') FROM 1 FOR 56)
        ELSE da.event_hash
    END
FROM unsealed u
WHERE da.id = u.id;

-- Normalize unique composite index so seq_no >= 1 lookups always hit B-Tree
DROP INDEX IF EXISTS idx_deal_activities_product_seq;
CREATE UNIQUE INDEX IF NOT EXISTS idx_deal_activities_prod_seq ON deal_activities (product_id, seq_no);

-- Install hardened immutability trigger (supports soft-retraction & Archive Bin purge flag)
CREATE OR REPLACE FUNCTION enforce_deal_ledger_immutability()
RETURNS TRIGGER AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        IF COALESCE(current_setting('revoxim.allow_archive_purge', true), '') = 'on'
           OR COALESCE(current_setting('revoxim.allow_purge', true), '') = 'true' THEN
            RETURN OLD;
        END IF;
        IF NOT EXISTS (SELECT 1 FROM lead_products WHERE id = OLD.product_id AND deleted_at IS NULL) THEN
            RETURN OLD;
        END IF;
        IF OLD.event_class IN ('COMPLIANCE_AUDIT', 'SYSTEM_DIFF', 'MILESTONE', 'RETRACTION') THEN
            RAISE EXCEPTION 'immutable compliance ledger row (id=%, class=%) cannot be deleted', OLD.id, OLD.event_class;
        END IF;
        IF COALESCE(OLD.event_hash, '') <> '' THEN
            RAISE EXCEPTION 'hash-chained ledger row (id=%) cannot be hard-deleted; use retraction instead', OLD.id;
        END IF;
        RETURN OLD;
    END IF;

    IF TG_OP = 'UPDATE' THEN
        IF OLD.event_class IN ('COMPLIANCE_AUDIT', 'SYSTEM_DIFF', 'MILESTONE', 'RETRACTION') THEN
            RAISE EXCEPTION 'immutable compliance ledger row (id=%, class=%) cannot be modified', OLD.id, OLD.event_class;
        END IF;
        IF NEW.summary IS DISTINCT FROM OLD.summary
           OR NEW.diff_json IS DISTINCT FROM OLD.diff_json
           OR NEW.event_hash IS DISTINCT FROM OLD.event_hash
           OR NEW.prev_hash IS DISTINCT FROM OLD.prev_hash
           OR NEW.seq_no IS DISTINCT FROM OLD.seq_no
           OR NEW.recorded_at IS DISTINCT FROM OLD.recorded_at THEN
            RAISE EXCEPTION 'core immutable attributes of ledger row (id=%) cannot be modified; append an amendment', OLD.id;
        END IF;
        RETURN NEW;
    END IF;

    RETURN NULL;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_deal_ledger_immutability
BEFORE UPDATE OR DELETE ON deal_activities
FOR EACH ROW EXECUTE FUNCTION enforce_deal_ledger_immutability();

CREATE TABLE IF NOT EXISTS deal_audit_packs (
    id BIGSERIAL PRIMARY KEY,
    pack_uuid VARCHAR(64) NOT NULL UNIQUE,
    product_id BIGINT NOT NULL REFERENCES lead_products(id) ON DELETE CASCADE,
    firm_id BIGINT NOT NULL,
    mode VARCHAR(20) NOT NULL,
    exported_by_user_id BIGINT NOT NULL DEFAULT 0,
    exported_by_name VARCHAR(150) NOT NULL DEFAULT '',
    chain_head_seq BIGINT NOT NULL DEFAULT 0,
    chain_head_hash VARCHAR(80) NOT NULL DEFAULT '',
    included_count INTEGER NOT NULL DEFAULT 0,
    redacted_count INTEGER NOT NULL DEFAULT 0,
    pdf_sha256 VARCHAR(64) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_deal_audit_packs_prod ON deal_audit_packs (product_id, created_at DESC);
