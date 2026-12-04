-- How a campaign's coupon codes are made, and the pool they are handed out from.
--
--   random : the system generates one unique code per seat when the campaign
--            is saved (optional prefix + 6–16 random characters), so the shop
--            can load them into its POS before the campaign opens
--   shared : every winner gets the same code the shop typed (shared_code)
--   import : the shop uploads its own codes; seats = number of codes
--
-- Winners take codes from the pool in queue order (the worker, inside the
-- transaction that grants the seat). code_display says how the coupon page
-- shows the code.
ALTER TABLE campaigns ADD COLUMN IF NOT EXISTS code_mode text NOT NULL DEFAULT 'random'
    CHECK (code_mode IN ('random', 'shared', 'import'));
ALTER TABLE campaigns ADD COLUMN IF NOT EXISTS code_prefix text NOT NULL DEFAULT '';
ALTER TABLE campaigns ADD COLUMN IF NOT EXISTS code_length integer NOT NULL DEFAULT 10
    CHECK (code_length BETWEEN 6 AND 16);
ALTER TABLE campaigns ADD COLUMN IF NOT EXISTS shared_code text NOT NULL DEFAULT '';
ALTER TABLE campaigns ADD COLUMN IF NOT EXISTS code_display text NOT NULL DEFAULT 'all'
    CHECK (code_display IN ('all', 'qr', 'barcode', 'text'));

-- n random characters (n <= 26) from the same 32-character alphabet as
-- new_coupon_code(); the bytes of two UUIDs that hold no version/variant bits.
CREATE OR REPLACE FUNCTION new_coupon_code(n integer) RETURNS text
LANGUAGE sql VOLATILE AS $$
    SELECT string_agg(substr('ABCDEFGHJKLMNPQRSTUVWXYZ23456789', get_byte(u.b, t.p) % 32 + 1, 1), '' ORDER BY t.k)
    FROM (SELECT uuid_send(gen_random_uuid()) || uuid_send(gen_random_uuid()) AS b) u,
         unnest(ARRAY[0, 1, 2, 3, 4, 5, 9, 10, 11, 12, 13, 14, 15,
                      16, 17, 18, 19, 20, 21, 25, 26, 27, 28, 29, 30, 31]) WITH ORDINALITY AS t(p, k)
    WHERE t.k <= n
$$;

CREATE TABLE IF NOT EXISTS coupon_codes (
    id           bigserial PRIMARY KEY,
    campaign_id  uuid NOT NULL REFERENCES campaigns(id) ON DELETE CASCADE,
    workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    code         text NOT NULL,
    claim_id     uuid UNIQUE REFERENCES claims(id) ON DELETE SET NULL,  -- NULL = not handed out yet
    created_at   timestamptz NOT NULL DEFAULT now(),
    UNIQUE (campaign_id, code)
);
CREATE INDEX IF NOT EXISTS coupon_codes_free_idx ON coupon_codes (campaign_id, id) WHERE claim_id IS NULL;
CREATE INDEX IF NOT EXISTS coupon_codes_ws_code_idx ON coupon_codes (workspace_id, code);

ALTER TABLE coupon_codes ENABLE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS tenant_isolation ON coupon_codes;
CREATE POLICY tenant_isolation ON coupon_codes
    USING (workspace_id = NULLIF(current_setting('app.workspace_id', true), '')::uuid)
    WITH CHECK (workspace_id = NULLIF(current_setting('app.workspace_id', true), '')::uuid);
GRANT SELECT, INSERT, UPDATE, DELETE ON coupon_codes TO app_user;
GRANT USAGE ON SEQUENCE coupon_codes_id_seq TO app_user;

-- A shared code is the same for every winner, and imported codes are only
-- unique within their campaign: uniqueness now lives in coupon_codes.
DROP INDEX IF EXISTS claims_code_idx;
CREATE INDEX IF NOT EXISTS claims_campaign_code_idx ON claims (campaign_id, code);
