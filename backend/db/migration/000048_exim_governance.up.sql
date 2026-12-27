-- Phase 3: EXIM Governance — functional desks, OOO delegation, Maker-Checker approval requests,
-- immutable approval events, and bank-change hold snapshots.
-- (Note: product_documents.{uploaded_by_user_id, verified_by_user_id, file_sha256} and
--  firm_profiles.{prev_bank_snapshot_json, bank_changed_unacked} were added in 000046.)

ALTER TABLE public.firm_profiles
    ADD COLUMN IF NOT EXISTS governance_mode varchar(24) NOT NULL DEFAULT 'standard'
        CHECK (governance_mode IN ('standard', 'strict_four_eyes')),
    ADD COLUMN IF NOT EXISTS approval_sla_hours integer NOT NULL DEFAULT 24
        CHECK (approval_sla_hours BETWEEN 1 AND 72),
    ADD COLUMN IF NOT EXISTS require_bank_change_approval boolean NOT NULL DEFAULT false,
    ADD COLUMN IF NOT EXISTS pending_bank_snapshot_json jsonb NOT NULL DEFAULT '{}'::jsonb;

ALTER TABLE public.users
    ADD COLUMN IF NOT EXISTS desk varchar(24) NOT NULL DEFAULT 'general'
        CHECK (desk IN ('general', 'sales', 'docs_logistics', 'compliance', 'finance', 'auditor')),
    ADD COLUMN IF NOT EXISTS permissions_json jsonb NOT NULL DEFAULT '{}'::jsonb,
    ADD COLUMN IF NOT EXISTS delegate_user_id bigint REFERENCES public.users(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS ooo_until timestamptz;

ALTER TABLE public.generated_documents
    ADD COLUMN IF NOT EXISTS created_by_user_id bigint REFERENCES public.users(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS last_edited_by_user_id bigint REFERENCES public.users(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS approval_status varchar(24) NOT NULL DEFAULT 'none'
        CHECK (approval_status IN ('none', 'pending', 'approved', 'returned', 'rejected', 'voided_stale'));

CREATE TABLE IF NOT EXISTS public.approval_requests (
    id                     bigserial PRIMARY KEY,
    firm_id                bigint NOT NULL REFERENCES public.users(id) ON DELETE CASCADE,
    entity_type            varchar(40) NOT NULL CHECK (entity_type IN ('generated_doc', 'product_doc', 'sanctions_override', 'bank_change')),
    entity_id              bigint NOT NULL,
    action                 varchar(40) NOT NULL,
    lead_id                bigint,
    product_id             bigint,
    maker_user_id          bigint NOT NULL REFERENCES public.users(id) ON DELETE RESTRICT,
    assigned_checker_id    bigint REFERENCES public.users(id) ON DELETE SET NULL,
    delegated_from_user_id bigint REFERENCES public.users(id) ON DELETE SET NULL,
    touched_by_json        jsonb NOT NULL DEFAULT '[]'::jsonb,
    status                 varchar(24) NOT NULL DEFAULT 'PENDING' CHECK (status IN ('PENDING', 'APPROVED', 'RETURNED', 'REJECTED', 'VOIDED_STALE', 'CANCELLED')),
    proposed_json          jsonb NOT NULL DEFAULT '{}'::jsonb,
    diff_json              jsonb NOT NULL DEFAULT '[]'::jsonb,
    payload_sha256         character(64) NOT NULL DEFAULT '',
    summary                text NOT NULL DEFAULT '',
    reason                 text NOT NULL DEFAULT '',
    decision_reason        text NOT NULL DEFAULT '',
    cut_off_at             timestamptz,
    sla_due_at             timestamptz,
    escalation_level       integer NOT NULL DEFAULT 0,
    next_escalation_at     timestamptz,
    idempotency_key        varchar(128),
    version                integer NOT NULL DEFAULT 1,
    resolved_by_user_id    bigint REFERENCES public.users(id) ON DELETE SET NULL,
    resolved_at            timestamptz,
    created_at             timestamptz NOT NULL DEFAULT NOW(),
    updated_at             timestamptz NOT NULL DEFAULT NOW()
);

-- Zero duplicate competing pending requests for the same entity + action.
CREATE UNIQUE INDEX IF NOT EXISTS uq_approval_pending_entity
    ON public.approval_requests (firm_id, entity_type, entity_id, action)
    WHERE status = 'PENDING';

-- Strictly idempotent submissions.
CREATE UNIQUE INDEX IF NOT EXISTS uq_approval_idempotency
    ON public.approval_requests (idempotency_key)
    WHERE idempotency_key IS NOT NULL AND idempotency_key <> '';

-- Escalation worker ignores resolved rows completely (O(log N) sweep).
CREATE INDEX IF NOT EXISTS idx_approval_next_escalation
    ON public.approval_requests (next_escalation_at)
    WHERE status = 'PENDING';

CREATE INDEX IF NOT EXISTS idx_approval_firm_status_created
    ON public.approval_requests (firm_id, status, created_at DESC);

CREATE TABLE IF NOT EXISTS public.approval_events (
    id                     bigserial PRIMARY KEY,
    request_id             bigint NOT NULL REFERENCES public.approval_requests(id) ON DELETE CASCADE,
    firm_id                bigint NOT NULL,
    event_type             varchar(40) NOT NULL,
    actor_user_id          bigint,
    actor_role             varchar(32) NOT NULL DEFAULT '',
    delegated_from_user_id bigint,
    reason                 text NOT NULL DEFAULT '',
    client_ip              varchar(64) NOT NULL DEFAULT '',
    user_agent             text NOT NULL DEFAULT '',
    created_at             timestamptz NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_approval_events_request_created
    ON public.approval_events (request_id, created_at ASC);
