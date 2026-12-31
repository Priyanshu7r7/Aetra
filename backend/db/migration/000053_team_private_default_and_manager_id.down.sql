DROP INDEX IF EXISTS idx_users_firm_manager;
ALTER TABLE users DROP CONSTRAINT IF EXISTS chk_users_manager_not_self;
ALTER TABLE users DROP COLUMN IF EXISTS manager_id;
ALTER TABLE firm_profiles
  ALTER COLUMN deal_visibility_mode SET DEFAULT 'open';
