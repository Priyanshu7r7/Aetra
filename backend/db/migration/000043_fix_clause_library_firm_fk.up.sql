-- Align clause_library.firm_id with the rest of the application schema (users.id),
-- which getTargetFirmID(c) returns for firm_owner, individual, manager, and employee roles.
-- clause_library currently contains 0 rows and was previously the only table referencing firm_profiles(id).
ALTER TABLE public.clause_library
    DROP CONSTRAINT IF EXISTS clause_library_firm_id_fkey;

ALTER TABLE public.clause_library
    ADD CONSTRAINT clause_library_firm_id_fkey
    FOREIGN KEY (firm_id) REFERENCES public.users(id) ON DELETE CASCADE;

CREATE INDEX IF NOT EXISTS idx_clause_library_firm_id
    ON public.clause_library (firm_id);
