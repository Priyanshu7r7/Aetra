CREATE TABLE public.spa_clause_overrides (
    id bigint NOT NULL,
    lead_id bigint NOT NULL,
    product_id bigint NOT NULL,
    clause_key character varying(100) NOT NULL,
    clause_title character varying(255) NOT NULL,
    content_html text NOT NULL,
    is_default boolean DEFAULT false,
    created_at timestamp with time zone DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamp with time zone DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT spa_clause_overrides_pkey PRIMARY KEY (id),
    CONSTRAINT spa_clause_overrides_lead_id_fkey FOREIGN KEY (lead_id) REFERENCES public.leads(id) ON DELETE CASCADE,
    CONSTRAINT spa_clause_overrides_product_id_fkey FOREIGN KEY (product_id) REFERENCES public.lead_products(id) ON DELETE CASCADE,
    CONSTRAINT uq_product_clause UNIQUE (product_id, clause_key)
);

CREATE SEQUENCE public.spa_clause_overrides_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

ALTER SEQUENCE public.spa_clause_overrides_id_seq OWNED BY public.spa_clause_overrides.id;

ALTER TABLE ONLY public.spa_clause_overrides ALTER COLUMN id SET DEFAULT nextval('public.spa_clause_overrides_id_seq'::regclass);
