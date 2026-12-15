-- How each coupon was confirmed, and where. Before this only "used" and who
-- (customer / admin) were kept; shops' back office and the checks for shops
-- that do not confirm need to tell the ways apart.
--
-- method:
--   ''            not known (kept before this migration)
--   'branch_code' staff typed the branch's code on the customer's phone
--   'shop_code'   staff typed the shop's own code (coupons not tied to branches)
--   'tap'         the shop set no code: confirmed with a tap
--   'self'        the customer pressed "I used it" (web / app coupons)
--   'admin'       changed in the console
--   'scan'        staff scanned the customer's QR (shop back office, later)
ALTER TABLE redemption_events ADD COLUMN IF NOT EXISTS method text NOT NULL DEFAULT '';
ALTER TABLE redemption_events DROP CONSTRAINT IF EXISTS redemption_events_method_check;
ALTER TABLE redemption_events ADD CONSTRAINT redemption_events_method_check
    CHECK (method IN ('', 'branch_code', 'shop_code', 'tap', 'self', 'admin', 'scan'));
-- The branch it was used at (or, for "unused", the branch it had been used at).
ALTER TABLE redemption_events ADD COLUMN IF NOT EXISTS branch_id uuid REFERENCES branches(id) ON DELETE SET NULL;
-- Why, for changes made by people other than staff at the counter.
ALTER TABLE redemption_events ADD COLUMN IF NOT EXISTS note text NOT NULL DEFAULT '';
ALTER TABLE redemption_events DROP CONSTRAINT IF EXISTS redemption_events_note_check;
ALTER TABLE redemption_events ADD CONSTRAINT redemption_events_note_check CHECK (char_length(note) <= 300);

-- What is certain about the old rows. 'customer' stays '': branch or shop code is not known.
UPDATE redemption_events SET method = 'self' WHERE method = '' AND actor = 'customer-self';
UPDATE redemption_events SET method = 'admin' WHERE method = '' AND actor NOT IN ('customer', 'customer-self');

-- Per shop over time: the shop's log and the checks.
CREATE INDEX IF NOT EXISTS redemption_events_ws_time_idx ON redemption_events (workspace_id, created_at);
