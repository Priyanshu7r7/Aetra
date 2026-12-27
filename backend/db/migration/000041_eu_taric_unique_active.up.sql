-- Guarantee at the database level that two active rows can NEVER exist
-- for the same (taric_code, origin_geo) pair.
CREATE UNIQUE INDEX IF NOT EXISTS uidx_eu_taric_active_code_geo
    ON eu_taric_lines(taric_code, origin_geo)
    WHERE valid_to IS NULL;
