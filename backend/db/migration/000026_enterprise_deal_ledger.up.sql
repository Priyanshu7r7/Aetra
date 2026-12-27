-- 000026_enterprise_deal_ledger.up.sql
-- Enterprise Deal Ledger, Structured Multi-Author Notes, Closed-Loop Commitments & Audit Pack Verification.

-- 1. Enrich deal_activities into an append-only, actor-attributed, hash-chained Deal Ledger
ALTER TABLE deal_activities ADD COLUMN IF NOT EXISTS seq_no BIGINT;
ALTER TABLE deal_activities ADD COLUMN IF NOT EXISTS event_class VARCHAR(32) NOT NULL DEFAULT 'TRADE_COMMS';
ALTER TABLE deal_activities ADD COLUMN IF NOT EXISTS visibility VARCHAR(24) NOT NULL DEFAULT 'TRADE_RECORD';
ALTER TABLE deal_activities ADD COLUMN IF NOT EXISTS status VARCHAR(20) NOT NULL DEFAULT 'ACTIVE';
ALTER TABLE deal_activities ADD COLUMN IF NOT EXISTS source_engine VARCHAR(32) NOT NULL DEFAULT 'USER_UI';
ALTER TABLE deal_activities ADD COLUMN IF NOT EXISTS actor_user_id BIGINT NOT NULL DEFAULT 0;
ALTER TABLE deal_activities ADD COLUMN IF NOT EXISTS actor_name VARCHAR(150) NOT NULL DEFAULT '';
ALTER TABLE deal_activities ADD COLUMN IF NOT EXISTS actor_role VARCHAR(64) NOT NULL DEFAULT '';
ALTER TABLE deal_activities ADD COLUMN IF NOT EXISTS client_ip VARCHAR(64) NOT NULL DEFAULT '';
ALTER TABLE deal_activities ADD COLUMN IF NOT EXISTS direction VARCHAR(16) NOT NULL DEFAULT 'OUTBOUND';
ALTER TABLE deal_activities ADD COLUMN IF NOT EXISTS outcome VARCHAR(32) NOT NULL DEFAULT 'INFO';
ALTER TABLE deal_activities ADD COLUMN IF NOT EXISTS counterparty_contact VARCHAR(150) NOT NULL DEFAULT '';
ALTER TABLE deal_activities ADD COLUMN IF NOT EXISTS linked_entity_type VARCHAR(32) NOT NULL DEFAULT '';
ALTER TABLE deal_activities ADD COLUMN IF NOT EXISTS linked_entity_id BIGINT;
ALTER TABLE deal_activities ADD COLUMN IF NOT EXISTS diff_json TEXT NOT NULL DEFAULT '';
ALTER TABLE deal_activities ADD COLUMN IF NOT EXISTS evidence_file_path TEXT NOT NULL DEFAULT '';
ALTER TABLE deal_activities ADD COLUMN IF NOT EXISTS evidence_file_name VARCHAR(255) NOT NULL DEFAULT '';
ALTER TABLE deal_activities ADD COLUMN IF NOT EXISTS evidence_sha256 VARCHAR(64) NOT NULL DEFAULT '';
ALTER TABLE deal_activities ADD COLUMN IF NOT EXISTS recorded_at TIMESTAMPTZ NOT NULL DEFAULT NOW();
ALTER TABLE deal_activities ADD COLUMN IF NOT EXISTS is_backdated BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE deal_activities ADD COLUMN IF NOT EXISTS amended_from_id BIGINT;
ALTER TABLE deal_activities ADD COLUMN IF NOT EXISTS retracted_at TIMESTAMPTZ;
ALTER TABLE deal_activities ADD COLUMN IF NOT EXISTS retraction_reason TEXT NOT NULL DEFAULT '';
ALTER TABLE deal_activities ADD COLUMN IF NOT EXISTS prev_hash VARCHAR(64) NOT NULL DEFAULT '';
ALTER TABLE deal_activities ADD COLUMN IF NOT EXISTS event_hash VARCHAR(80) NOT NULL DEFAULT '';

-- 2. Deterministically backfill legacy rows (gapless per-product seq_no + event_class + legacy baseline seal)
WITH ranked AS (
    SELECT
        id,
        product_id,
        ROW_NUMBER() OVER (
            PARTITION BY product_id
            ORDER BY COALESCE(created_at, occurred_at, NOW()) ASC, id ASC
        ) AS rn,
        CASE
            WHEN UPPER(platform) IN ('SYSTEM', 'SYSTEM LOG', 'SYSTEM AUDIT') THEN 'SYSTEM_DIFF'
            ELSE 'TRADE_COMMS'
        END AS inferred_class,
        CASE
            WHEN UPPER(platform) IN ('SYSTEM', 'SYSTEM LOG', 'SYSTEM AUDIT') THEN 'COMPLIANCE_LOCKED'
            ELSE 'TRADE_RECORD'
        END AS inferred_vis,
        CASE
            WHEN UPPER(platform) IN ('SYSTEM', 'SYSTEM LOG', 'SYSTEM AUDIT') THEN 'PRODUCT_ENGINE'
            ELSE 'USER_UI'
        END AS inferred_source,
        COALESCE(created_at, occurred_at, NOW()) AS inferred_recorded_at
    FROM deal_activities
)
UPDATE deal_activities da
SET
    seq_no = COALESCE(da.seq_no, r.rn),
    event_class = r.inferred_class,
    visibility = r.inferred_vis,
    source_engine = r.inferred_source,
    recorded_at = r.inferred_recorded_at,
    prev_hash = CASE WHEN COALESCE(da.prev_hash, '') = '' THEN 'LEGACY_GENESIS' ELSE da.prev_hash END,
    event_hash = CASE
        WHEN COALESCE(da.event_hash, '') = '' THEN
            'LEGACY_' || SUBSTRING(encode(sha256(convert_to(da.id::text || '|' || da.product_id::text || '|' || r.rn::text || '|' || r.inferred_class || '|' || COALESCE(da.summary, ''), 'UTF8')), 'hex') FROM 1 FOR 56)
        ELSE da.event_hash
    END
FROM ranked r
WHERE da.id = r.id;

ALTER TABLE deal_activities ALTER COLUMN seq_no SET NOT NULL;

CREATE UNIQUE INDEX IF NOT EXISTS idx_deal_activities_prod_seq ON deal_activities (product_id, seq_no);
CREATE INDEX IF NOT EXISTS idx_deal_activities_prod_class_rec ON deal_activities (product_id, event_class, recorded_at DESC);

-- 3. Postgres Trigger enforcing immutability for compliance/system/milestone/retraction ledger rows
-- Archive Bin permanent purges explicitly set: SET LOCAL revoxim.allow_archive_purge = 'on'
CREATE OR REPLACE FUNCTION enforce_deal_ledger_immutability()
RETURNS TRIGGER AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        IF current_setting('revoxim.allow_archive_purge', true) = 'on' THEN
            RETURN OLD;
        END IF;
        IF OLD.event_class IN ('COMPLIANCE_AUDIT', 'SYSTEM_DIFF', 'MILESTONE', 'RETRACTION') THEN
            RAISE EXCEPTION 'immutable compliance ledger row (id=%, class=%) cannot be deleted', OLD.id, OLD.event_class;
        END IF;
        -- Even TRADE_COMMS cannot be hard-deleted once hash-chained unless Archive Bin purge
        IF COALESCE(OLD.event_hash, '') <> '' THEN
            RAISE EXCEPTION 'hash-chained ledger row (id=%) cannot be hard-deleted; use retraction instead', OLD.id;
        END IF;
        RETURN OLD;
    END IF;

    IF TG_OP = 'UPDATE' THEN
        IF OLD.event_class IN ('COMPLIANCE_AUDIT', 'SYSTEM_DIFF', 'MILESTONE', 'RETRACTION') THEN
            RAISE EXCEPTION 'immutable compliance ledger row (id=%, class=%) cannot be modified', OLD.id, OLD.event_class;
        END IF;
        -- TRADE_COMMS may only transition status ('ACTIVE' -> 'AMENDED' / 'RETRACTED') without mutating historical summary/hashes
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

DROP TRIGGER IF EXISTS trg_deal_ledger_immutability ON deal_activities;
CREATE TRIGGER trg_deal_ledger_immutability
BEFORE UPDATE OR DELETE ON deal_activities
FOR EACH ROW EXECUTE FUNCTION enforce_deal_ledger_immutability();

-- 4. Multi-author, categorized Team Notes table (replaces single overwritable lead_products.deal_notes)
CREATE TABLE IF NOT EXISTS deal_note_entries (
    id BIGSERIAL PRIMARY KEY,
    product_id BIGINT NOT NULL REFERENCES lead_products(id) ON DELETE CASCADE,
    firm_id BIGINT NOT NULL,
    author_user_id BIGINT NOT NULL DEFAULT 0,
    author_name VARCHAR(150) NOT NULL DEFAULT '',
    author_role VARCHAR(64) NOT NULL DEFAULT '',
    category VARCHAR(32) NOT NULL DEFAULT 'GENERAL',
    body TEXT NOT NULL,
    is_pinned BOOLEAN NOT NULL DEFAULT FALSE,
    visibility VARCHAR(24) NOT NULL DEFAULT 'TEAM_INTERNAL',
    version INTEGER NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_deal_note_entries_prod ON deal_note_entries (product_id, deleted_at, is_pinned DESC, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_deal_note_entries_firm ON deal_note_entries (firm_id);

-- Migrate non-empty legacy lead_products.deal_notes once without duplicates
INSERT INTO deal_note_entries (product_id, firm_id, author_user_id, author_name, author_role, category, body, is_pinned, visibility, version, created_at, updated_at)
SELECT
    lp.id,
    l.firm_id,
    l.user_id,
    'Migrated Deal Note',
    'firm_owner',
    'GENERAL',
    BTRIM(lp.deal_notes),
    TRUE,
    'TEAM_INTERNAL',
    1,
    COALESCE(lp.updated_at, lp.created_at, NOW()),
    COALESCE(lp.updated_at, lp.created_at, NOW())
FROM lead_products lp
JOIN leads l ON l.id = lp.lead_id
WHERE BTRIM(COALESCE(lp.deal_notes, '')) <> ''
  AND NOT EXISTS (
      SELECT 1 FROM deal_note_entries dne WHERE dne.product_id = lp.id AND dne.deleted_at IS NULL
  );

-- 5. Closed-loop Trade Commitments / Follow-Ups table
CREATE TABLE IF NOT EXISTS deal_commitments (
    id BIGSERIAL PRIMARY KEY,
    product_id BIGINT NOT NULL REFERENCES lead_products(id) ON DELETE CASCADE,
    firm_id BIGINT NOT NULL,
    activity_id BIGINT REFERENCES deal_activities(id) ON DELETE SET NULL,
    title VARCHAR(255) NOT NULL,
    due_at TIMESTAMPTZ NOT NULL,
    status VARCHAR(24) NOT NULL DEFAULT 'OPEN',
    assigned_to_user_id BIGINT NOT NULL DEFAULT 0,
    assigned_to_name VARCHAR(150) NOT NULL DEFAULT '',
    created_by_user_id BIGINT NOT NULL DEFAULT 0,
    created_by_name VARCHAR(150) NOT NULL DEFAULT '',
    completed_at TIMESTAMPTZ,
    completed_by_name VARCHAR(150) NOT NULL DEFAULT '',
    version INTEGER NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_deal_commitments_prod_status ON deal_commitments (product_id, status, due_at ASC);
CREATE INDEX IF NOT EXISTS idx_deal_commitments_firm_due ON deal_commitments (firm_id, status, due_at ASC);

-- Backfill any existing activities that already had next_action/follow_up_date
INSERT INTO deal_commitments (product_id, firm_id, activity_id, title, due_at, status, created_by_name, created_at, updated_at)
SELECT
    da.product_id,
    l.firm_id,
    da.id,
    LEFT(BTRIM(da.next_action), 255),
    COALESCE(da.follow_up_date, COALESCE(da.occurred_at, da.created_at, NOW()) + INTERVAL '3 days'),
    'OPEN',
    COALESCE(NULLIF(da.actor_name, ''), 'Team Member'),
    COALESCE(da.created_at, NOW()),
    COALESCE(da.created_at, NOW())
FROM deal_activities da
JOIN lead_products lp ON lp.id = da.product_id
JOIN leads l ON l.id = lp.lead_id
WHERE BTRIM(COALESCE(da.next_action, '')) <> ''
  AND NOT EXISTS (
      SELECT 1 FROM deal_commitments dc WHERE dc.activity_id = da.id
  );

-- 6. Deal Audit Pack Verification Registry (Dual-Mode PDF SHA-256 Registry)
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
