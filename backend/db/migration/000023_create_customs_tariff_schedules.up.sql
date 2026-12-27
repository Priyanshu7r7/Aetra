CREATE TABLE IF NOT EXISTS customs_tariff_schedules (
    id BIGSERIAL PRIMARY KEY,
    country_code VARCHAR(2) NOT NULL DEFAULT 'IN',
    scheme_type VARCHAR(30) NOT NULL DEFAULT 'RODTEP',
    entry_number INTEGER NOT NULL,
    hsn_code VARCHAR(12) NOT NULL,
    description TEXT,
    rate_type VARCHAR(20) NOT NULL DEFAULT 'PERCENT',
    rate_value NUMERIC(10, 2) NOT NULL DEFAULT 0.00,
    cap_per_unit NUMERIC(12, 2),
    uqc VARCHAR(10),
    effective_from DATE NOT NULL DEFAULT '2024-10-10',
    notification VARCHAR(120) DEFAULT 'Notification No. 32 Dated 30.09.2024',
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ DEFAULT NOW(),
    updated_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_tariff_country_scheme_hsn 
    ON customs_tariff_schedules (country_code, scheme_type, hsn_code) 
    WHERE is_active = true;

CREATE INDEX IF NOT EXISTS idx_tariff_hsn_prefix 
    ON customs_tariff_schedules (hsn_code) 
    WHERE is_active = true;

CREATE UNIQUE INDEX IF NOT EXISTS idx_tariff_unique_entry 
    ON customs_tariff_schedules (country_code, scheme_type, entry_number, notification);

