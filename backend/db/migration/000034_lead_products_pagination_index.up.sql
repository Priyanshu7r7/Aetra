CREATE INDEX IF NOT EXISTS idx_lead_products_lead_active_id
    ON lead_products (lead_id, id DESC)
    WHERE deleted_at IS NULL;
