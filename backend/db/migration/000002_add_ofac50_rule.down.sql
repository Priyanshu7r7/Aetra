-- 000002_add_ofac50_rule.down.sql

ALTER TABLE public.sanctions_screening_logs
    DROP COLUMN ofac50_status,
    DROP COLUMN ofac50_owner_name,
    DROP COLUMN ofac50_ownership_pct,
    DROP COLUMN ofac50_traversal_depth;

DROP TABLE IF EXISTS public.ownership_traversal_logs;
