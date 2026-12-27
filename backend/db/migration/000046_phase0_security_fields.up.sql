-- Phase 0: Security attribution columns for uploaded documents & bank-detail change safety.
ALTER TABLE public.product_documents
    ADD COLUMN IF NOT EXISTS uploaded_by_user_id bigint REFERENCES public.users(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS verified_by_user_id bigint REFERENCES public.users(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS file_sha256 character(64) NOT NULL DEFAULT '';

ALTER TABLE public.firm_profiles
    ADD COLUMN IF NOT EXISTS prev_bank_snapshot_json jsonb NOT NULL DEFAULT '{}'::jsonb,
    ADD COLUMN IF NOT EXISTS bank_changed_unacked boolean NOT NULL DEFAULT false;

-- Ensure existing owners/individuals have a firm_profiles row so token balance checks never bypass.
INSERT INTO public.firm_profiles (user_id, screening_tokens_balance, sector_licenses, deal_visibility_mode, hide_costs_from_employees, prev_bank_snapshot_json, bank_changed_unacked, created_at, updated_at)
SELECT u.id, 100, '{}'::jsonb, 'open', false, '{}'::jsonb, false, NOW(), NOW()
FROM public.users u
WHERE u.deleted_at IS NULL
  AND LOWER(u.role) IN ('firm_owner', 'individual')
  AND NOT EXISTS (SELECT 1 FROM public.firm_profiles fp WHERE fp.user_id = u.id)
ON CONFLICT (user_id) DO NOTHING;
