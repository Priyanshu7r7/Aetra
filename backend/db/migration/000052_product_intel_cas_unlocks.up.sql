-- Immutable, content-addressed Product Intelligence payload store (PostgreSQL 16 LZ4).
-- Identical lane reports are stored ONCE globally across all firms/deals; never updated in place (zero TOAST bloat).
CREATE TABLE IF NOT EXISTS intel_payload_blobs (
  payload_hash CHAR(64) PRIMARY KEY,
  payload_json JSONB COMPRESSION lz4 NOT NULL,
  byte_size    INTEGER NOT NULL CHECK (byte_size >= 0),
  created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Per-deal unlock pointer table (~80 bytes per row, zero JSONB inside for O(1) status checks without TOAST tax).
CREATE TABLE IF NOT EXISTS deal_intel_unlocks (
  id                  BIGSERIAL PRIMARY KEY,
  firm_id             BIGINT NOT NULL,
  product_id          BIGINT NOT NULL REFERENCES lead_products(id) ON DELETE CASCADE,
  lane_signature      VARCHAR(160) NOT NULL,
  payload_hash        CHAR(64) NOT NULL REFERENCES intel_payload_blobs(payload_hash),
  unlocked_by_user_id BIGINT NOT NULL DEFAULT 0,
  tokens_charged      INTEGER NOT NULL DEFAULT 1 CHECK (tokens_charged >= 0),
  version             INTEGER NOT NULL DEFAULT 1 CHECK (version >= 1),
  unlocked_at         TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_deal_intel_unlocks_unique_lane
  ON deal_intel_unlocks (firm_id, product_id, lane_signature);

CREATE INDEX IF NOT EXISTS idx_deal_intel_unlocks_latest
  ON deal_intel_unlocks (firm_id, product_id, unlocked_at DESC, id DESC);
