ALTER TABLE lead_products DROP COLUMN IF EXISTS is_hazardous;
ALTER TABLE lead_products DROP COLUMN IF EXISTS un_number;
ALTER TABLE lead_products DROP COLUMN IF EXISTS imdg_class;
ALTER TABLE lead_products DROP COLUMN IF EXISTS packing_group;
ALTER TABLE lead_products DROP COLUMN IF EXISTS dg_proper_shipping_name;
ALTER TABLE lead_products DROP COLUMN IF EXISTS dg_emergency_contact;

ALTER TABLE shipments DROP COLUMN IF EXISTS is_hazardous;
ALTER TABLE shipments DROP COLUMN IF EXISTS un_number;
ALTER TABLE shipments DROP COLUMN IF EXISTS imdg_class;
ALTER TABLE shipments DROP COLUMN IF EXISTS packing_group;
ALTER TABLE shipments DROP COLUMN IF EXISTS dg_proper_shipping_name;
ALTER TABLE shipments DROP COLUMN IF EXISTS dg_emergency_contact;

