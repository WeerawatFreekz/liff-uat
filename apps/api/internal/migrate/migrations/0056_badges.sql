-- Numbers behind the shops' badges (internal/httpapi/badges.go). Counted from
-- the claims, nothing is stored. Only counts leave these functions.

-- A real use: staff confirmed it, by scanning or with the shop's or the
-- branch's code. Not one the customer tapped, the timer closed or Admin set.
-- One later undone has no redeemed_at. Not for app_user: it says who.
CREATE OR REPLACE FUNCTION badge_uses(t0 timestamptz, t1 timestamptz)
RETURNS TABLE (workspace_id uuid, branch_id uuid, user_id uuid, at timestamptz)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public AS $$
    SELECT c.workspace_id, c.used_branch_id, c.user_id, c.redeemed_at
    FROM public.claims c CROSS JOIN LATERAL (
        SELECT e.action, e.method FROM public.redemption_events e
        WHERE e.claim_id = c.id AND e.action IN ('used', 'unused') ORDER BY e.id DESC LIMIT 1
    ) last
    WHERE c.status = 'granted' AND c.redeemed_at >= t0 AND c.redeemed_at < t1
      AND last.action = 'used' AND last.method IN ('scan', 'branch_code', 'shop_code')
$$;
REVOKE ALL ON FUNCTION badge_uses(timestamptz, timestamptz) FROM PUBLIC;

-- People, each once per shop: ever, in the month [m0, m1), since m1, in the 90
-- days before t, and how many of those came on more than one (Thai) day. A
-- person has a coupon once, so another day is another coupon.
CREATE OR REPLACE FUNCTION badge_people(m0 timestamptz, m1 timestamptz, t timestamptz)
RETURNS TABLE (workspace_id uuid, ever integer, month integer, since integer, days90 integer, back90 integer)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public AS $$
    SELECT p.workspace_id, count(*)::int, (count(*) FILTER (WHERE p.m))::int, (count(*) FILTER (WHERE p.s))::int,
           (count(*) FILTER (WHERE p.d > 0))::int, (count(*) FILTER (WHERE p.d > 1))::int
    FROM (
        SELECT u.workspace_id, bool_or(u.at >= m0 AND u.at < m1) AS m, bool_or(u.at >= m1) AS s,
               count(DISTINCT (u.at AT TIME ZONE 'Asia/Bangkok')::date) FILTER (WHERE u.at >= t - interval '90 days') AS d
        FROM public.badge_uses('-infinity', t) u GROUP BY u.workspace_id, u.user_id
    ) p GROUP BY 1
$$;
REVOKE ALL ON FUNCTION badge_people(timestamptz, timestamptz, timestamptz) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION badge_people(timestamptz, timestamptz, timestamptz) TO app_user;

-- People per shop in one area in [t0, t1), at its branches there.
CREATE OR REPLACE FUNCTION badge_area_people(t0 timestamptz, t1 timestamptz)
RETURNS TABLE (area_id uuid, workspace_id uuid, people integer)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public AS $$
    SELECT p.area_id, u.workspace_id, count(DISTINCT u.user_id)::int
    FROM public.badge_uses(t0, t1) u
    JOIN public.branches b ON b.id = u.branch_id JOIN public.places p ON p.id = b.place_id
    WHERE p.area_id IS NOT NULL GROUP BY 1, 2
$$;
REVOKE ALL ON FUNCTION badge_area_people(timestamptz, timestamptz) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION badge_area_people(timestamptz, timestamptz) TO app_user;

-- Claims of each coupon in the 24 hours before t, and in the 7 days before those.
CREATE OR REPLACE FUNCTION badge_claims(t timestamptz)
RETURNS TABLE (campaign_id uuid, last_day integer, week_before integer)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public AS $$
    SELECT c.campaign_id, (count(*) FILTER (WHERE c.created_at >= t - interval '1 day'))::int,
           (count(*) FILTER (WHERE c.created_at < t - interval '1 day'))::int
    FROM public.claims c
    WHERE c.status = 'granted' AND c.created_at >= t - interval '8 days' AND c.created_at < t GROUP BY 1
$$;
REVOKE ALL ON FUNCTION badge_claims(timestamptz) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION badge_claims(timestamptz) TO app_user;
