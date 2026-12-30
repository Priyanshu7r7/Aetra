DROP INDEX IF EXISTS public.idx_lead_products_firm_deal_number;

-- Restore per-lead sequential numbering before recreating the per-lead unique index.
WITH ranked AS (
    SELECT id, ROW_NUMBER() OVER (PARTITION BY lead_id ORDER BY created_at ASC, id ASC) AS rn
    FROM public.lead_products
)
UPDATE public.lead_products lp
SET deal_number = ranked.rn
FROM ranked
WHERE lp.id = ranked.id;

CREATE UNIQUE INDEX IF NOT EXISTS idx_lead_products_lead_deal_number
    ON public.lead_products (lead_id, deal_number);

DROP TABLE IF EXISTS public.firm_deal_counters;

ALTER TABLE public.lead_products
    DROP COLUMN IF EXISTS firm_id;
