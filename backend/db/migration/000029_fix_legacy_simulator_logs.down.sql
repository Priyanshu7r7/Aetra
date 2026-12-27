-- 000029_fix_legacy_simulator_logs.down.sql
UPDATE sanctions_screening_logs
SET engine_mode = 'LIVE_OPENSANCTIONS'
WHERE engine_mode = 'LEGACY_SIMULATOR';
