DROP TABLE IF EXISTS public.approval_events;
DROP TABLE IF EXISTS public.approval_requests;

ALTER TABLE public.generated_documents
    DROP COLUMN IF EXISTS approval_status,
    DROP COLUMN IF EXISTS last_edited_by_user_id,
    DROP COLUMN IF EXISTS created_by_user_id;

ALTER TABLE public.users
    DROP COLUMN IF EXISTS ooo_until,
    DROP COLUMN IF EXISTS delegate_user_id,
    DROP COLUMN IF EXISTS permissions_json,
    DROP COLUMN IF EXISTS desk;

ALTER TABLE public.firm_profiles
    DROP COLUMN IF EXISTS pending_bank_snapshot_json,
    DROP COLUMN IF EXISTS require_bank_change_approval,
    DROP COLUMN IF EXISTS approval_sla_hours,
    DROP COLUMN IF EXISTS governance_mode;
