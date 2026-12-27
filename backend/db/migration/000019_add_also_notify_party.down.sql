ALTER TABLE shipments DROP COLUMN IF EXISTS also_notify_name;
ALTER TABLE shipments DROP COLUMN IF EXISTS also_notify_address;

ALTER TABLE lead_products DROP COLUMN IF EXISTS also_notify_name;
ALTER TABLE lead_products DROP COLUMN IF EXISTS also_notify_address;

