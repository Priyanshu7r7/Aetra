ALTER TABLE leads
    ADD COLUMN IF NOT EXISTS last_deal_number INTEGER NOT NULL DEFAULT 0;

UPDATE leads
SET public_id = 'lead_' || substr(md5(random()::text || clock_timestamp()::text || id::text || 'lead'), 1, 24)
WHERE COALESCE(public_id, '') = '';

UPDATE lead_products
SET public_id = 'deal_' || substr(md5(random()::text || clock_timestamp()::text || id::text || 'deal'), 1, 24)
WHERE COALESCE(public_id, '') = '';

UPDATE lead_products
SET deal_number = 1
WHERE deal_number IS NULL OR deal_number < 1;

-- Repair only buyers that currently have duplicate (lead_id, deal_number) rows,
-- leaving clean buyer sequences (including archived gaps) intact.
WITH dup_leads AS (
    SELECT DISTINCT lead_id
    FROM lead_products
    GROUP BY lead_id, deal_number
    HAVING COUNT(*) > 1
),
resequenced AS (
    SELECT lp.id,
           ROW_NUMBER() OVER (PARTITION BY lp.lead_id ORDER BY lp.id ASC) AS new_deal_number
    FROM lead_products lp
    INNER JOIN dup_leads d ON d.lead_id = lp.lead_id
)
UPDATE lead_products lp
SET deal_number = r.new_deal_number
FROM resequenced r
WHERE lp.id = r.id
  AND lp.deal_number <> r.new_deal_number;

UPDATE leads l
SET last_deal_number = GREATEST(
    COALESCE(l.last_deal_number, 0),
    COALESCE((SELECT MAX(lp.deal_number) FROM lead_products lp WHERE lp.lead_id = l.id), 0)
);

ALTER TABLE leads
    ALTER COLUMN public_id SET NOT NULL;

ALTER TABLE lead_products
    ALTER COLUMN public_id SET NOT NULL,
    ALTER COLUMN deal_number SET NOT NULL;

CREATE UNIQUE INDEX IF NOT EXISTS idx_lead_products_lead_deal_number
    ON lead_products (lead_id, deal_number);
