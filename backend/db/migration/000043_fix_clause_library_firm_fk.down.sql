DROP INDEX IF EXISTS public.idx_clause_library_firm_id;

ALTER TABLE public.clause_library
    DROP CONSTRAINT IF EXISTS clause_library_firm_id_fkey;

ALTER TABLE public.clause_library
    ADD CONSTRAINT clause_library_firm_id_fkey
    FOREIGN KEY (firm_id) REFERENCES public.firm_profiles(id) ON DELETE CASCADE;
