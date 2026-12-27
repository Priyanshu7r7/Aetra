ALTER TABLE public.firm_profiles
    DROP COLUMN IF EXISTS bank_changed_unacked,
    DROP COLUMN IF EXISTS prev_bank_snapshot_json;

ALTER TABLE public.product_documents
    DROP COLUMN IF EXISTS file_sha256,
    DROP COLUMN IF EXISTS verified_by_user_id,
    DROP COLUMN IF EXISTS uploaded_by_user_id;
