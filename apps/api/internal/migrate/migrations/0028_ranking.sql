-- Ranking on the Homepage. Instead of a free number everyone outbids, a coupon
-- or a campaign gets one of three levels for a while:
--   0 normal, 1 recommended (before the normal ones), 2 pinned (on top; at most
--   3 pinned coupons and 3 pinned campaigns at a time, checked by the API).
-- A level always ends (boost_until, at most 30 days ahead) and keeps who set
-- it, so the next admin sees whose place they would take. Within a level each
-- shelf keeps its own order. "Most popular" is never pushed: it is counted.
ALTER TABLE campaigns
    ADD COLUMN IF NOT EXISTS boost smallint NOT NULL DEFAULT 0 CHECK (boost BETWEEN 0 AND 2),
    ADD COLUMN IF NOT EXISTS boost_until timestamptz,
    ADD COLUMN IF NOT EXISTS boost_by text NOT NULL DEFAULT '';
ALTER TABLE series_info
    ADD COLUMN IF NOT EXISTS boost smallint NOT NULL DEFAULT 0 CHECK (boost BETWEEN 0 AND 2),
    ADD COLUMN IF NOT EXISTS boost_until timestamptz,
    ADD COLUMN IF NOT EXISTS boost_by text NOT NULL DEFAULT '';
