-- 000029_fix_legacy_simulator_logs.up.sql
-- Correctly label historical screening logs created before USE_SIMULATOR=false rollout as LEGACY_SIMULATOR
-- so pre-upgrade simulated results are not mislabeled as LIVE_OPENSANCTIONS.

UPDATE sanctions_screening_logs
SET engine_mode = 'LEGACY_SIMULATOR'
WHERE engine_mode = 'LIVE_OPENSANCTIONS'
  AND created_at < TIMESTAMPTZ '2026-12-06 19:40:00+00'
  AND error_message = '';
