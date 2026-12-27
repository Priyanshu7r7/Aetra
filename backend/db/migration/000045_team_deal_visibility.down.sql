DROP INDEX IF EXISTS public.idx_lead_products_lead_owner;
DROP INDEX IF EXISTS public.idx_leads_firm_user;
DROP INDEX IF EXISTS public.idx_users_firm_created_by;

ALTER TABLE public.lead_products
    DROP COLUMN IF EXISTS owner_user_id;

ALTER TABLE public.firm_profiles
    DROP CONSTRAINT IF EXISTS chk_firm_profiles_deal_visibility_mode,
    DROP COLUMN IF EXISTS hide_costs_from_employees,
    DROP COLUMN IF EXISTS deal_visibility_mode;
