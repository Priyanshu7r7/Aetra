ALTER TABLE sanctions_screening_logs
    DROP COLUMN IF EXISTS billing_tier,
    DROP COLUMN IF EXISTS tokens_used;

ALTER TABLE firm_profiles
    DROP COLUMN IF EXISTS screening_tokens_balance;
