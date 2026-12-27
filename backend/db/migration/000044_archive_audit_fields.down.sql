ALTER TABLE public.leads
    DROP COLUMN IF EXISTS delete_reason,
    DROP COLUMN IF EXISTS deleted_by_name,
    DROP COLUMN IF EXISTS deleted_by_user_id;

ALTER TABLE public.lead_products
    DROP COLUMN IF EXISTS delete_reason,
    DROP COLUMN IF EXISTS deleted_by_name,
    DROP COLUMN IF EXISTS deleted_by_user_id;
