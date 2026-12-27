-- Phase 1: Billing plans, tenant subscriptions, append-only token ledger,
-- admin audit events, and deduplicated owner upgrade requests.

CREATE TABLE IF NOT EXISTS public.plans (
    id                       bigserial PRIMARY KEY,
    code                     varchar(32) NOT NULL UNIQUE,
    name                     varchar(100) NOT NULL,
    price_monthly            numeric(12,2) NOT NULL DEFAULT 0 CHECK (price_monthly >= 0),
    price_yearly             numeric(12,2) NOT NULL DEFAULT 0 CHECK (price_yearly >= 0),
    currency                 varchar(10) NOT NULL DEFAULT 'USD',
    max_seats                integer NOT NULL DEFAULT 1 CHECK (max_seats >= 1),
    is_unlimited_seats       boolean NOT NULL DEFAULT false,
    monthly_screening_tokens integer NOT NULL DEFAULT 0 CHECK (monthly_screening_tokens >= 0),
    features_json            jsonb NOT NULL DEFAULT '{}'::jsonb,
    is_active                boolean NOT NULL DEFAULT true,
    sort_order               integer NOT NULL DEFAULT 0,
    created_at               timestamptz NOT NULL DEFAULT NOW(),
    updated_at               timestamptz NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS public.firm_subscriptions (
    id                        bigserial PRIMARY KEY,
    firm_id                   bigint NOT NULL UNIQUE REFERENCES public.users(id) ON DELETE CASCADE,
    plan_id                   bigint NOT NULL REFERENCES public.plans(id) ON DELETE RESTRICT,
    status                    varchar(24) NOT NULL DEFAULT 'active' CHECK (status IN ('trial', 'active', 'past_due', 'suspended', 'expired')),
    billing_cycle             varchar(20) NOT NULL DEFAULT 'monthly' CHECK (billing_cycle IN ('monthly', 'yearly', 'custom')),
    custom_max_seats          integer CHECK (custom_max_seats IS NULL OR custom_max_seats >= 1),
    custom_is_unlimited_seats boolean,
    custom_monthly_tokens     integer CHECK (custom_monthly_tokens IS NULL OR custom_monthly_tokens >= 0),
    custom_price              numeric(12,2) CHECK (custom_price IS NULL OR custom_price >= 0),
    feature_overrides_json    jsonb NOT NULL DEFAULT '{}'::jsonb,
    current_period_end        timestamptz,
    trial_ends_at             timestamptz,
    admin_notes               text NOT NULL DEFAULT '',
    created_at                timestamptz NOT NULL DEFAULT NOW(),
    updated_at                timestamptz NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS public.token_transactions (
    id            bigserial PRIMARY KEY,
    firm_id       bigint NOT NULL REFERENCES public.users(id) ON DELETE CASCADE,
    delta         integer NOT NULL,
    balance_after integer NOT NULL,
    reason        varchar(64) NOT NULL,
    period_key    varchar(32) NOT NULL DEFAULT '',
    actor_user_id bigint,
    note          text NOT NULL DEFAULT '',
    created_at    timestamptz NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_token_tx_firm_reason_period
    ON public.token_transactions (firm_id, reason, period_key)
    WHERE period_key <> '';

CREATE INDEX IF NOT EXISTS idx_token_tx_firm_created
    ON public.token_transactions (firm_id, created_at DESC);

CREATE TABLE IF NOT EXISTS public.admin_audit_events (
    id             bigserial PRIMARY KEY,
    actor_user_id  bigint NOT NULL,
    target_firm_id bigint,
    action         varchar(64) NOT NULL,
    before_json    jsonb NOT NULL DEFAULT '{}'::jsonb,
    after_json     jsonb NOT NULL DEFAULT '{}'::jsonb,
    reason         text NOT NULL DEFAULT '',
    client_ip      varchar(64) NOT NULL DEFAULT '',
    created_at     timestamptz NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_admin_audit_target_created
    ON public.admin_audit_events (target_firm_id, created_at DESC);

CREATE TABLE IF NOT EXISTS public.upgrade_requests (
    id                   bigserial PRIMARY KEY,
    firm_id              bigint NOT NULL REFERENCES public.users(id) ON DELETE CASCADE,
    requested_by_user_id bigint REFERENCES public.users(id) ON DELETE SET NULL,
    requested_plan_code  varchar(32) NOT NULL,
    note                 text NOT NULL DEFAULT '',
    status               varchar(20) NOT NULL DEFAULT 'OPEN' CHECK (status IN ('OPEN', 'APPROVED', 'DISMISSED')),
    resolved_by_user_id  bigint REFERENCES public.users(id) ON DELETE SET NULL,
    resolved_at          timestamptz,
    created_at           timestamptz NOT NULL DEFAULT NOW(),
    updated_at           timestamptz NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_upgrade_req_open
    ON public.upgrade_requests (firm_id, requested_plan_code)
    WHERE status = 'OPEN';

-- O(log N) active internal seat count index (excludes deactivated users, buyers, and super_admin).
CREATE INDEX IF NOT EXISTS idx_users_active_internal_seats
    ON public.users (firm_id)
    WHERE deleted_at IS NULL AND LOWER(role) IN ('firm_owner', 'individual', 'manager', 'employee');

-- Seed the 4 pricing tiers (idempotent; super_admin can edit prices/seats/features live).
INSERT INTO public.plans (code, name, price_monthly, price_yearly, currency, max_seats, is_unlimited_seats, monthly_screening_tokens, features_json, is_active, sort_order)
VALUES
    ('individual', 'Individual', 29.00, 290.00, 'USD', 1, false, 100, '{}'::jsonb, true, 1),
    ('team_5', 'Team 5', 99.00, 990.00, 'USD', 5, false, 500, '{"team_private":true,"cost_privacy":true}'::jsonb, true, 2),
    ('team_10', 'Team 10', 199.00, 1990.00, 'USD', 10, false, 1500, '{"team_private":true,"cost_privacy":true,"maker_checker":true,"functional_desks":true,"ooo_delegation":true,"sla_escalation":true,"bank_change_approval":true}'::jsonb, true, 3),
    ('enterprise', 'Enterprise', 499.00, 4990.00, 'USD', 50, true, 5000, '{"team_private":true,"cost_privacy":true,"maker_checker":true,"functional_desks":true,"ooo_delegation":true,"sla_escalation":true,"bank_change_approval":true,"ofac50_traversal":true,"advanced_permissions":true,"mandatory_four_eyes":true}'::jsonb, true, 4)
ON CONFLICT (code) DO NOTHING;

-- Backfill existing active firm_owner accounts based on current active internal seat count (zero breakage).
INSERT INTO public.firm_subscriptions (firm_id, plan_id, status, billing_cycle, current_period_end, admin_notes)
SELECT
    u.id,
    p.id,
    'active',
    'monthly',
    NOW() + INTERVAL '30 days',
    'Grandfathered by migration 000047'
FROM public.users u
CROSS JOIN LATERAL (
    SELECT COUNT(*)::int AS seat_cnt
    FROM public.users m
    WHERE m.deleted_at IS NULL
      AND LOWER(m.role) IN ('firm_owner', 'individual', 'manager', 'employee')
      AND (m.id = u.id OR m.firm_id = u.id)
) sc
JOIN public.plans p ON p.code = CASE
    WHEN sc.seat_cnt > 10 THEN 'enterprise'
    WHEN sc.seat_cnt > 5 THEN 'team_10'
    ELSE 'team_5'
END
WHERE u.deleted_at IS NULL
  AND LOWER(u.role) = 'firm_owner'
  AND NOT EXISTS (SELECT 1 FROM public.firm_subscriptions fs WHERE fs.firm_id = u.id)
ON CONFLICT (firm_id) DO NOTHING;

-- Backfill existing active individual accounts.
INSERT INTO public.firm_subscriptions (firm_id, plan_id, status, billing_cycle, current_period_end, admin_notes)
SELECT
    u.id,
    p.id,
    'active',
    'monthly',
    NOW() + INTERVAL '30 days',
    'Grandfathered by migration 000047'
FROM public.users u
JOIN public.plans p ON p.code = 'individual'
WHERE u.deleted_at IS NULL
  AND LOWER(u.role) = 'individual'
  AND NOT EXISTS (SELECT 1 FROM public.firm_subscriptions fs WHERE fs.firm_id = u.id)
ON CONFLICT (firm_id) DO NOTHING;

-- Backfill opening_balance ledger row matching each firm's EXISTING balance (no wipes, no double grants).
INSERT INTO public.token_transactions (firm_id, delta, balance_after, reason, period_key, note)
SELECT
    fp.user_id,
    fp.screening_tokens_balance,
    fp.screening_tokens_balance,
    'opening_balance',
    'migration_000047',
    'Opening screening token balance captured from firm_profiles'
FROM public.firm_profiles fp
JOIN public.users u ON u.id = fp.user_id
WHERE fp.deleted_at IS NULL
ON CONFLICT DO NOTHING;
