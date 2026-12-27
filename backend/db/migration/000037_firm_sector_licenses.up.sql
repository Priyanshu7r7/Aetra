ALTER TABLE firm_profiles
ADD COLUMN IF NOT EXISTS sector_licenses JSONB NOT NULL DEFAULT '{}'::jsonb;
