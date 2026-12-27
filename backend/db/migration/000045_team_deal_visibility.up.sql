-- Phase 1: Team-based deal visibility & ownership settings + covering indexes.
-- Existing firms default to 'open' so deployment introduces zero breaking access changes.
ALTER TABLE public.firm_profiles
    ADD COLUMN IF NOT EXISTS deal_visibility_mode character varying(20) NOT NULL DEFAULT 'open',
    ADD COLUMN IF NOT EXISTS hide_costs_from_employees boolean NOT NULL DEFAULT false;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'chk_firm_profiles_deal_visibility_mode'
    ) THEN
        ALTER TABLE public.firm_profiles
            ADD CONSTRAINT chk_firm_profiles_deal_visibility_mode
            CHECK (deal_visibility_mode IN ('open', 'team_private'));
    END IF;
END $$;

ALTER TABLE public.lead_products
    ADD COLUMN IF NOT EXISTS owner_user_id bigint REFERENCES public.users(id) ON DELETE SET NULL;

-- Backfill deal owners from parent lead creator where unset.
UPDATE public.lead_products lp
SET owner_user_id = l.user_id
FROM public.leads l
WHERE lp.lead_id = l.id
  AND lp.owner_user_id IS NULL;

-- Covering partial B-tree indexes for O(log n) scoped visibility queries and BFS hierarchy reads.
CREATE INDEX IF NOT EXISTS idx_users_firm_created_by
    ON public.users (firm_id, created_by_id)
    WHERE deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_leads_firm_user
    ON public.leads (firm_id, user_id)
    WHERE deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_lead_products_lead_owner
    ON public.lead_products (lead_id, owner_user_id)
    WHERE deleted_at IS NULL;
