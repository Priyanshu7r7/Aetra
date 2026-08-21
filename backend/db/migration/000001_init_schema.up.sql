--
-- PostgreSQL database dump
--

\restrict eF4SDFRNBeccSpTp10sdz9gioYlp0590ecRDW74SoImNuBPXUQdaSHpnqa93mEF

-- Dumped from database version 16.14 (Ubuntu 16.14-0ubuntu0.24.04.1)
-- Dumped by pg_dump version 16.14 (Ubuntu 16.14-0ubuntu0.24.04.1)

SET statement_timeout = 0;
SET lock_timeout = 0;
SET idle_in_transaction_session_timeout = 0;
SET client_encoding = 'UTF8';
SET standard_conforming_strings = on;
SELECT pg_catalog.set_config('search_path', '', false);
SET check_function_bodies = false;
SET xmloption = content;
SET client_min_messages = warning;
SET row_security = off;

SET default_tablespace = '';

SET default_table_access_method = heap;

--
-- Name: compliance_certificates; Type: TABLE; Schema: public; Owner: yakuza
--

CREATE TABLE public.compliance_certificates (
    id bigint NOT NULL,
    public_id character varying(32),
    deal_id bigint NOT NULL,
    lead_id bigint NOT NULL,
    sha256_hash character varying(64) NOT NULL,
    s3_url text,
    snapshot_data jsonb,
    snapshot_hash character varying(64) NOT NULL,
    tsa_status character varying(20) DEFAULT 'PENDING'::character varying NOT NULL,
    tsa_token bytea,
    tsa_provider character varying(50),
    tsa_secured_at timestamp with time zone,
    generated_at timestamp with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    generated_by bigint NOT NULL,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    deleted_at timestamp with time zone
);


ALTER TABLE public.compliance_certificates OWNER TO yakuza;

--
-- Name: compliance_certificates_id_seq; Type: SEQUENCE; Schema: public; Owner: yakuza
--

CREATE SEQUENCE public.compliance_certificates_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


ALTER SEQUENCE public.compliance_certificates_id_seq OWNER TO yakuza;

--
-- Name: compliance_certificates_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: yakuza
--

ALTER SEQUENCE public.compliance_certificates_id_seq OWNED BY public.compliance_certificates.id;


--
-- Name: compliance_updates; Type: TABLE; Schema: public; Owner: yakuza
--

CREATE TABLE public.compliance_updates (
    id bigint NOT NULL,
    hs_code_prefix text,
    destination_country text,
    source text,
    current_rule_json jsonb,
    proposed_rule_json jsonb,
    content_hash text,
    status text DEFAULT 'PENDING'::text,
    reviewed_by_id bigint,
    reviewed_at timestamp with time zone,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    deleted_at timestamp with time zone
);


ALTER TABLE public.compliance_updates OWNER TO yakuza;

--
-- Name: compliance_updates_id_seq; Type: SEQUENCE; Schema: public; Owner: yakuza
--

CREATE SEQUENCE public.compliance_updates_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


ALTER SEQUENCE public.compliance_updates_id_seq OWNER TO yakuza;

--
-- Name: compliance_updates_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: yakuza
--

ALTER SEQUENCE public.compliance_updates_id_seq OWNED BY public.compliance_updates.id;


--
-- Name: country_baselines; Type: TABLE; Schema: public; Owner: yakuza
--

CREATE TABLE public.country_baselines (
    id bigint NOT NULL,
    country_code text,
    sps_agency text,
    tech_standards_agency text,
    customs_authority text,
    mandatory_banking_forms jsonb,
    importer_registration text,
    content_hash text,
    source text,
    last_verified timestamp with time zone,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    deleted_at timestamp with time zone
);


ALTER TABLE public.country_baselines OWNER TO yakuza;

--
-- Name: country_baselines_id_seq; Type: SEQUENCE; Schema: public; Owner: yakuza
--

CREATE SEQUENCE public.country_baselines_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


ALTER SEQUENCE public.country_baselines_id_seq OWNER TO yakuza;

--
-- Name: country_baselines_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: yakuza
--

ALTER SEQUENCE public.country_baselines_id_seq OWNED BY public.country_baselines.id;


--
-- Name: deal_activities; Type: TABLE; Schema: public; Owner: yakuza
--

CREATE TABLE public.deal_activities (
    id bigint NOT NULL,
    product_id bigint NOT NULL,
    stage_id bigint DEFAULT 1 NOT NULL,
    platform text DEFAULT 'WhatsApp'::text NOT NULL,
    activity_type text DEFAULT 'Interaction'::text NOT NULL,
    summary text NOT NULL,
    buyer_response text,
    next_action text,
    follow_up_date timestamp with time zone,
    created_at timestamp with time zone,
    remarks text,
    occurred_at timestamp with time zone
);


ALTER TABLE public.deal_activities OWNER TO yakuza;

--
-- Name: deal_activities_id_seq; Type: SEQUENCE; Schema: public; Owner: yakuza
--

CREATE SEQUENCE public.deal_activities_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


ALTER SEQUENCE public.deal_activities_id_seq OWNER TO yakuza;

--
-- Name: deal_activities_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: yakuza
--

ALTER SEQUENCE public.deal_activities_id_seq OWNED BY public.deal_activities.id;


--
-- Name: deal_costs; Type: TABLE; Schema: public; Owner: yakuza
--

CREATE TABLE public.deal_costs (
    id bigint NOT NULL,
    product_id bigint NOT NULL,
    cost_of_goods numeric DEFAULT 0,
    freight_cost numeric DEFAULT 0,
    insurance_cost numeric DEFAULT 0,
    inspection_fees numeric DEFAULT 0,
    customs_fees numeric DEFAULT 0,
    bank_charges numeric DEFAULT 0,
    other_costs numeric DEFAULT 0,
    other_costs_description text,
    currency text DEFAULT 'USD'::text,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    deleted_at timestamp with time zone,
    actual_cost_of_goods numeric DEFAULT 0,
    actual_freight_cost numeric DEFAULT 0,
    actual_insurance_cost numeric DEFAULT 0,
    actual_inspection_fees numeric DEFAULT 0,
    actual_customs_fees numeric DEFAULT 0,
    actual_bank_charges numeric DEFAULT 0,
    actual_other_costs numeric DEFAULT 0
);


ALTER TABLE public.deal_costs OWNER TO yakuza;

--
-- Name: deal_costs_id_seq; Type: SEQUENCE; Schema: public; Owner: yakuza
--

CREATE SEQUENCE public.deal_costs_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


ALTER SEQUENCE public.deal_costs_id_seq OWNER TO yakuza;

--
-- Name: deal_costs_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: yakuza
--

ALTER SEQUENCE public.deal_costs_id_seq OWNED BY public.deal_costs.id;


--
-- Name: deal_phase_confirmations; Type: TABLE; Schema: public; Owner: yakuza
--

CREATE TABLE public.deal_phase_confirmations (
    id bigint NOT NULL,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    product_id bigint NOT NULL,
    phase_number bigint NOT NULL,
    confirmation_key text NOT NULL,
    confirmed_at timestamp with time zone,
    confirmed_by_user_id bigint
);


ALTER TABLE public.deal_phase_confirmations OWNER TO yakuza;

--
-- Name: deal_phase_confirmations_id_seq; Type: SEQUENCE; Schema: public; Owner: yakuza
--

CREATE SEQUENCE public.deal_phase_confirmations_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


ALTER SEQUENCE public.deal_phase_confirmations_id_seq OWNER TO yakuza;

--
-- Name: deal_phase_confirmations_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: yakuza
--

ALTER SEQUENCE public.deal_phase_confirmations_id_seq OWNED BY public.deal_phase_confirmations.id;


--
-- Name: document_sequences; Type: TABLE; Schema: public; Owner: yakuza
--

CREATE TABLE public.document_sequences (
    id bigint NOT NULL,
    firm_id bigint NOT NULL,
    doc_type text NOT NULL,
    last_sequence_number bigint DEFAULT 0 NOT NULL,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    deleted_at timestamp with time zone
);


ALTER TABLE public.document_sequences OWNER TO yakuza;

--
-- Name: document_sequences_id_seq; Type: SEQUENCE; Schema: public; Owner: yakuza
--

CREATE SEQUENCE public.document_sequences_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


ALTER SEQUENCE public.document_sequences_id_seq OWNER TO yakuza;

--
-- Name: document_sequences_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: yakuza
--

ALTER SEQUENCE public.document_sequences_id_seq OWNED BY public.document_sequences.id;


--
-- Name: emergency_alerts; Type: TABLE; Schema: public; Owner: yakuza
--

CREATE TABLE public.emergency_alerts (
    id bigint NOT NULL,
    country text,
    hs_codes_affected jsonb,
    alert_text text,
    source_url text,
    is_active boolean DEFAULT true,
    resolved_at timestamp with time zone,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    deleted_at timestamp with time zone
);


ALTER TABLE public.emergency_alerts OWNER TO yakuza;

--
-- Name: emergency_alerts_id_seq; Type: SEQUENCE; Schema: public; Owner: yakuza
--

CREATE SEQUENCE public.emergency_alerts_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


ALTER SEQUENCE public.emergency_alerts_id_seq OWNER TO yakuza;

--
-- Name: emergency_alerts_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: yakuza
--

ALTER SEQUENCE public.emergency_alerts_id_seq OWNED BY public.emergency_alerts.id;


--
-- Name: firm_profiles; Type: TABLE; Schema: public; Owner: yakuza
--

CREATE TABLE public.firm_profiles (
    id bigint NOT NULL,
    user_id bigint NOT NULL,
    company_name text,
    company_address text,
    iec_code text,
    gstin text,
    ad_code text,
    bank_name text,
    bank_branch text,
    bank_account_no text,
    bank_swift text,
    bank_iban text,
    default_loading_port text,
    default_payment_term text,
    default_incoterm text,
    rodtep_rate text,
    company_stamp_path text,
    signature_path text,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    deleted_at timestamp with time zone,
    firm_country text DEFAULT 'IN'::text,
    vat_number text,
    eori_number text,
    ein_number text,
    trn_number text,
    abn_number text,
    generic_tax_id text,
    generic_trade_license text,
    default_currency text DEFAULT 'USD'::text,
    company_logo_path text,
    tax_id1 text,
    tax_id2 text,
    tax_id3 text,
    stuck_days_limit bigint DEFAULT 14,
    idle_days_limit bigint DEFAULT 5,
    export_declaration_days_limit bigint DEFAULT 30,
    margin_drop_alert_threshold numeric DEFAULT 2
);


ALTER TABLE public.firm_profiles OWNER TO yakuza;

--
-- Name: firm_profiles_id_seq; Type: SEQUENCE; Schema: public; Owner: yakuza
--

CREATE SEQUENCE public.firm_profiles_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


ALTER SEQUENCE public.firm_profiles_id_seq OWNER TO yakuza;

--
-- Name: firm_profiles_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: yakuza
--

ALTER SEQUENCE public.firm_profiles_id_seq OWNED BY public.firm_profiles.id;


--
-- Name: generated_documents; Type: TABLE; Schema: public; Owner: yakuza
--

CREATE TABLE public.generated_documents (
    id bigint NOT NULL,
    product_id bigint NOT NULL,
    doc_type text NOT NULL,
    status text DEFAULT 'draft'::text,
    file_path text,
    doc_data text,
    generated_at timestamp with time zone,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    deleted_at timestamp with time zone,
    doc_number character varying(255),
    sent_at timestamp with time zone,
    sent_to_email text,
    version bigint DEFAULT 1,
    snapshot_data jsonb DEFAULT '{}'::jsonb,
    superseded_by bigint,
    finalized_at timestamp with time zone,
    superseded_at timestamp with time zone
);


ALTER TABLE public.generated_documents OWNER TO yakuza;

--
-- Name: generated_documents_id_seq; Type: SEQUENCE; Schema: public; Owner: yakuza
--

CREATE SEQUENCE public.generated_documents_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


ALTER SEQUENCE public.generated_documents_id_seq OWNER TO yakuza;

--
-- Name: generated_documents_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: yakuza
--

ALTER SEQUENCE public.generated_documents_id_seq OWNED BY public.generated_documents.id;


--
-- Name: lc_compliance_records; Type: TABLE; Schema: public; Owner: yakuza
--

CREATE TABLE public.lc_compliance_records (
    id bigint NOT NULL,
    product_id bigint NOT NULL,
    status character varying(50) DEFAULT 'pending'::character varying,
    overall_decision character varying(50),
    bank_action character varying(100),
    discrepancies_notes text,
    commercial_invoice_data jsonb,
    transport_doc_data jsonb,
    insurance_data jsonb,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    deleted_at timestamp with time zone,
    origin_data jsonb
);


ALTER TABLE public.lc_compliance_records OWNER TO yakuza;

--
-- Name: lc_compliance_records_id_seq; Type: SEQUENCE; Schema: public; Owner: yakuza
--

CREATE SEQUENCE public.lc_compliance_records_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


ALTER SEQUENCE public.lc_compliance_records_id_seq OWNER TO yakuza;

--
-- Name: lc_compliance_records_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: yakuza
--

ALTER SEQUENCE public.lc_compliance_records_id_seq OWNED BY public.lc_compliance_records.id;


--
-- Name: lead_products; Type: TABLE; Schema: public; Owner: yakuza
--

CREATE TABLE public.lead_products (
    id bigint NOT NULL,
    lead_id bigint NOT NULL,
    deal_number bigint DEFAULT 1,
    product_name text NOT NULL,
    category text,
    sub_category text,
    pipeline_stage bigint DEFAULT 1,
    destination_port text,
    specifications text,
    incoterm text,
    rfq_quantity text,
    rfq_quality text,
    rfq_duration text,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    deleted_at timestamp with time zone,
    estimated_qty numeric,
    estimated_qty_unit text,
    target_price numeric,
    target_currency text,
    destination_country text,
    origin_country text,
    packaging_type text,
    loading_port text,
    validity_period text,
    pipeline_mode text DEFAULT 'physical'::text,
    payment_method text DEFAULT ''::text,
    hs_code text,
    health_score bigint DEFAULT 0,
    payment_received_at timestamp with time zone,
    deal_notes text,
    share_token character varying(32),
    vessel_name character varying(200),
    voyage_number character varying(100),
    container_number character varying(100),
    bl_awb_number character varying(100),
    notify_party_name character varying(300),
    notify_party_address text,
    gross_weight numeric(12,3),
    net_weight numeric(12,3),
    weight_unit character varying(10),
    total_packages bigint,
    package_type character varying(100),
    shipping_marks text,
    cbm numeric(10,3),
    container_type character varying(50),
    manual_fx_rate numeric(18,6),
    fx_rate_note character varying(200),
    dimensions_cm character varying(100),
    seal_no character varying(100),
    category_data jsonb,
    public_id character varying(32),
    bank_sanctions_status text DEFAULT 'UNSCREENED'::text,
    vessel_sanctions_status text DEFAULT 'UNSCREENED'::text,
    notify_party_sanctions_status text DEFAULT 'UNSCREENED'::text,
    red_flag_count bigint DEFAULT 0,
    overall_compliance_status text DEFAULT 'UNSCREENED'::text,
    bank_name character varying(200),
    bank_swift character varying(20),
    red_flags jsonb DEFAULT '[]'::jsonb,
    data_pack_token character varying(32),
    export_declaration_status text DEFAULT 'PENDING'::text,
    export_declaration_filed boolean DEFAULT false,
    export_declaration_filed_at timestamp with time zone,
    estimated_unit_cost numeric,
    unit_cost_currency text
);


ALTER TABLE public.lead_products OWNER TO yakuza;

--
-- Name: lead_products_id_seq; Type: SEQUENCE; Schema: public; Owner: yakuza
--

CREATE SEQUENCE public.lead_products_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


ALTER SEQUENCE public.lead_products_id_seq OWNER TO yakuza;

--
-- Name: lead_products_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: yakuza
--

ALTER SEQUENCE public.lead_products_id_seq OWNED BY public.lead_products.id;


--
-- Name: leads; Type: TABLE; Schema: public; Owner: yakuza
--

CREATE TABLE public.leads (
    id bigint NOT NULL,
    user_id bigint NOT NULL,
    contact_name text NOT NULL,
    product text DEFAULT ''::text,
    mobile_no text NOT NULL,
    email character varying(255),
    current_platform text NOT NULL,
    lead_role text DEFAULT 'Exporter'::text,
    status text DEFAULT 'potential'::text,
    scam_reason text,
    remarks text,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    deleted_at timestamp with time zone,
    firm_id bigint DEFAULT 0 NOT NULL,
    lead_notes text,
    buyer_address character varying(500),
    public_id character varying(32),
    sanctions_status text DEFAULT 'UNSCREENED'::text,
    sanctions_score numeric,
    sanctions_screened_at timestamp with time zone,
    monitoring_elevated boolean DEFAULT false,
    monitoring_elevated_since timestamp with time zone,
    organization_name text DEFAULT ''::text NOT NULL
);


ALTER TABLE public.leads OWNER TO yakuza;

--
-- Name: leads_id_seq; Type: SEQUENCE; Schema: public; Owner: yakuza
--

CREATE SEQUENCE public.leads_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


ALTER SEQUENCE public.leads_id_seq OWNER TO yakuza;

--
-- Name: leads_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: yakuza
--

ALTER SEQUENCE public.leads_id_seq OWNED BY public.leads.id;


--
-- Name: notifications; Type: TABLE; Schema: public; Owner: yakuza
--

CREATE TABLE public.notifications (
    id bigint NOT NULL,
    user_id bigint NOT NULL,
    firm_id bigint NOT NULL,
    type text NOT NULL,
    title text NOT NULL,
    message text NOT NULL,
    deal_product_id bigint,
    severity text DEFAULT 'info'::text NOT NULL,
    is_read boolean DEFAULT false,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    deleted_at timestamp with time zone
);


ALTER TABLE public.notifications OWNER TO yakuza;

--
-- Name: notifications_id_seq; Type: SEQUENCE; Schema: public; Owner: yakuza
--

CREATE SEQUENCE public.notifications_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


ALTER SEQUENCE public.notifications_id_seq OWNER TO yakuza;

--
-- Name: notifications_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: yakuza
--

ALTER SEQUENCE public.notifications_id_seq OWNED BY public.notifications.id;


--
-- Name: ofac_delisting_events; Type: TABLE; Schema: public; Owner: yakuza
--

CREATE TABLE public.ofac_delisting_events (
    id bigint NOT NULL,
    source character varying(50) NOT NULL,
    source_document_id character varying(100),
    entity_name text NOT NULL,
    entity_ofac_id character varying(100),
    action_type character varying(50) NOT NULL,
    reason_text text,
    published_at timestamp with time zone,
    fetched_at timestamp with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    deleted_at timestamp with time zone
);


ALTER TABLE public.ofac_delisting_events OWNER TO yakuza;

--
-- Name: ofac_delisting_events_id_seq; Type: SEQUENCE; Schema: public; Owner: yakuza
--

CREATE SEQUENCE public.ofac_delisting_events_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


ALTER SEQUENCE public.ofac_delisting_events_id_seq OWNER TO yakuza;

--
-- Name: ofac_delisting_events_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: yakuza
--

ALTER SEQUENCE public.ofac_delisting_events_id_seq OWNED BY public.ofac_delisting_events.id;


--
-- Name: platform_histories; Type: TABLE; Schema: public; Owner: yakuza
--

CREATE TABLE public.platform_histories (
    id bigint NOT NULL,
    lead_id bigint NOT NULL,
    platform text NOT NULL,
    date_added timestamp with time zone
);


ALTER TABLE public.platform_histories OWNER TO yakuza;

--
-- Name: platform_histories_id_seq; Type: SEQUENCE; Schema: public; Owner: yakuza
--

CREATE SEQUENCE public.platform_histories_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


ALTER SEQUENCE public.platform_histories_id_seq OWNER TO yakuza;

--
-- Name: platform_histories_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: yakuza
--

ALTER SEQUENCE public.platform_histories_id_seq OWNED BY public.platform_histories.id;


--
-- Name: product_archetypes; Type: TABLE; Schema: public; Owner: yakuza
--

CREATE TABLE public.product_archetypes (
    id bigint NOT NULL,
    parent_id bigint,
    hs_code_prefix text,
    destination_country text,
    category_name text,
    required_documents jsonb,
    ui_schema jsonb,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    deleted_at timestamp with time zone,
    advisory_notes jsonb,
    special_warning text
);


ALTER TABLE public.product_archetypes OWNER TO yakuza;

--
-- Name: product_archetypes_id_seq; Type: SEQUENCE; Schema: public; Owner: yakuza
--

CREATE SEQUENCE public.product_archetypes_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


ALTER SEQUENCE public.product_archetypes_id_seq OWNER TO yakuza;

--
-- Name: product_archetypes_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: yakuza
--

ALTER SEQUENCE public.product_archetypes_id_seq OWNED BY public.product_archetypes.id;


--
-- Name: product_documents; Type: TABLE; Schema: public; Owner: yakuza
--

CREATE TABLE public.product_documents (
    id bigint NOT NULL,
    product_id bigint NOT NULL,
    stage bigint NOT NULL,
    file_name text NOT NULL,
    file_path text NOT NULL,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    doc_slot text,
    notes text,
    is_verified boolean DEFAULT false,
    verified_at timestamp with time zone,
    expires_at timestamp with time zone
);


ALTER TABLE public.product_documents OWNER TO yakuza;

--
-- Name: product_documents_id_seq; Type: SEQUENCE; Schema: public; Owner: yakuza
--

CREATE SEQUENCE public.product_documents_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


ALTER SEQUENCE public.product_documents_id_seq OWNER TO yakuza;

--
-- Name: product_documents_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: yakuza
--

ALTER SEQUENCE public.product_documents_id_seq OWNED BY public.product_documents.id;


--
-- Name: product_intelligences; Type: TABLE; Schema: public; Owner: yakuza
--

CREATE TABLE public.product_intelligences (
    id bigint NOT NULL,
    product_id bigint,
    product_name text,
    hs_code text,
    origin_country text,
    destination_country text,
    import_duty_percent numeric,
    vat_percent numeric,
    anti_dumping_duty numeric,
    export_taxes numeric,
    prohibited_status text,
    free_trade_agreements jsonb,
    non_tariff_barriers jsonb,
    workflow_steps jsonb,
    identified_components jsonb,
    required_certificates jsonb,
    clearing_agencies jsonb,
    summary text,
    last_updated timestamp with time zone,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    deleted_at timestamp with time zone
);


ALTER TABLE public.product_intelligences OWNER TO yakuza;

--
-- Name: product_intelligences_id_seq; Type: SEQUENCE; Schema: public; Owner: yakuza
--

CREATE SEQUENCE public.product_intelligences_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


ALTER SEQUENCE public.product_intelligences_id_seq OWNER TO yakuza;

--
-- Name: product_intelligences_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: yakuza
--

ALTER SEQUENCE public.product_intelligences_id_seq OWNED BY public.product_intelligences.id;


--
-- Name: product_stage_histories; Type: TABLE; Schema: public; Owner: yakuza
--

CREATE TABLE public.product_stage_histories (
    id bigint NOT NULL,
    product_id bigint NOT NULL,
    stage_id bigint DEFAULT 1 NOT NULL,
    created_at timestamp with time zone
);


ALTER TABLE public.product_stage_histories OWNER TO yakuza;

--
-- Name: product_stage_histories_id_seq; Type: SEQUENCE; Schema: public; Owner: yakuza
--

CREATE SEQUENCE public.product_stage_histories_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


ALTER SEQUENCE public.product_stage_histories_id_seq OWNER TO yakuza;

--
-- Name: product_stage_histories_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: yakuza
--

ALTER SEQUENCE public.product_stage_histories_id_seq OWNED BY public.product_stage_histories.id;


--
-- Name: sanctions_overrides; Type: TABLE; Schema: public; Owner: yakuza
--

CREATE TABLE public.sanctions_overrides (
    id bigint NOT NULL,
    public_id character varying(32),
    screening_log_id bigint NOT NULL,
    deal_id bigint,
    lead_id bigint,
    decision character varying(20) NOT NULL,
    reason text NOT NULL,
    reference_document text,
    override_by bigint NOT NULL,
    override_at timestamp with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    deleted_at timestamp with time zone
);


ALTER TABLE public.sanctions_overrides OWNER TO yakuza;

--
-- Name: sanctions_overrides_id_seq; Type: SEQUENCE; Schema: public; Owner: yakuza
--

CREATE SEQUENCE public.sanctions_overrides_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


ALTER SEQUENCE public.sanctions_overrides_id_seq OWNER TO yakuza;

--
-- Name: sanctions_overrides_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: yakuza
--

ALTER SEQUENCE public.sanctions_overrides_id_seq OWNED BY public.sanctions_overrides.id;


--
-- Name: sanctions_screening_logs; Type: TABLE; Schema: public; Owner: yakuza
--

CREATE TABLE public.sanctions_screening_logs (
    id bigint NOT NULL,
    public_id character varying(32),
    deal_id bigint,
    lead_id bigint,
    entity_name text NOT NULL,
    entity_type character varying(20) NOT NULL,
    result character varying(20) NOT NULL,
    score numeric(5,4),
    matched_caption text,
    matched_id text,
    matched_datasets jsonb,
    matched_aliases jsonb,
    matched_countries jsonb,
    matched_programs jsonb,
    triggered_alias text,
    screened_at timestamp with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    screened_by_user bigint,
    trigger_event character varying(50) NOT NULL,
    is_latest boolean DEFAULT true NOT NULL,
    red_flag_patterns jsonb DEFAULT '[]'::jsonb,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    deleted_at timestamp with time zone,
    osint_result jsonb,
    status_change character varying(20),
    delisting_reason_hint text
);


ALTER TABLE public.sanctions_screening_logs OWNER TO yakuza;

--
-- Name: sanctions_screening_logs_id_seq; Type: SEQUENCE; Schema: public; Owner: yakuza
--

CREATE SEQUENCE public.sanctions_screening_logs_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


ALTER SEQUENCE public.sanctions_screening_logs_id_seq OWNER TO yakuza;

--
-- Name: sanctions_screening_logs_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: yakuza
--

ALTER SEQUENCE public.sanctions_screening_logs_id_seq OWNED BY public.sanctions_screening_logs.id;


--
-- Name: scos; Type: TABLE; Schema: public; Owner: yakuza
--

CREATE TABLE public.scos (
    id bigint NOT NULL,
    lead_id bigint NOT NULL,
    price numeric NOT NULL,
    timeline_days bigint NOT NULL,
    file_url text NOT NULL,
    created_at timestamp with time zone,
    updated_at timestamp with time zone
);


ALTER TABLE public.scos OWNER TO yakuza;

--
-- Name: scos_id_seq; Type: SEQUENCE; Schema: public; Owner: yakuza
--

CREATE SEQUENCE public.scos_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


ALTER SEQUENCE public.scos_id_seq OWNER TO yakuza;

--
-- Name: scos_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: yakuza
--

ALTER SEQUENCE public.scos_id_seq OWNED BY public.scos.id;


--
-- Name: scraper_runs; Type: TABLE; Schema: public; Owner: yakuza
--

CREATE TABLE public.scraper_runs (
    id bigint NOT NULL,
    started_at timestamp with time zone,
    completed_at timestamp with time zone,
    trigger_type text,
    countries_processed bigint,
    changes_detected bigint,
    error_log text,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    deleted_at timestamp with time zone
);


ALTER TABLE public.scraper_runs OWNER TO yakuza;

--
-- Name: scraper_runs_id_seq; Type: SEQUENCE; Schema: public; Owner: yakuza
--

CREATE SEQUENCE public.scraper_runs_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


ALTER SEQUENCE public.scraper_runs_id_seq OWNER TO yakuza;

--
-- Name: scraper_runs_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: yakuza
--

ALTER SEQUENCE public.scraper_runs_id_seq OWNED BY public.scraper_runs.id;


--
-- Name: shipment_containers; Type: TABLE; Schema: public; Owner: yakuza
--

CREATE TABLE public.shipment_containers (
    id bigint NOT NULL,
    shipment_id bigint NOT NULL,
    container_no character varying(50) NOT NULL,
    external_id character varying(100),
    equipment_type character varying(50),
    equipment_length bigint,
    weight_lbs bigint,
    current_milestone character varying(50),
    created_at timestamp with time zone,
    updated_at timestamp with time zone
);


ALTER TABLE public.shipment_containers OWNER TO yakuza;

--
-- Name: shipment_containers_id_seq; Type: SEQUENCE; Schema: public; Owner: yakuza
--

CREATE SEQUENCE public.shipment_containers_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


ALTER SEQUENCE public.shipment_containers_id_seq OWNER TO yakuza;

--
-- Name: shipment_containers_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: yakuza
--

ALTER SEQUENCE public.shipment_containers_id_seq OWNED BY public.shipment_containers.id;


--
-- Name: shipment_events; Type: TABLE; Schema: public; Owner: yakuza
--

CREATE TABLE public.shipment_events (
    id bigint NOT NULL,
    shipment_id bigint NOT NULL,
    event_code character varying(50) NOT NULL,
    event_label character varying(200) NOT NULL,
    location character varying(300),
    occurred_at timestamp with time zone NOT NULL,
    raw_payload jsonb,
    created_at timestamp with time zone,
    container_id bigint,
    is_exception boolean DEFAULT false
);


ALTER TABLE public.shipment_events OWNER TO yakuza;

--
-- Name: shipment_events_id_seq; Type: SEQUENCE; Schema: public; Owner: yakuza
--

CREATE SEQUENCE public.shipment_events_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


ALTER SEQUENCE public.shipment_events_id_seq OWNER TO yakuza;

--
-- Name: shipment_events_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: yakuza
--

ALTER SEQUENCE public.shipment_events_id_seq OWNED BY public.shipment_events.id;


--
-- Name: shipment_track_points; Type: TABLE; Schema: public; Owner: yakuza
--

CREATE TABLE public.shipment_track_points (
    id bigint NOT NULL,
    shipment_id bigint NOT NULL,
    lat numeric(10,6) NOT NULL,
    lng numeric(10,6) NOT NULL,
    created_at timestamp with time zone NOT NULL
);


ALTER TABLE public.shipment_track_points OWNER TO yakuza;

--
-- Name: shipment_track_points_id_seq; Type: SEQUENCE; Schema: public; Owner: yakuza
--

CREATE SEQUENCE public.shipment_track_points_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


ALTER SEQUENCE public.shipment_track_points_id_seq OWNER TO yakuza;

--
-- Name: shipment_track_points_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: yakuza
--

ALTER SEQUENCE public.shipment_track_points_id_seq OWNED BY public.shipment_track_points.id;


--
-- Name: shipments; Type: TABLE; Schema: public; Owner: yakuza
--

CREATE TABLE public.shipments (
    id bigint NOT NULL,
    public_id character varying(32),
    firm_id bigint NOT NULL,
    product_id bigint,
    bl_number character varying(50) NOT NULL,
    carrier_scac character varying(10),
    carrier_name character varying(100),
    container_no character varying(50),
    vessel_name character varying(200),
    voyage_number character varying(50),
    origin_port character varying(200),
    dest_port character varying(200),
    current_milestone character varying(50) DEFAULT 'GATE_IN_POL'::character varying,
    last_free_day date,
    customs_status character varying(50) DEFAULT 'PENDING'::character varying,
    estimated_arrival timestamp with time zone,
    actual_arrival timestamp with time zone,
    t49_shipment_id character varying(100),
    webhook_active boolean DEFAULT false,
    last_synced_at timestamp with time zone,
    is_simulated boolean DEFAULT false,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    current_lat numeric(10,6),
    current_lng numeric(10,6),
    external_shipment_id character varying(100),
    vessel_imo character varying(50),
    vessel_mmsi character varying(50),
    departure_date timestamp with time zone,
    pol_name character varying(100),
    pod_name character varying(100),
    pol_lat numeric(10,6),
    pol_lng numeric(10,6),
    pod_lat numeric(10,6),
    pod_lng numeric(10,6),
    transport_mode character varying(20) DEFAULT 'OCEAN'::character varying,
    track_history jsonb,
    track_r2_key character varying(255)
);


ALTER TABLE public.shipments OWNER TO yakuza;

--
-- Name: shipments_id_seq; Type: SEQUENCE; Schema: public; Owner: yakuza
--

CREATE SEQUENCE public.shipments_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


ALTER SEQUENCE public.shipments_id_seq OWNER TO yakuza;

--
-- Name: shipments_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: yakuza
--

ALTER SEQUENCE public.shipments_id_seq OWNED BY public.shipments.id;


--
-- Name: system_settings; Type: TABLE; Schema: public; Owner: yakuza
--

CREATE TABLE public.system_settings (
    key character varying(100) NOT NULL,
    value text,
    updated_at timestamp with time zone
);


ALTER TABLE public.system_settings OWNER TO yakuza;

--
-- Name: users; Type: TABLE; Schema: public; Owner: yakuza
--

CREATE TABLE public.users (
    id bigint NOT NULL,
    role text NOT NULL,
    name text NOT NULL,
    email text NOT NULL,
    password_hash text NOT NULL,
    firm_id bigint,
    created_by_id bigint,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    deleted_at timestamp with time zone
);


ALTER TABLE public.users OWNER TO yakuza;

--
-- Name: users_id_seq; Type: SEQUENCE; Schema: public; Owner: yakuza
--

CREATE SEQUENCE public.users_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


ALTER SEQUENCE public.users_id_seq OWNER TO yakuza;

--
-- Name: users_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: yakuza
--

ALTER SEQUENCE public.users_id_seq OWNED BY public.users.id;


--
-- Name: compliance_certificates id; Type: DEFAULT; Schema: public; Owner: yakuza
--

ALTER TABLE ONLY public.compliance_certificates ALTER COLUMN id SET DEFAULT nextval('public.compliance_certificates_id_seq'::regclass);


--
-- Name: compliance_updates id; Type: DEFAULT; Schema: public; Owner: yakuza
--

ALTER TABLE ONLY public.compliance_updates ALTER COLUMN id SET DEFAULT nextval('public.compliance_updates_id_seq'::regclass);


--
-- Name: country_baselines id; Type: DEFAULT; Schema: public; Owner: yakuza
--

ALTER TABLE ONLY public.country_baselines ALTER COLUMN id SET DEFAULT nextval('public.country_baselines_id_seq'::regclass);


--
-- Name: deal_activities id; Type: DEFAULT; Schema: public; Owner: yakuza
--

ALTER TABLE ONLY public.deal_activities ALTER COLUMN id SET DEFAULT nextval('public.deal_activities_id_seq'::regclass);


--
-- Name: deal_costs id; Type: DEFAULT; Schema: public; Owner: yakuza
--

ALTER TABLE ONLY public.deal_costs ALTER COLUMN id SET DEFAULT nextval('public.deal_costs_id_seq'::regclass);


--
-- Name: deal_phase_confirmations id; Type: DEFAULT; Schema: public; Owner: yakuza
--

ALTER TABLE ONLY public.deal_phase_confirmations ALTER COLUMN id SET DEFAULT nextval('public.deal_phase_confirmations_id_seq'::regclass);


--
-- Name: document_sequences id; Type: DEFAULT; Schema: public; Owner: yakuza
--

ALTER TABLE ONLY public.document_sequences ALTER COLUMN id SET DEFAULT nextval('public.document_sequences_id_seq'::regclass);


--
-- Name: emergency_alerts id; Type: DEFAULT; Schema: public; Owner: yakuza
--

ALTER TABLE ONLY public.emergency_alerts ALTER COLUMN id SET DEFAULT nextval('public.emergency_alerts_id_seq'::regclass);


--
-- Name: firm_profiles id; Type: DEFAULT; Schema: public; Owner: yakuza
--

ALTER TABLE ONLY public.firm_profiles ALTER COLUMN id SET DEFAULT nextval('public.firm_profiles_id_seq'::regclass);


--
-- Name: generated_documents id; Type: DEFAULT; Schema: public; Owner: yakuza
--

ALTER TABLE ONLY public.generated_documents ALTER COLUMN id SET DEFAULT nextval('public.generated_documents_id_seq'::regclass);


--
-- Name: lc_compliance_records id; Type: DEFAULT; Schema: public; Owner: yakuza
--

ALTER TABLE ONLY public.lc_compliance_records ALTER COLUMN id SET DEFAULT nextval('public.lc_compliance_records_id_seq'::regclass);


--
-- Name: lead_products id; Type: DEFAULT; Schema: public; Owner: yakuza
--

ALTER TABLE ONLY public.lead_products ALTER COLUMN id SET DEFAULT nextval('public.lead_products_id_seq'::regclass);


--
-- Name: leads id; Type: DEFAULT; Schema: public; Owner: yakuza
--

ALTER TABLE ONLY public.leads ALTER COLUMN id SET DEFAULT nextval('public.leads_id_seq'::regclass);


--
-- Name: notifications id; Type: DEFAULT; Schema: public; Owner: yakuza
--

ALTER TABLE ONLY public.notifications ALTER COLUMN id SET DEFAULT nextval('public.notifications_id_seq'::regclass);


--
-- Name: ofac_delisting_events id; Type: DEFAULT; Schema: public; Owner: yakuza
--

ALTER TABLE ONLY public.ofac_delisting_events ALTER COLUMN id SET DEFAULT nextval('public.ofac_delisting_events_id_seq'::regclass);


--
-- Name: platform_histories id; Type: DEFAULT; Schema: public; Owner: yakuza
--

ALTER TABLE ONLY public.platform_histories ALTER COLUMN id SET DEFAULT nextval('public.platform_histories_id_seq'::regclass);


--
-- Name: product_archetypes id; Type: DEFAULT; Schema: public; Owner: yakuza
--

ALTER TABLE ONLY public.product_archetypes ALTER COLUMN id SET DEFAULT nextval('public.product_archetypes_id_seq'::regclass);


--
-- Name: product_documents id; Type: DEFAULT; Schema: public; Owner: yakuza
--

ALTER TABLE ONLY public.product_documents ALTER COLUMN id SET DEFAULT nextval('public.product_documents_id_seq'::regclass);


--
-- Name: product_intelligences id; Type: DEFAULT; Schema: public; Owner: yakuza
--

ALTER TABLE ONLY public.product_intelligences ALTER COLUMN id SET DEFAULT nextval('public.product_intelligences_id_seq'::regclass);


--
-- Name: product_stage_histories id; Type: DEFAULT; Schema: public; Owner: yakuza
--

ALTER TABLE ONLY public.product_stage_histories ALTER COLUMN id SET DEFAULT nextval('public.product_stage_histories_id_seq'::regclass);


--
-- Name: sanctions_overrides id; Type: DEFAULT; Schema: public; Owner: yakuza
--

ALTER TABLE ONLY public.sanctions_overrides ALTER COLUMN id SET DEFAULT nextval('public.sanctions_overrides_id_seq'::regclass);


--
-- Name: sanctions_screening_logs id; Type: DEFAULT; Schema: public; Owner: yakuza
--

ALTER TABLE ONLY public.sanctions_screening_logs ALTER COLUMN id SET DEFAULT nextval('public.sanctions_screening_logs_id_seq'::regclass);


--
-- Name: scos id; Type: DEFAULT; Schema: public; Owner: yakuza
--

ALTER TABLE ONLY public.scos ALTER COLUMN id SET DEFAULT nextval('public.scos_id_seq'::regclass);


--
-- Name: scraper_runs id; Type: DEFAULT; Schema: public; Owner: yakuza
--

ALTER TABLE ONLY public.scraper_runs ALTER COLUMN id SET DEFAULT nextval('public.scraper_runs_id_seq'::regclass);


--
-- Name: shipment_containers id; Type: DEFAULT; Schema: public; Owner: yakuza
--

ALTER TABLE ONLY public.shipment_containers ALTER COLUMN id SET DEFAULT nextval('public.shipment_containers_id_seq'::regclass);


--
-- Name: shipment_events id; Type: DEFAULT; Schema: public; Owner: yakuza
--

ALTER TABLE ONLY public.shipment_events ALTER COLUMN id SET DEFAULT nextval('public.shipment_events_id_seq'::regclass);


--
-- Name: shipment_track_points id; Type: DEFAULT; Schema: public; Owner: yakuza
--

ALTER TABLE ONLY public.shipment_track_points ALTER COLUMN id SET DEFAULT nextval('public.shipment_track_points_id_seq'::regclass);


--
-- Name: shipments id; Type: DEFAULT; Schema: public; Owner: yakuza
--

ALTER TABLE ONLY public.shipments ALTER COLUMN id SET DEFAULT nextval('public.shipments_id_seq'::regclass);


--
-- Name: users id; Type: DEFAULT; Schema: public; Owner: yakuza
--

ALTER TABLE ONLY public.users ALTER COLUMN id SET DEFAULT nextval('public.users_id_seq'::regclass);


--
-- Name: compliance_certificates compliance_certificates_pkey; Type: CONSTRAINT; Schema: public; Owner: yakuza
--

ALTER TABLE ONLY public.compliance_certificates
    ADD CONSTRAINT compliance_certificates_pkey PRIMARY KEY (id);


--
-- Name: compliance_updates compliance_updates_pkey; Type: CONSTRAINT; Schema: public; Owner: yakuza
--

ALTER TABLE ONLY public.compliance_updates
    ADD CONSTRAINT compliance_updates_pkey PRIMARY KEY (id);


--
-- Name: country_baselines country_baselines_pkey; Type: CONSTRAINT; Schema: public; Owner: yakuza
--

ALTER TABLE ONLY public.country_baselines
    ADD CONSTRAINT country_baselines_pkey PRIMARY KEY (id);


--
-- Name: deal_activities deal_activities_pkey; Type: CONSTRAINT; Schema: public; Owner: yakuza
--

ALTER TABLE ONLY public.deal_activities
    ADD CONSTRAINT deal_activities_pkey PRIMARY KEY (id);


--
-- Name: deal_costs deal_costs_pkey; Type: CONSTRAINT; Schema: public; Owner: yakuza
--

ALTER TABLE ONLY public.deal_costs
    ADD CONSTRAINT deal_costs_pkey PRIMARY KEY (id);


--
-- Name: deal_phase_confirmations deal_phase_confirmations_pkey; Type: CONSTRAINT; Schema: public; Owner: yakuza
--

ALTER TABLE ONLY public.deal_phase_confirmations
    ADD CONSTRAINT deal_phase_confirmations_pkey PRIMARY KEY (id);


--
-- Name: document_sequences document_sequences_pkey; Type: CONSTRAINT; Schema: public; Owner: yakuza
--

ALTER TABLE ONLY public.document_sequences
    ADD CONSTRAINT document_sequences_pkey PRIMARY KEY (id);


--
-- Name: emergency_alerts emergency_alerts_pkey; Type: CONSTRAINT; Schema: public; Owner: yakuza
--

ALTER TABLE ONLY public.emergency_alerts
    ADD CONSTRAINT emergency_alerts_pkey PRIMARY KEY (id);


--
-- Name: firm_profiles firm_profiles_pkey; Type: CONSTRAINT; Schema: public; Owner: yakuza
--

ALTER TABLE ONLY public.firm_profiles
    ADD CONSTRAINT firm_profiles_pkey PRIMARY KEY (id);


--
-- Name: generated_documents generated_documents_pkey; Type: CONSTRAINT; Schema: public; Owner: yakuza
--

ALTER TABLE ONLY public.generated_documents
    ADD CONSTRAINT generated_documents_pkey PRIMARY KEY (id);


--
-- Name: lc_compliance_records lc_compliance_records_pkey; Type: CONSTRAINT; Schema: public; Owner: yakuza
--

ALTER TABLE ONLY public.lc_compliance_records
    ADD CONSTRAINT lc_compliance_records_pkey PRIMARY KEY (id);


--
-- Name: lead_products lead_products_pkey; Type: CONSTRAINT; Schema: public; Owner: yakuza
--

ALTER TABLE ONLY public.lead_products
    ADD CONSTRAINT lead_products_pkey PRIMARY KEY (id);


--
-- Name: leads leads_pkey; Type: CONSTRAINT; Schema: public; Owner: yakuza
--

ALTER TABLE ONLY public.leads
    ADD CONSTRAINT leads_pkey PRIMARY KEY (id);


--
-- Name: notifications notifications_pkey; Type: CONSTRAINT; Schema: public; Owner: yakuza
--

ALTER TABLE ONLY public.notifications
    ADD CONSTRAINT notifications_pkey PRIMARY KEY (id);


--
-- Name: ofac_delisting_events ofac_delisting_events_pkey; Type: CONSTRAINT; Schema: public; Owner: yakuza
--

ALTER TABLE ONLY public.ofac_delisting_events
    ADD CONSTRAINT ofac_delisting_events_pkey PRIMARY KEY (id);


--
-- Name: platform_histories platform_histories_pkey; Type: CONSTRAINT; Schema: public; Owner: yakuza
--

ALTER TABLE ONLY public.platform_histories
    ADD CONSTRAINT platform_histories_pkey PRIMARY KEY (id);


--
-- Name: product_archetypes product_archetypes_pkey; Type: CONSTRAINT; Schema: public; Owner: yakuza
--

ALTER TABLE ONLY public.product_archetypes
    ADD CONSTRAINT product_archetypes_pkey PRIMARY KEY (id);


--
-- Name: product_documents product_documents_pkey; Type: CONSTRAINT; Schema: public; Owner: yakuza
--

ALTER TABLE ONLY public.product_documents
    ADD CONSTRAINT product_documents_pkey PRIMARY KEY (id);


--
-- Name: product_intelligences product_intelligences_pkey; Type: CONSTRAINT; Schema: public; Owner: yakuza
--

ALTER TABLE ONLY public.product_intelligences
    ADD CONSTRAINT product_intelligences_pkey PRIMARY KEY (id);


--
-- Name: product_stage_histories product_stage_histories_pkey; Type: CONSTRAINT; Schema: public; Owner: yakuza
--

ALTER TABLE ONLY public.product_stage_histories
    ADD CONSTRAINT product_stage_histories_pkey PRIMARY KEY (id);


--
-- Name: sanctions_overrides sanctions_overrides_pkey; Type: CONSTRAINT; Schema: public; Owner: yakuza
--

ALTER TABLE ONLY public.sanctions_overrides
    ADD CONSTRAINT sanctions_overrides_pkey PRIMARY KEY (id);


--
-- Name: sanctions_screening_logs sanctions_screening_logs_pkey; Type: CONSTRAINT; Schema: public; Owner: yakuza
--

ALTER TABLE ONLY public.sanctions_screening_logs
    ADD CONSTRAINT sanctions_screening_logs_pkey PRIMARY KEY (id);


--
-- Name: scos scos_pkey; Type: CONSTRAINT; Schema: public; Owner: yakuza
--

ALTER TABLE ONLY public.scos
    ADD CONSTRAINT scos_pkey PRIMARY KEY (id);


--
-- Name: scraper_runs scraper_runs_pkey; Type: CONSTRAINT; Schema: public; Owner: yakuza
--

ALTER TABLE ONLY public.scraper_runs
    ADD CONSTRAINT scraper_runs_pkey PRIMARY KEY (id);


--
-- Name: shipment_containers shipment_containers_pkey; Type: CONSTRAINT; Schema: public; Owner: yakuza
--

ALTER TABLE ONLY public.shipment_containers
    ADD CONSTRAINT shipment_containers_pkey PRIMARY KEY (id);


--
-- Name: shipment_events shipment_events_pkey; Type: CONSTRAINT; Schema: public; Owner: yakuza
--

ALTER TABLE ONLY public.shipment_events
    ADD CONSTRAINT shipment_events_pkey PRIMARY KEY (id);


--
-- Name: shipment_track_points shipment_track_points_pkey; Type: CONSTRAINT; Schema: public; Owner: yakuza
--

ALTER TABLE ONLY public.shipment_track_points
    ADD CONSTRAINT shipment_track_points_pkey PRIMARY KEY (id);


--
-- Name: shipments shipments_pkey; Type: CONSTRAINT; Schema: public; Owner: yakuza
--

ALTER TABLE ONLY public.shipments
    ADD CONSTRAINT shipments_pkey PRIMARY KEY (id);


--
-- Name: system_settings system_settings_pkey; Type: CONSTRAINT; Schema: public; Owner: yakuza
--

ALTER TABLE ONLY public.system_settings
    ADD CONSTRAINT system_settings_pkey PRIMARY KEY (key);


--
-- Name: users uni_users_email; Type: CONSTRAINT; Schema: public; Owner: yakuza
--

ALTER TABLE ONLY public.users
    ADD CONSTRAINT uni_users_email UNIQUE (email);


--
-- Name: users users_pkey; Type: CONSTRAINT; Schema: public; Owner: yakuza
--

ALTER TABLE ONLY public.users
    ADD CONSTRAINT users_pkey PRIMARY KEY (id);


--
-- Name: idx_active_docs; Type: INDEX; Schema: public; Owner: yakuza
--

CREATE INDEX idx_active_docs ON public.generated_documents USING btree (product_id, doc_type, version DESC) WHERE (status = ANY (ARRAY['draft'::text, 'finalized'::text]));


--
-- Name: idx_compliance_certificates_deal_id; Type: INDEX; Schema: public; Owner: yakuza
--

CREATE INDEX idx_compliance_certificates_deal_id ON public.compliance_certificates USING btree (deal_id);


--
-- Name: idx_compliance_certificates_deleted_at; Type: INDEX; Schema: public; Owner: yakuza
--

CREATE INDEX idx_compliance_certificates_deleted_at ON public.compliance_certificates USING btree (deleted_at);


--
-- Name: idx_compliance_certificates_lead_id; Type: INDEX; Schema: public; Owner: yakuza
--

CREATE INDEX idx_compliance_certificates_lead_id ON public.compliance_certificates USING btree (lead_id);


--
-- Name: idx_compliance_certificates_public_id; Type: INDEX; Schema: public; Owner: yakuza
--

CREATE UNIQUE INDEX idx_compliance_certificates_public_id ON public.compliance_certificates USING btree (public_id);


--
-- Name: idx_compliance_updates_deleted_at; Type: INDEX; Schema: public; Owner: yakuza
--

CREATE INDEX idx_compliance_updates_deleted_at ON public.compliance_updates USING btree (deleted_at);


--
-- Name: idx_compliance_updates_destination_country; Type: INDEX; Schema: public; Owner: yakuza
--

CREATE INDEX idx_compliance_updates_destination_country ON public.compliance_updates USING btree (destination_country);


--
-- Name: idx_compliance_updates_hs_code_prefix; Type: INDEX; Schema: public; Owner: yakuza
--

CREATE INDEX idx_compliance_updates_hs_code_prefix ON public.compliance_updates USING btree (hs_code_prefix);


--
-- Name: idx_container_shipment; Type: INDEX; Schema: public; Owner: yakuza
--

CREATE UNIQUE INDEX idx_container_shipment ON public.shipment_containers USING btree (shipment_id, container_no);


--
-- Name: idx_country_baselines_country_code; Type: INDEX; Schema: public; Owner: yakuza
--

CREATE UNIQUE INDEX idx_country_baselines_country_code ON public.country_baselines USING btree (country_code);


--
-- Name: idx_country_baselines_deleted_at; Type: INDEX; Schema: public; Owner: yakuza
--

CREATE INDEX idx_country_baselines_deleted_at ON public.country_baselines USING btree (deleted_at);


--
-- Name: idx_deal_activities_product_id; Type: INDEX; Schema: public; Owner: yakuza
--

CREATE INDEX idx_deal_activities_product_id ON public.deal_activities USING btree (product_id);


--
-- Name: idx_deal_costs_deleted_at; Type: INDEX; Schema: public; Owner: yakuza
--

CREATE INDEX idx_deal_costs_deleted_at ON public.deal_costs USING btree (deleted_at);


--
-- Name: idx_deal_costs_product_id; Type: INDEX; Schema: public; Owner: yakuza
--

CREATE UNIQUE INDEX idx_deal_costs_product_id ON public.deal_costs USING btree (product_id);


--
-- Name: idx_deal_phase_confirmations_confirmation_key; Type: INDEX; Schema: public; Owner: yakuza
--

CREATE INDEX idx_deal_phase_confirmations_confirmation_key ON public.deal_phase_confirmations USING btree (confirmation_key);


--
-- Name: idx_deal_phase_confirmations_phase_number; Type: INDEX; Schema: public; Owner: yakuza
--

CREATE INDEX idx_deal_phase_confirmations_phase_number ON public.deal_phase_confirmations USING btree (phase_number);


--
-- Name: idx_deal_phase_confirmations_product_id; Type: INDEX; Schema: public; Owner: yakuza
--

CREATE INDEX idx_deal_phase_confirmations_product_id ON public.deal_phase_confirmations USING btree (product_id);


--
-- Name: idx_document_sequences_deleted_at; Type: INDEX; Schema: public; Owner: yakuza
--

CREATE INDEX idx_document_sequences_deleted_at ON public.document_sequences USING btree (deleted_at);


--
-- Name: idx_emergency_alerts_country; Type: INDEX; Schema: public; Owner: yakuza
--

CREATE INDEX idx_emergency_alerts_country ON public.emergency_alerts USING btree (country);


--
-- Name: idx_emergency_alerts_deleted_at; Type: INDEX; Schema: public; Owner: yakuza
--

CREATE INDEX idx_emergency_alerts_deleted_at ON public.emergency_alerts USING btree (deleted_at);


--
-- Name: idx_emergency_alerts_is_active; Type: INDEX; Schema: public; Owner: yakuza
--

CREATE INDEX idx_emergency_alerts_is_active ON public.emergency_alerts USING btree (is_active);


--
-- Name: idx_events_shipment_time; Type: INDEX; Schema: public; Owner: yakuza
--

CREATE INDEX idx_events_shipment_time ON public.shipment_events USING btree (shipment_id, occurred_at DESC);


--
-- Name: idx_firm_doctype; Type: INDEX; Schema: public; Owner: yakuza
--

CREATE UNIQUE INDEX idx_firm_doctype ON public.document_sequences USING btree (firm_id, doc_type);


--
-- Name: idx_firm_profiles_deleted_at; Type: INDEX; Schema: public; Owner: yakuza
--

CREATE INDEX idx_firm_profiles_deleted_at ON public.firm_profiles USING btree (deleted_at);


--
-- Name: idx_firm_profiles_user_id; Type: INDEX; Schema: public; Owner: yakuza
--

CREATE UNIQUE INDEX idx_firm_profiles_user_id ON public.firm_profiles USING btree (user_id);


--
-- Name: idx_generated_documents_deleted_at; Type: INDEX; Schema: public; Owner: yakuza
--

CREATE INDEX idx_generated_documents_deleted_at ON public.generated_documents USING btree (deleted_at);


--
-- Name: idx_generated_documents_product_id; Type: INDEX; Schema: public; Owner: yakuza
--

CREATE INDEX idx_generated_documents_product_id ON public.generated_documents USING btree (product_id);


--
-- Name: idx_hash_update; Type: INDEX; Schema: public; Owner: yakuza
--

CREATE UNIQUE INDEX idx_hash_update ON public.compliance_updates USING btree (content_hash);


--
-- Name: idx_hs_country; Type: INDEX; Schema: public; Owner: yakuza
--

CREATE UNIQUE INDEX idx_hs_country ON public.product_archetypes USING btree (hs_code_prefix, destination_country);


--
-- Name: idx_lc_compliance_records_deleted_at; Type: INDEX; Schema: public; Owner: yakuza
--

CREATE INDEX idx_lc_compliance_records_deleted_at ON public.lc_compliance_records USING btree (deleted_at);


--
-- Name: idx_lc_compliance_records_product_id; Type: INDEX; Schema: public; Owner: yakuza
--

CREATE UNIQUE INDEX idx_lc_compliance_records_product_id ON public.lc_compliance_records USING btree (product_id);


--
-- Name: idx_lead_products_data_pack_token; Type: INDEX; Schema: public; Owner: yakuza
--

CREATE UNIQUE INDEX idx_lead_products_data_pack_token ON public.lead_products USING btree (data_pack_token);


--
-- Name: idx_lead_products_deleted_at; Type: INDEX; Schema: public; Owner: yakuza
--

CREATE INDEX idx_lead_products_deleted_at ON public.lead_products USING btree (deleted_at);


--
-- Name: idx_lead_products_public_id; Type: INDEX; Schema: public; Owner: yakuza
--

CREATE UNIQUE INDEX idx_lead_products_public_id ON public.lead_products USING btree (public_id);


--
-- Name: idx_lead_products_share_token; Type: INDEX; Schema: public; Owner: yakuza
--

CREATE UNIQUE INDEX idx_lead_products_share_token ON public.lead_products USING btree (share_token);


--
-- Name: idx_leads_deleted_at; Type: INDEX; Schema: public; Owner: yakuza
--

CREATE INDEX idx_leads_deleted_at ON public.leads USING btree (deleted_at);


--
-- Name: idx_leads_firm_id; Type: INDEX; Schema: public; Owner: yakuza
--

CREATE INDEX idx_leads_firm_id ON public.leads USING btree (firm_id);


--
-- Name: idx_leads_public_id; Type: INDEX; Schema: public; Owner: yakuza
--

CREATE UNIQUE INDEX idx_leads_public_id ON public.leads USING btree (public_id);


--
-- Name: idx_notifications_deleted_at; Type: INDEX; Schema: public; Owner: yakuza
--

CREATE INDEX idx_notifications_deleted_at ON public.notifications USING btree (deleted_at);


--
-- Name: idx_notifications_firm_id; Type: INDEX; Schema: public; Owner: yakuza
--

CREATE INDEX idx_notifications_firm_id ON public.notifications USING btree (firm_id);


--
-- Name: idx_notifications_user_id; Type: INDEX; Schema: public; Owner: yakuza
--

CREATE INDEX idx_notifications_user_id ON public.notifications USING btree (user_id);


--
-- Name: idx_ofac_delisting_events_deleted_at; Type: INDEX; Schema: public; Owner: yakuza
--

CREATE INDEX idx_ofac_delisting_events_deleted_at ON public.ofac_delisting_events USING btree (deleted_at);


--
-- Name: idx_ofac_delisting_events_source_document_id; Type: INDEX; Schema: public; Owner: yakuza
--

CREATE INDEX idx_ofac_delisting_events_source_document_id ON public.ofac_delisting_events USING btree (source_document_id);


--
-- Name: idx_product_archetypes_deleted_at; Type: INDEX; Schema: public; Owner: yakuza
--

CREATE INDEX idx_product_archetypes_deleted_at ON public.product_archetypes USING btree (deleted_at);


--
-- Name: idx_product_archetypes_parent_id; Type: INDEX; Schema: public; Owner: yakuza
--

CREATE INDEX idx_product_archetypes_parent_id ON public.product_archetypes USING btree (parent_id);


--
-- Name: idx_product_intelligences_deleted_at; Type: INDEX; Schema: public; Owner: yakuza
--

CREATE INDEX idx_product_intelligences_deleted_at ON public.product_intelligences USING btree (deleted_at);


--
-- Name: idx_product_intelligences_product_id; Type: INDEX; Schema: public; Owner: yakuza
--

CREATE INDEX idx_product_intelligences_product_id ON public.product_intelligences USING btree (product_id);


--
-- Name: idx_product_stage_histories_product_id; Type: INDEX; Schema: public; Owner: yakuza
--

CREATE INDEX idx_product_stage_histories_product_id ON public.product_stage_histories USING btree (product_id);


--
-- Name: idx_sanctions_overrides_deal_id; Type: INDEX; Schema: public; Owner: yakuza
--

CREATE INDEX idx_sanctions_overrides_deal_id ON public.sanctions_overrides USING btree (deal_id);


--
-- Name: idx_sanctions_overrides_deleted_at; Type: INDEX; Schema: public; Owner: yakuza
--

CREATE INDEX idx_sanctions_overrides_deleted_at ON public.sanctions_overrides USING btree (deleted_at);


--
-- Name: idx_sanctions_overrides_lead_id; Type: INDEX; Schema: public; Owner: yakuza
--

CREATE INDEX idx_sanctions_overrides_lead_id ON public.sanctions_overrides USING btree (lead_id);


--
-- Name: idx_sanctions_overrides_public_id; Type: INDEX; Schema: public; Owner: yakuza
--

CREATE UNIQUE INDEX idx_sanctions_overrides_public_id ON public.sanctions_overrides USING btree (public_id);


--
-- Name: idx_sanctions_overrides_screening_log_id; Type: INDEX; Schema: public; Owner: yakuza
--

CREATE UNIQUE INDEX idx_sanctions_overrides_screening_log_id ON public.sanctions_overrides USING btree (screening_log_id);


--
-- Name: idx_sanctions_screening_logs_deal_id; Type: INDEX; Schema: public; Owner: yakuza
--

CREATE INDEX idx_sanctions_screening_logs_deal_id ON public.sanctions_screening_logs USING btree (deal_id);


--
-- Name: idx_sanctions_screening_logs_deleted_at; Type: INDEX; Schema: public; Owner: yakuza
--

CREATE INDEX idx_sanctions_screening_logs_deleted_at ON public.sanctions_screening_logs USING btree (deleted_at);


--
-- Name: idx_sanctions_screening_logs_lead_id; Type: INDEX; Schema: public; Owner: yakuza
--

CREATE INDEX idx_sanctions_screening_logs_lead_id ON public.sanctions_screening_logs USING btree (lead_id);


--
-- Name: idx_sanctions_screening_logs_public_id; Type: INDEX; Schema: public; Owner: yakuza
--

CREATE UNIQUE INDEX idx_sanctions_screening_logs_public_id ON public.sanctions_screening_logs USING btree (public_id);


--
-- Name: idx_sanctions_screening_logs_result; Type: INDEX; Schema: public; Owner: yakuza
--

CREATE INDEX idx_sanctions_screening_logs_result ON public.sanctions_screening_logs USING btree (result);


--
-- Name: idx_scraper_runs_deleted_at; Type: INDEX; Schema: public; Owner: yakuza
--

CREATE INDEX idx_scraper_runs_deleted_at ON public.scraper_runs USING btree (deleted_at);


--
-- Name: idx_shipment_events_container_id; Type: INDEX; Schema: public; Owner: yakuza
--

CREATE INDEX idx_shipment_events_container_id ON public.shipment_events USING btree (container_id);


--
-- Name: idx_shipments_firm_bl; Type: INDEX; Schema: public; Owner: yakuza
--

CREATE INDEX idx_shipments_firm_bl ON public.shipments USING btree (firm_id, bl_number);


--
-- Name: idx_shipments_firm_id; Type: INDEX; Schema: public; Owner: yakuza
--

CREATE INDEX idx_shipments_firm_id ON public.shipments USING btree (firm_id);


--
-- Name: idx_shipments_last_free_day; Type: INDEX; Schema: public; Owner: yakuza
--

CREATE INDEX idx_shipments_last_free_day ON public.shipments USING btree (last_free_day);


--
-- Name: idx_shipments_lfd_alert; Type: INDEX; Schema: public; Owner: yakuza
--

CREATE INDEX idx_shipments_lfd_alert ON public.shipments USING btree (last_free_day) WHERE ((last_free_day IS NOT NULL) AND ((current_milestone)::text <> ALL ((ARRAY['GATE_OUT_POD'::character varying, 'EMPTY_IN'::character varying])::text[])));


--
-- Name: idx_shipments_product; Type: INDEX; Schema: public; Owner: yakuza
--

CREATE INDEX idx_shipments_product ON public.shipments USING btree (product_id) WHERE (product_id IS NOT NULL);


--
-- Name: idx_shipments_product_id; Type: INDEX; Schema: public; Owner: yakuza
--

CREATE INDEX idx_shipments_product_id ON public.shipments USING btree (product_id);


--
-- Name: idx_shipments_public_id; Type: INDEX; Schema: public; Owner: yakuza
--

CREATE UNIQUE INDEX idx_shipments_public_id ON public.shipments USING btree (public_id);


--
-- Name: idx_track_shipment_time; Type: INDEX; Schema: public; Owner: yakuza
--

CREATE INDEX idx_track_shipment_time ON public.shipment_track_points USING btree (shipment_id, created_at);


--
-- Name: idx_users_deleted_at; Type: INDEX; Schema: public; Owner: yakuza
--

CREATE INDEX idx_users_deleted_at ON public.users USING btree (deleted_at);


--
-- Name: compliance_certificates fk_compliance_certificates_user; Type: FK CONSTRAINT; Schema: public; Owner: yakuza
--

ALTER TABLE ONLY public.compliance_certificates
    ADD CONSTRAINT fk_compliance_certificates_user FOREIGN KEY (generated_by) REFERENCES public.users(id);


--
-- Name: compliance_updates fk_compliance_updates_reviewed_by; Type: FK CONSTRAINT; Schema: public; Owner: yakuza
--

ALTER TABLE ONLY public.compliance_updates
    ADD CONSTRAINT fk_compliance_updates_reviewed_by FOREIGN KEY (reviewed_by_id) REFERENCES public.users(id);


--
-- Name: deal_activities fk_lead_products_activities; Type: FK CONSTRAINT; Schema: public; Owner: yakuza
--

ALTER TABLE ONLY public.deal_activities
    ADD CONSTRAINT fk_lead_products_activities FOREIGN KEY (product_id) REFERENCES public.lead_products(id);


--
-- Name: deal_costs fk_lead_products_costs; Type: FK CONSTRAINT; Schema: public; Owner: yakuza
--

ALTER TABLE ONLY public.deal_costs
    ADD CONSTRAINT fk_lead_products_costs FOREIGN KEY (product_id) REFERENCES public.lead_products(id);


--
-- Name: product_documents fk_lead_products_documents; Type: FK CONSTRAINT; Schema: public; Owner: yakuza
--

ALTER TABLE ONLY public.product_documents
    ADD CONSTRAINT fk_lead_products_documents FOREIGN KEY (product_id) REFERENCES public.lead_products(id);


--
-- Name: lc_compliance_records fk_lead_products_lc_compliance_record; Type: FK CONSTRAINT; Schema: public; Owner: yakuza
--

ALTER TABLE ONLY public.lc_compliance_records
    ADD CONSTRAINT fk_lead_products_lc_compliance_record FOREIGN KEY (product_id) REFERENCES public.lead_products(id);


--
-- Name: product_stage_histories fk_lead_products_stage_history; Type: FK CONSTRAINT; Schema: public; Owner: yakuza
--

ALTER TABLE ONLY public.product_stage_histories
    ADD CONSTRAINT fk_lead_products_stage_history FOREIGN KEY (product_id) REFERENCES public.lead_products(id);


--
-- Name: platform_histories fk_leads_platform_history; Type: FK CONSTRAINT; Schema: public; Owner: yakuza
--

ALTER TABLE ONLY public.platform_histories
    ADD CONSTRAINT fk_leads_platform_history FOREIGN KEY (lead_id) REFERENCES public.leads(id) ON UPDATE CASCADE ON DELETE CASCADE;


--
-- Name: lead_products fk_leads_products; Type: FK CONSTRAINT; Schema: public; Owner: yakuza
--

ALTER TABLE ONLY public.lead_products
    ADD CONSTRAINT fk_leads_products FOREIGN KEY (lead_id) REFERENCES public.leads(id) ON UPDATE CASCADE ON DELETE CASCADE;


--
-- Name: scos fk_leads_sc_os; Type: FK CONSTRAINT; Schema: public; Owner: yakuza
--

ALTER TABLE ONLY public.scos
    ADD CONSTRAINT fk_leads_sc_os FOREIGN KEY (lead_id) REFERENCES public.leads(id) ON UPDATE CASCADE ON DELETE CASCADE;


--
-- Name: product_archetypes fk_product_archetypes_children; Type: FK CONSTRAINT; Schema: public; Owner: yakuza
--

ALTER TABLE ONLY public.product_archetypes
    ADD CONSTRAINT fk_product_archetypes_children FOREIGN KEY (parent_id) REFERENCES public.product_archetypes(id);


--
-- Name: sanctions_overrides fk_sanctions_overrides_user; Type: FK CONSTRAINT; Schema: public; Owner: yakuza
--

ALTER TABLE ONLY public.sanctions_overrides
    ADD CONSTRAINT fk_sanctions_overrides_user FOREIGN KEY (override_by) REFERENCES public.users(id);


--
-- Name: shipment_containers fk_shipments_containers; Type: FK CONSTRAINT; Schema: public; Owner: yakuza
--

ALTER TABLE ONLY public.shipment_containers
    ADD CONSTRAINT fk_shipments_containers FOREIGN KEY (shipment_id) REFERENCES public.shipments(id);


--
-- Name: shipment_events fk_shipments_events; Type: FK CONSTRAINT; Schema: public; Owner: yakuza
--

ALTER TABLE ONLY public.shipment_events
    ADD CONSTRAINT fk_shipments_events FOREIGN KEY (shipment_id) REFERENCES public.shipments(id) ON DELETE CASCADE;


--
-- Name: leads fk_users_leads; Type: FK CONSTRAINT; Schema: public; Owner: yakuza
--

ALTER TABLE ONLY public.leads
    ADD CONSTRAINT fk_users_leads FOREIGN KEY (user_id) REFERENCES public.users(id);


--
-- PostgreSQL database dump complete
--



CREATE TABLE public.audit_logs (
    id integer NOT NULL,
    user_id integer NOT NULL,
    firm_id integer,
    role text NOT NULL,
    action text NOT NULL,
    resource_type text NOT NULL,
    resource_id text,
    method text NOT NULL,
    path text NOT NULL,
    status_code integer NOT NULL,
    client_ip text NOT NULL,
    created_at timestamp with time zone NOT NULL
);

CREATE SEQUENCE public.audit_logs_id_seq
    AS integer
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

ALTER SEQUENCE public.audit_logs_id_seq OWNED BY public.audit_logs.id;
ALTER TABLE ONLY public.audit_logs ALTER COLUMN id SET DEFAULT nextval('public.audit_logs_id_seq'::regclass);
ALTER TABLE ONLY public.audit_logs ADD CONSTRAINT audit_logs_pkey PRIMARY KEY (id);

CREATE INDEX idx_audit_logs_user_id ON public.audit_logs USING btree (user_id);
CREATE INDEX idx_audit_logs_firm_id ON public.audit_logs USING btree (firm_id);
CREATE INDEX idx_audit_logs_created_at ON public.audit_logs USING btree (created_at);

