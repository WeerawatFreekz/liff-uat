-- Homepage (after phone verification): banners and shelves of campaigns.
-- Platform-level content run by the platform admin, so no workspace RLS;
-- a banner's shop (for its report) is the shop of the campaign it links to.
--
-- Banners and shelves only link to campaigns on this platform (in-app
-- content). LINE allows third-party ads in MINI Apps only through LY Ads:
-- see docs/line-mini-app-policy.md before adding links to other sites.
-- Tier / personalised audiences come later (a column per item when designed).

-- Campaigns can stay off the Homepage (e.g. link-only campaigns).
ALTER TABLE campaigns ADD COLUMN IF NOT EXISTS show_on_home boolean NOT NULL DEFAULT true;

CREATE TABLE IF NOT EXISTS home_banners (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    title        text NOT NULL,                      -- admin label, also the image alt text
    image_url    text NOT NULL,
    campaign_id  uuid REFERENCES campaigns(id) ON DELETE SET NULL,
    starts_at    timestamptz,                         -- NULL = from now
    ends_at      timestamptz,                         -- NULL = no end
    sort         integer NOT NULL DEFAULT 0,
    active       boolean NOT NULL DEFAULT true,
    created_at   timestamptz NOT NULL DEFAULT now(),
    CHECK (ends_at IS NULL OR starts_at IS NULL OR ends_at > starts_at)
);

CREATE TABLE IF NOT EXISTS home_shelves (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    title      text NOT NULL,
    -- manual: the campaigns in home_shelf_items; the others are filled automatically
    kind       text NOT NULL DEFAULT 'manual'
               CHECK (kind IN ('manual', 'open_now', 'upcoming', 'ending_soon', 'newest')),
    max_items  integer NOT NULL DEFAULT 12 CHECK (max_items BETWEEN 1 AND 50),
    starts_at  timestamptz,
    ends_at    timestamptz,
    sort       integer NOT NULL DEFAULT 0,
    active     boolean NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT now(),
    CHECK (ends_at IS NULL OR starts_at IS NULL OR ends_at > starts_at)
);

CREATE TABLE IF NOT EXISTS home_shelf_items (
    shelf_id    uuid NOT NULL REFERENCES home_shelves(id) ON DELETE CASCADE,
    campaign_id uuid NOT NULL REFERENCES campaigns(id) ON DELETE CASCADE,
    sort        integer NOT NULL DEFAULT 0,
    PRIMARY KEY (shelf_id, campaign_id)
);

-- Per day: people who saw it (each person once a day) and taps.
CREATE TABLE IF NOT EXISTS home_stats (
    day     date NOT NULL,
    kind    text NOT NULL CHECK (kind IN ('banner', 'shelf')),
    item_id uuid NOT NULL,
    views   integer NOT NULL DEFAULT 0,
    clicks  integer NOT NULL DEFAULT 0,
    PRIMARY KEY (day, kind, item_id)
);
CREATE INDEX IF NOT EXISTS home_stats_item_idx ON home_stats (item_id, day);

GRANT SELECT, INSERT, UPDATE, DELETE ON home_banners, home_shelves, home_shelf_items, home_stats TO app_user;
