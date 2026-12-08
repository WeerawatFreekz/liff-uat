-- Coupons grouped by promotion, and where coupons and customers are.

-- The promotion a coupon belongs to, across shops ("ปีใหม่ 2570"); '' = none.
ALTER TABLE campaigns ADD COLUMN IF NOT EXISTS series text NOT NULL DEFAULT '';
-- Where it can be used: Thai province names as in the API's list. Empty = everywhere.
ALTER TABLE campaigns ADD COLUMN IF NOT EXISTS provinces text[] NOT NULL DEFAULT '{}';

-- The province the coupon was used in; '' = not known.
ALTER TABLE claims ADD COLUMN IF NOT EXISTS used_province text NOT NULL DEFAULT '';

-- The province the customer told us; '' = not told. No GPS position is kept.
ALTER TABLE users ADD COLUMN IF NOT EXISTS province text NOT NULL DEFAULT '';
-- When they agreed to get offers for that province over LINE; NULL = did not.
-- Nobody without it may go into a LINE audience.
ALTER TABLE users ADD COLUMN IF NOT EXISTS offers_consent_at timestamptz;
CREATE INDEX IF NOT EXISTS users_province_idx ON users (province) WHERE province <> '';
