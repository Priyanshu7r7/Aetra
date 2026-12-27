ALTER TABLE users ADD COLUMN company_name VARCHAR(255);
ALTER TABLE users ADD COLUMN country VARCHAR(100);

ALTER TABLE lead_products ADD COLUMN buyer_acknowledged_at TIMESTAMP WITH TIME ZONE;
ALTER TABLE lead_products ADD COLUMN acknowledged_by_buyer_id BIGINT;
ALTER TABLE lead_products ADD CONSTRAINT fk_lead_products_buyer FOREIGN KEY (acknowledged_by_buyer_id) REFERENCES users(id) ON DELETE SET NULL;
