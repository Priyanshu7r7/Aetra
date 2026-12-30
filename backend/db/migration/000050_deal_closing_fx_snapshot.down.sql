ALTER TABLE public.lead_products
    DROP COLUMN IF EXISTS closing_fx_locked_at,
    DROP COLUMN IF EXISTS closing_fx_rate,
    DROP COLUMN IF EXISTS closing_fx_currency;
