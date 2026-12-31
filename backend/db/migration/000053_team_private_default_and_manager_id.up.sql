-- Fix #1: Secure-by-default team_private for new firms (existing firms keep their chosen mode).
ALTER TABLE firm_profiles
  ALTER COLUMN deal_visibility_mode SET DEFAULT 'team_private';

-- Fix #2: Explicit reassignable reporting line decoupled from immutable created_by_id audit field.
ALTER TABLE users
  ADD COLUMN IF NOT EXISTS manager_id bigint REFERENCES users(id) ON DELETE SET NULL;

DO $$ BEGIN
  ALTER TABLE users
    ADD CONSTRAINT chk_users_manager_not_self
    CHECK (manager_id IS NULL OR manager_id <> id);
EXCEPTION
  WHEN duplicate_object THEN NULL;
END $$;

CREATE INDEX IF NOT EXISTS idx_users_firm_manager
  ON users (firm_id, manager_id)
  WHERE deleted_at IS NULL;

-- Idempotent backfill: copy created_by_id -> manager_id strictly for active same-firm manager/owner relationships.
UPDATE users u
SET manager_id = u.created_by_id
FROM users creator
WHERE u.manager_id IS NULL
  AND u.created_by_id IS NOT NULL
  AND u.created_by_id <> u.id
  AND u.deleted_at IS NULL
  AND creator.id = u.created_by_id
  AND creator.deleted_at IS NULL
  AND LOWER(u.role) IN ('employee', 'manager')
  AND LOWER(creator.role) IN ('manager', 'firm_owner')
  AND (
    (LOWER(creator.role) = 'firm_owner' AND creator.id = u.firm_id)
    OR (LOWER(creator.role) = 'manager' AND creator.firm_id = u.firm_id)
  );
