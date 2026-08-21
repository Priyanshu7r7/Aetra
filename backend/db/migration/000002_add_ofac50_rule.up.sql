-- 000002_add_ofac50_rule.up.sql

CREATE TABLE public.ownership_traversal_logs (
    id bigint NOT NULL,
    public_id character varying(32) UNIQUE NOT NULL,
    screening_log_id bigint NOT NULL,
    depth integer NOT NULL,
    screened_entity_id character varying NOT NULL,
    owner_entity_id character varying NOT NULL,
    owner_entity_name text,
    ownership_percentage numeric(5,2),
    owner_is_sanctioned boolean DEFAULT false NOT NULL,
    owner_datasets jsonb,
    triggered_flag boolean DEFAULT false NOT NULL,
    raw_api_response jsonb,
    created_at timestamp with time zone DEFAULT CURRENT_TIMESTAMP,
    deleted_at timestamp with time zone,
    
    CONSTRAINT fk_ownership_traversal_screening_log FOREIGN KEY (screening_log_id) REFERENCES public.sanctions_screening_logs(id)
);

CREATE SEQUENCE public.ownership_traversal_logs_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

ALTER SEQUENCE public.ownership_traversal_logs_id_seq OWNED BY public.ownership_traversal_logs.id;
ALTER TABLE ONLY public.ownership_traversal_logs ALTER COLUMN id SET DEFAULT nextval('public.ownership_traversal_logs_id_seq'::regclass);

ALTER TABLE ONLY public.ownership_traversal_logs
    ADD CONSTRAINT ownership_traversal_logs_pkey PRIMARY KEY (id);

CREATE INDEX idx_ownership_traversal_logs_screening_log_id ON public.ownership_traversal_logs USING btree (screening_log_id);


ALTER TABLE public.sanctions_screening_logs
    ADD COLUMN ofac50_status character varying(20) DEFAULT NULL,
    ADD COLUMN ofac50_owner_name text DEFAULT NULL,
    ADD COLUMN ofac50_ownership_pct numeric(5,2) DEFAULT NULL,
    ADD COLUMN ofac50_traversal_depth integer DEFAULT NULL;
