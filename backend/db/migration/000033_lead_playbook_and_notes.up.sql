CREATE TABLE IF NOT EXISTS lead_note_entries (
    id BIGSERIAL PRIMARY KEY,
    lead_id BIGINT NOT NULL REFERENCES leads(id) ON DELETE CASCADE,
    firm_id BIGINT NOT NULL DEFAULT 0,
    author_user_id BIGINT NOT NULL DEFAULT 0,
    author_name VARCHAR(150) NOT NULL DEFAULT '',
    author_role VARCHAR(64) NOT NULL DEFAULT '',
    category VARCHAR(32) NOT NULL DEFAULT 'GENERAL',
    body TEXT NOT NULL,
    is_pinned BOOLEAN NOT NULL DEFAULT FALSE,
    version INTEGER NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMPTZ NULL
);

CREATE INDEX IF NOT EXISTS idx_lead_note_entries_lookup
    ON lead_note_entries (lead_id, is_pinned DESC, created_at DESC)
    WHERE deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_lead_note_entries_firm
    ON lead_note_entries (firm_id)
    WHERE deleted_at IS NULL;

-- Preserve any non-empty legacy lead_notes text cleanly as a pinned note
INSERT INTO lead_note_entries (lead_id, firm_id, author_user_id, author_name, author_role, category, body, is_pinned, version, created_at, updated_at)
SELECT
    l.id,
    l.firm_id,
    l.user_id,
    'Team Note',
    'legacy_import',
    'GENERAL',
    TRIM(l.lead_notes),
    TRUE,
    1,
    COALESCE(l.updated_at, NOW()),
    COALESCE(l.updated_at, NOW())
FROM leads l
WHERE l.deleted_at IS NULL
  AND TRIM(COALESCE(l.lead_notes, '')) <> ''
  AND NOT EXISTS (
      SELECT 1 FROM lead_note_entries e WHERE e.lead_id = l.id AND e.deleted_at IS NULL
  );
