-- 000028_enterprise_kyb_watchlist.down.sql
DROP TABLE IF EXISTS lead_kyb_documents;

ALTER TABLE leads
    DROP COLUMN IF EXISTS kyb_checked_at,
    DROP COLUMN IF EXISTS email_mx_status,
    DROP COLUMN IF EXISTS kyb_tier;

ALTER TABLE sanctions_screening_logs
    DROP COLUMN IF EXISTS error_message,
    DROP COLUMN IF EXISTS engine_mode;
