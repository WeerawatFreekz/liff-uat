-- A shop's own page: its picture, logo and a few words, and whether it is
-- found in SLUXPOP. private = reached only by the shop's own links and QR
-- codes; never on the homepage, in search, near me or campaigns.
ALTER TABLE workspaces ADD COLUMN IF NOT EXISTS logo_url  text NOT NULL DEFAULT '';
ALTER TABLE workspaces ADD COLUMN IF NOT EXISTS cover_url text NOT NULL DEFAULT '';
ALTER TABLE workspaces ADD COLUMN IF NOT EXISTS about     text NOT NULL DEFAULT '';
ALTER TABLE workspaces ADD COLUMN IF NOT EXISTS private   boolean NOT NULL DEFAULT false;

-- The codes behind /q/<code>: one per channel, so it is known where people
-- come from, and each can be closed alone. A code is never used again, so a
-- closed one stays here. Rules: docs/shop-links-rules.md.
CREATE TABLE IF NOT EXISTS shop_links (
    code         text PRIMARY KEY CHECK (code ~ '^[A-Z0-9]{6,12}$'),
    workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    -- The branch a sign stands in; NULL = the shop, and the customer chooses.
    -- A branch that is gone leaves its signs leading to the shop.
    branch_id    uuid REFERENCES branches(id) ON DELETE SET NULL,
    for_branch   boolean NOT NULL DEFAULT false, -- was made for a branch, there or gone
    channel      text NOT NULL CHECK (channel IN ('rich_menu', 'facebook', 'sign', 'other')),
    note         text NOT NULL DEFAULT '' CHECK (length(note) <= 100),
    created_by   text NOT NULL DEFAULT '', -- '' = made by the system
    created_at   timestamptz NOT NULL DEFAULT now(),
    closed_at    timestamptz,
    closed_by    text NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS shop_links_shop_idx ON shop_links (workspace_id);
CREATE INDEX IF NOT EXISTS shop_links_branch_idx ON shop_links (branch_id);
GRANT SELECT, INSERT, UPDATE, DELETE ON shop_links TO app_user;

-- How often each was opened, and coupons claimed by people who came by it.
-- Counts only, no people. Days in Thai time.
CREATE TABLE IF NOT EXISTS shop_link_days (
    day    date NOT NULL,
    code   text NOT NULL REFERENCES shop_links(code) ON DELETE CASCADE,
    opens  integer NOT NULL DEFAULT 0,
    claims integer NOT NULL DEFAULT 0,
    PRIMARY KEY (code, day)
);
GRANT SELECT, INSERT, UPDATE, DELETE ON shop_link_days TO app_user;

-- Claims made from a shop's page are counted as their own source.
ALTER TABLE claims DROP CONSTRAINT IF EXISTS claims_source_check;
ALTER TABLE claims ADD CONSTRAINT claims_source_check
    CHECK (source IN ('', 'banner', 'shelf', 'search', 'link', 'near', 'shop'));

-- The row of shops on the Homepage.
ALTER TABLE home_shelves DROP CONSTRAINT IF EXISTS home_shelves_kind_check;
ALTER TABLE home_shelves ADD CONSTRAINT home_shelves_kind_check
    CHECK (kind IN ('manual', 'open_now', 'upcoming', 'ending_soon', 'newest', 'popular', 'for_you',
                    'series_cards', 'series', 'category_cards', 'category', 'wallet', 'shops'));
