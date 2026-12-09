-- How a coupon is used: shown at the shop (QR, as before), or a link to the
-- shop's website or app. Links may only go to domains an owner allowed.

ALTER TABLE campaigns ADD COLUMN IF NOT EXISTS use_mode text NOT NULL DEFAULT 'qr';
ALTER TABLE campaigns ADD COLUMN IF NOT EXISTS use_url  text NOT NULL DEFAULT '';
ALTER TABLE campaigns DROP CONSTRAINT IF EXISTS campaigns_use_mode_check;
ALTER TABLE campaigns ADD CONSTRAINT campaigns_use_mode_check
    CHECK (use_mode IN ('qr', 'link', 'app') AND (use_mode = 'qr') = (use_url = ''));

-- Domains a coupon may link to. A domain also allows its subdomains.
CREATE TABLE IF NOT EXISTS link_domains (
    domain   text PRIMARY KEY,
    added_by text NOT NULL DEFAULT '',
    added_at timestamptz NOT NULL DEFAULT now()
);
GRANT SELECT, INSERT, DELETE ON link_domains TO app_user;

-- The wallet shelf: the person's coupons on the Homepage.
ALTER TABLE home_shelves DROP CONSTRAINT IF EXISTS home_shelves_kind_check;
ALTER TABLE home_shelves ADD CONSTRAINT home_shelves_kind_check
    CHECK (kind IN ('manual', 'open_now', 'upcoming', 'ending_soon', 'newest', 'popular', 'for_you',
                    'series_cards', 'series', 'category_cards', 'category', 'wallet'));
