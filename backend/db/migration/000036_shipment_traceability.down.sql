ALTER TABLE shipments
    DROP COLUMN IF EXISTS traceability_meta,
    DROP COLUMN IF EXISTS traceability_ref,
    DROP COLUMN IF EXISTS traceability_mode;
