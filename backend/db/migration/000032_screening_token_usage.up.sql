ALTER TABLE sanctions_screening_logs
    ADD COLUMN IF NOT EXISTS tokens_used INT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS billing_tier VARCHAR(24) NOT NULL DEFAULT 'INCLUDED';

ALTER TABLE firm_profiles
    ADD COLUMN IF NOT EXISTS screening_tokens_balance INT NOT NULL DEFAULT 100;

UPDATE sanctions_screening_logs
SET billing_tier = 'SYSTEM_MONITOR', tokens_used = 0
WHERE trigger_event IN ('CRON_RESCAN', 'CRON_ELEVATED');
