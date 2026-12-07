-- Executive dashboard (TV): the counts it needs that were not kept before,
-- totals across shops, and read-only links for screens.

-- Per hour: app opens and coupon pages opened, and where people came from.
-- Counts only, no people. Kept 400 days (worker).
CREATE TABLE IF NOT EXISTS app_stats (
    hour        timestamptz NOT NULL,
    kind        text NOT NULL CHECK (kind IN ('open', 'view')),
    campaign_id uuid NOT NULL,             -- all zeros for 'open'
    source      text NOT NULL DEFAULT '',  -- banner | shelf | search | link; '' = not known
    n           integer NOT NULL DEFAULT 0,
    PRIMARY KEY (hour, kind, campaign_id, source)
);
GRANT SELECT, INSERT, UPDATE, DELETE ON app_stats TO app_user;

-- Where the person opened the campaign from when they pressed "รับสิทธิ์".
ALTER TABLE claims ADD COLUMN IF NOT EXISTS source text NOT NULL DEFAULT ''
    CHECK (source IN ('', 'banner', 'shelf', 'search', 'link'));

CREATE INDEX IF NOT EXISTS claims_granted_at_idx ON claims (created_at) WHERE status = 'granted';
CREATE INDEX IF NOT EXISTS claims_redeemed_at_idx ON claims (redeemed_at) WHERE redeemed_at IS NOT NULL;

-- claims is closed per shop (row-level security). The dashboard adds up every
-- shop, so these functions run as the owner and hand back counts only: no
-- user, code or claim id can come out of them.

-- Coupons taken (by created_at) and used (by redeemed_at) in [t0, t1), per
-- campaign, source and hour or day in Thai time.
CREATE OR REPLACE FUNCTION dash_claims(t0 timestamptz, t1 timestamptz, unit text)
RETURNS TABLE (campaign_id uuid, bucket timestamptz, source text, granted integer, used integer)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public AS $$
    SELECT x.cid, x.b, x.s, sum(x.g)::int, sum(x.u)::int FROM (
        SELECT c.campaign_id AS cid, date_trunc(unit, c.created_at, 'Asia/Bangkok') AS b, c.source AS s, count(*) AS g, 0 AS u
        FROM public.claims c
        WHERE c.status = 'granted' AND c.created_at >= t0 AND c.created_at < t1 GROUP BY 1, 2, 3
        UNION ALL
        SELECT c.campaign_id, date_trunc(unit, c.redeemed_at, 'Asia/Bangkok'), c.source, 0, count(*)
        FROM public.claims c
        WHERE c.redeemed_at IS NOT NULL AND c.redeemed_at >= t0 AND c.redeemed_at < t1 GROUP BY 1, 2, 3
    ) x GROUP BY 1, 2, 3
$$;

-- Coupons used since each campaign began.
CREATE OR REPLACE FUNCTION dash_used(ids uuid[])
RETURNS TABLE (campaign_id uuid, used integer)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public AS $$
    SELECT c.campaign_id, count(*)::int FROM public.claims c
    WHERE c.campaign_id = ANY (ids) AND c.redeemed_at IS NOT NULL GROUP BY 1
$$;

-- The latest coupons taken and used since t0, without the people.
CREATE OR REPLACE FUNCTION dash_feed(t0 timestamptz, n integer)
RETURNS TABLE (at timestamptz, kind text, campaign_id uuid)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public AS $$
    (SELECT c.created_at, 'claim', c.campaign_id FROM public.claims c
     WHERE c.status = 'granted' AND c.created_at >= t0 ORDER BY c.created_at DESC LIMIT n)
    UNION ALL
    (SELECT c.redeemed_at, 'used', c.campaign_id FROM public.claims c
     WHERE c.redeemed_at IS NOT NULL AND c.redeemed_at >= t0 ORDER BY c.redeemed_at DESC LIMIT n)
$$;

REVOKE ALL ON FUNCTION dash_claims(timestamptz, timestamptz, text), dash_used(uuid[]), dash_feed(timestamptz, integer) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION dash_claims(timestamptz, timestamptz, text), dash_used(uuid[]), dash_feed(timestamptz, integer) TO app_user;

-- Links that open the dashboard on a TV without an admin sign-in. They read
-- the dashboard and nothing else, and an admin can switch each one off.
CREATE TABLE IF NOT EXISTS screen_links (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name         text NOT NULL,
    token_hash   bytea NOT NULL UNIQUE,     -- sha256; the link itself is shown once and never stored
    created_by   text NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now(),
    expires_at   timestamptz NOT NULL,
    last_seen_at timestamptz,
    revoked_at   timestamptz
);
GRANT SELECT, INSERT, UPDATE ON screen_links TO app_user;
