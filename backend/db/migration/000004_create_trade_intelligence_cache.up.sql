CREATE TABLE IF NOT EXISTS trade_intelligence_caches (
    id SERIAL PRIMARY KEY,
    cache_key VARCHAR(255) NOT NULL,
    data_json JSONB,
    expires_at TIMESTAMP WITH TIME ZONE,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

CREATE UNIQUE INDEX idx_trade_intelligence_caches_cache_key ON trade_intelligence_caches(cache_key);
CREATE INDEX idx_trade_intelligence_caches_expires_at ON trade_intelligence_caches(expires_at);
