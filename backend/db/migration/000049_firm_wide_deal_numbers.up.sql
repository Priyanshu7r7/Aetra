-- Firm-wide unique sequential deal numbers (DEAL-001, DEAL-002, ...) per tenant (firm_id).
-- Uses a dedicated firm_deal_counters table so the high-water mark is isolated from firm_profiles
-- and works even before a Firm Profile row exists.

ALTER TABLE public.lead_products
    ADD COLUMN IF NOT EXISTS firm_id bigint NOT NULL DEFAULT 0;

CREATE TABLE IF NOT EXISTS public.firm_deal_counters (
    firm_id          bigint PRIMARY KEY,
    last_deal_number integer NOT NULL DEFAULT 0
);

DROP INDEX IF EXISTS public.idx_lead_products_lead_deal_number;

-- Backfill firm_id from the owning lead.
UPDATE public.lead_products lp
SET firm_id = l.firm_id
FROM public.leads l
WHERE lp.lead_id = l.id AND lp.firm_id = 0;

-- Renumber deals chronologically per firm (including soft-deleted rows) only if duplicates exist.
DO $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM public.lead_products
        GROUP BY firm_id, deal_number
        HAVING COUNT(*) > 1
    ) THEN
        WITH ranked AS (
            SELECT id, ROW_NUMBER() OVER (PARTITION BY firm_id ORDER BY created_at ASC, id ASC) AS rn
            FROM public.lead_products
        )
        UPDATE public.lead_products lp
        SET deal_number = ranked.rn
        FROM ranked
        WHERE lp.id = ranked.id;
    END IF;
END $$;

-- Seed high-water mark counter per firm.
INSERT INTO public.firm_deal_counters (firm_id, last_deal_number)
SELECT firm_id, COALESCE(MAX(deal_number), 0)
FROM public.lead_products
GROUP BY firm_id
ON CONFLICT (firm_id) DO UPDATE
SET last_deal_number = GREATEST(public.firm_deal_counters.last_deal_number, EXCLUDED.last_deal_number);

CREATE UNIQUE INDEX IF NOT EXISTS idx_lead_products_firm_deal_number
    ON public.lead_products (firm_id, deal_number);
