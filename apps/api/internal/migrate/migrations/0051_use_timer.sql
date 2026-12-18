-- A time that starts when the customer taps "use this coupon" (apart from
-- use_minutes, which starts when it is claimed). When it ends the coupon is
-- stamped used, or it has run out, as the coupon is set.
ALTER TABLE campaigns ADD COLUMN IF NOT EXISTS timer_minutes integer
    CHECK (timer_minutes IS NULL OR timer_minutes BETWEEN 1 AND 1440); -- NULL = no timer
ALTER TABLE campaigns ADD COLUMN IF NOT EXISTS timer_end text NOT NULL DEFAULT 'used'
    CHECK (timer_end IN ('used', 'expired'));

-- Fixed when the customer taps: changing the coupon later does not move it.
-- 'expired' moves expires_at (0041) closer, and the rest is as for any coupon
-- not used in time. 'used' sets auto_used_at.
ALTER TABLE claims ADD COLUMN IF NOT EXISTS use_started_at timestamptz;
ALTER TABLE claims ADD COLUMN IF NOT EXISTS auto_used_at timestamptz;

CREATE INDEX IF NOT EXISTS claims_auto_used_idx ON claims (auto_used_at)
    WHERE auto_used_at IS NOT NULL AND redeemed_at IS NULL AND released_at IS NULL;

-- 'started': the customer tapped "use this coupon". 'auto': the time ended.
ALTER TABLE redemption_events DROP CONSTRAINT IF EXISTS redemption_events_action_check;
ALTER TABLE redemption_events ADD CONSTRAINT redemption_events_action_check
    CHECK (action IN ('used', 'unused', 'started'));
ALTER TABLE redemption_events DROP CONSTRAINT IF EXISTS redemption_events_method_check;
ALTER TABLE redemption_events ADD CONSTRAINT redemption_events_method_check
    CHECK (method IN ('', 'branch_code', 'shop_code', 'tap', 'self', 'admin', 'scan', 'shop', 'auto'));

-- A coupon whose time ends as "used" never gives its seat back.
CREATE OR REPLACE FUNCTION campaigns_due()
RETURNS TABLE (campaign_id uuid, workspace_id uuid)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public AS $$
    SELECT c.id, c.workspace_id FROM public.campaigns c
    WHERE c.status = 'open' AND c.closes_at > now() AND EXISTS (
        SELECT 1 FROM public.claims cl WHERE cl.campaign_id = c.id AND cl.status = 'granted'
          AND cl.redeemed_at IS NULL AND cl.released_at IS NULL AND cl.auto_used_at IS NULL AND cl.expires_at <= now())
$$;

-- Stamps the coupons whose time has ended, up to 500 at once, and returns how
-- many. claims is closed per shop, so this runs as the owner; it takes nothing
-- from the caller. Used at the moment the time ended, not when this ran.
CREATE OR REPLACE FUNCTION stamp_auto_used() RETURNS integer
LANGUAGE sql VOLATILE SECURITY DEFINER SET search_path = pg_catalog, public AS $$
    WITH due AS (
        SELECT id FROM public.claims
        WHERE status = 'granted' AND redeemed_at IS NULL AND released_at IS NULL AND auto_used_at <= now()
        ORDER BY auto_used_at LIMIT 500 FOR UPDATE SKIP LOCKED
    ), used AS (
        UPDATE public.claims cl SET redeemed_at = cl.auto_used_at, used_branch_id = cl.branch_id, used_province = COALESCE(
            (SELECT p.province FROM public.branches b JOIN public.places p ON p.id = b.place_id WHERE b.id = cl.branch_id),
            (SELECT c.provinces[1] FROM public.campaigns c WHERE c.id = cl.campaign_id AND cardinality(c.provinces) = 1), '')
        FROM due WHERE cl.id = due.id
        RETURNING cl.id, cl.workspace_id, cl.branch_id
    ), events AS (
        INSERT INTO public.redemption_events (claim_id, workspace_id, action, actor, method, branch_id)
        SELECT id, workspace_id, 'used', 'system', 'auto', branch_id FROM used
    ), logged AS (
        INSERT INTO public.activity_outbox (actor_type, actor_id, action, target_type, target_id, workspace_id, result)
        SELECT 'system', 'use-timer', 'coupon.auto_used', 'claim', id::text, workspace_id::text, 'ok' FROM used
    )
    SELECT count(*)::int FROM used
$$;
REVOKE ALL ON FUNCTION stamp_auto_used() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION stamp_auto_used() TO app_user;
