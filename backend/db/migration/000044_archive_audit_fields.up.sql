-- Track who soft-deleted a lead or deal and why, enabling zero-silent-delete audit visibility.
ALTER TABLE public.leads
    ADD COLUMN IF NOT EXISTS deleted_by_user_id bigint,
    ADD COLUMN IF NOT EXISTS deleted_by_name character varying(150) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS delete_reason character varying(500) NOT NULL DEFAULT '';

ALTER TABLE public.lead_products
    ADD COLUMN IF NOT EXISTS deleted_by_user_id bigint,
    ADD COLUMN IF NOT EXISTS deleted_by_name character varying(150) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS delete_reason character varying(500) NOT NULL DEFAULT '';
