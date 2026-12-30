-- Snapshot each deal's local-currency FX rate when it closes (Stage 8 or paid+filed Stage 7),
-- so Closed Deals realized P&L in INR/AED/EUR/GBP/AUD never drifts with daily live FX swings.

ALTER TABLE public.lead_products
    ADD COLUMN IF NOT EXISTS closing_fx_currency  varchar(8)     NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS closing_fx_rate      numeric(18,6),
    ADD COLUMN IF NOT EXISTS closing_fx_locked_at timestamptz;
