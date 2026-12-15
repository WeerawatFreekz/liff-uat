-- Confirming a coupon at the counter by scanning (part 3).
--
-- confirm_by, per coupon:
--   'both' staff scan the QR on the customer's phone, or type the branch code
--   'code' staff type the branch code only (no QR to scan is shown)
ALTER TABLE campaigns ADD COLUMN IF NOT EXISTS confirm_by text NOT NULL DEFAULT 'both';
ALTER TABLE campaigns DROP CONSTRAINT IF EXISTS campaigns_confirm_by_check;
ALTER TABLE campaigns ADD CONSTRAINT campaigns_confirm_by_check CHECK (confirm_by IN ('both', 'code'));

-- 'shop': changed in the shop's back office (a scan undone within 5 minutes).
ALTER TABLE redemption_events DROP CONSTRAINT IF EXISTS redemption_events_method_check;
ALTER TABLE redemption_events ADD CONSTRAINT redemption_events_method_check
    CHECK (method IN ('', 'branch_code', 'shop_code', 'tap', 'self', 'admin', 'scan', 'shop'));

-- Recent uses at a shop, for the counter's "latest" list.
CREATE INDEX IF NOT EXISTS claims_ws_redeemed_idx ON claims (workspace_id, redeemed_at DESC) WHERE redeemed_at IS NOT NULL;
