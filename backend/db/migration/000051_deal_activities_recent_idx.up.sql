-- Partial B-tree index for O(log N + K) firm-wide recent team activity keyset pagination.
CREATE INDEX IF NOT EXISTS idx_deal_activities_active_recent
  ON deal_activities (recorded_at DESC, id DESC)
  WHERE status = 'ACTIVE';
