-- Where a banner leads, and Homepage shelves of campaigns and categories.
-- "Campaign" for people is a group of coupons: campaigns.series here.

-- A campaign's own picture and text, for its card and its page. A campaign
-- without a row still works: it shows one of its coupons' pictures.
CREATE TABLE IF NOT EXISTS series_info (
    name        text PRIMARY KEY,                    -- = campaigns.series
    image_url   text NOT NULL DEFAULT '',
    description text NOT NULL DEFAULT '',
    updated_at  timestamptz NOT NULL DEFAULT now()
);

-- none: picture only; coupon: campaign_id; coupons: home_banner_items; series: series
ALTER TABLE home_banners ADD COLUMN IF NOT EXISTS target text NOT NULL DEFAULT 'none';
ALTER TABLE home_banners ADD COLUMN IF NOT EXISTS series text NOT NULL DEFAULT '';
UPDATE home_banners SET target = 'coupon' WHERE campaign_id IS NOT NULL AND target = 'none';
ALTER TABLE home_banners DROP CONSTRAINT IF EXISTS home_banners_target_check;
ALTER TABLE home_banners ADD CONSTRAINT home_banners_target_check
    CHECK (target IN ('none', 'coupon', 'coupons', 'series'));

CREATE TABLE IF NOT EXISTS home_banner_items (
    banner_id   uuid NOT NULL REFERENCES home_banners(id) ON DELETE CASCADE,
    campaign_id uuid NOT NULL REFERENCES campaigns(id) ON DELETE CASCADE,
    sort        integer NOT NULL DEFAULT 0,
    PRIMARY KEY (banner_id, campaign_id)
);

-- series_cards: a card per campaign (those in series, in order; none = all of them)
-- series: the coupons of one campaign (series[1])
-- category_cards: the customer chooses a category; category: the coupons of one
ALTER TABLE home_shelves ADD COLUMN IF NOT EXISTS series text[] NOT NULL DEFAULT '{}';
ALTER TABLE home_shelves ADD COLUMN IF NOT EXISTS category text NOT NULL DEFAULT '';
ALTER TABLE home_shelves DROP CONSTRAINT IF EXISTS home_shelves_kind_check;
ALTER TABLE home_shelves ADD CONSTRAINT home_shelves_kind_check
    CHECK (kind IN ('manual', 'open_now', 'upcoming', 'ending_soon', 'newest', 'popular', 'for_you',
                    'series_cards', 'series', 'category_cards', 'category'));

GRANT SELECT, INSERT, UPDATE, DELETE ON series_info, home_banner_items TO app_user;
