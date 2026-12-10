-- A coupon's conditions apart from its details, so the app shows them on
-- two tabs. Coupons before this keep everything in description.
ALTER TABLE campaigns ADD COLUMN IF NOT EXISTS conditions text NOT NULL DEFAULT '';
