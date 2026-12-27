CREATE TABLE public.clause_library (
    id bigint NOT NULL,
    firm_id bigint NOT NULL,
    clause_title character varying(255) NOT NULL,
    content_html text NOT NULL,
    category character varying(100),
    created_by bigint,
    created_at timestamp with time zone DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT clause_library_pkey PRIMARY KEY (id),
    CONSTRAINT clause_library_firm_id_fkey FOREIGN KEY (firm_id) REFERENCES public.firm_profiles(id) ON DELETE CASCADE,
    CONSTRAINT clause_library_created_by_fkey FOREIGN KEY (created_by) REFERENCES public.users(id) ON DELETE SET NULL
);

CREATE SEQUENCE public.clause_library_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

ALTER SEQUENCE public.clause_library_id_seq OWNED BY public.clause_library.id;

ALTER TABLE ONLY public.clause_library ALTER COLUMN id SET DEFAULT nextval('public.clause_library_id_seq'::regclass);
