-- Redeem in our own system: staff confirm on the customer's phone with the
-- shop's code, and the coupon is stamped "used".

-- The shop's redeem code. Kept readable (not hashed) so the admin can look it
-- up for staff: guessing it gains a customer nothing, since it only uses up
-- their own coupon. Empty = not set yet (redeem is refused until it is).
ALTER TABLE workspaces ADD COLUMN IF NOT EXISTS redeem_code text NOT NULL DEFAULT '';

-- How long a coupon stays usable after it was won. NULL = until the campaign closes.
ALTER TABLE campaigns ADD COLUMN IF NOT EXISTS redeem_days integer
    CHECK (redeem_days IS NULL OR redeem_days > 0);

-- When the coupon was used. NULL = not used.
ALTER TABLE claims ADD COLUMN IF NOT EXISTS redeemed_at timestamptz;

-- Every change of used / unused, by the customer (staff code) or an admin.
CREATE TABLE IF NOT EXISTS redemption_events (
    id           bigserial PRIMARY KEY,
    claim_id     uuid NOT NULL REFERENCES claims(id) ON DELETE CASCADE,
    workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    action       text NOT NULL CHECK (action IN ('used', 'unused')),
    actor        text NOT NULL,              -- 'customer' or the admin's email
    ip           text NOT NULL DEFAULT '',
    created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS redemption_events_claim_idx ON redemption_events (claim_id, id);

ALTER TABLE redemption_events ENABLE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS tenant_isolation ON redemption_events;
CREATE POLICY tenant_isolation ON redemption_events
    USING (workspace_id = NULLIF(current_setting('app.workspace_id', true), '')::uuid)
    WITH CHECK (workspace_id = NULLIF(current_setting('app.workspace_id', true), '')::uuid);

GRANT SELECT, INSERT ON redemption_events TO app_user;   -- history is append-only
GRANT USAGE ON SEQUENCE redemption_events_id_seq TO app_user;
