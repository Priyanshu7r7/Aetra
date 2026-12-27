ALTER TABLE shipments ADD COLUMN IF NOT EXISTS also_notify_name VARCHAR(255);
ALTER TABLE shipments ADD COLUMN IF NOT EXISTS also_notify_address TEXT;

ALTER TABLE lead_products ADD COLUMN IF NOT EXISTS also_notify_name VARCHAR(300);
ALTER TABLE lead_products ADD COLUMN IF NOT EXISTS also_notify_address TEXT;

