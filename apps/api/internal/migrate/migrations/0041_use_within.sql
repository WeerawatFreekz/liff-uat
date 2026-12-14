-- A coupon must be used within a time after it was claimed. Not used in time:
-- the claim is stamped "time ran out" and its seat goes back to the coupon.

-- Minutes to use it after claiming. NULL = until the coupon closes. Takes over
-- from redeem_days, which nothing reads any more (kept so that going back to
-- the version before this one works).
ALTER TABLE campaigns ADD COLUMN IF NOT EXISTS use_minutes integer
    CHECK (use_minutes IS NULL OR use_minutes BETWEEN 1 AND 5256000);
UPDATE campaigns SET use_minutes = LEAST(redeem_days, 3650) * 1440 WHERE redeem_days IS NOT NULL AND use_minutes IS NULL;

-- Seats given back so far. granted_count and granted are the seats taken now.
ALTER TABLE campaigns ADD COLUMN IF NOT EXISTS released_count integer NOT NULL DEFAULT 0;
ALTER TABLE campaign_branches ADD COLUMN IF NOT EXISTS released integer NOT NULL DEFAULT 0;

-- The last moment it can be used, fixed when it is claimed: changing the
-- coupon's setting later does not move it. NULL = until the coupon closes.
ALTER TABLE claims ADD COLUMN IF NOT EXISTS expires_at timestamptz;
-- When the seat went back. The claim stays: one person, one claim per coupon.
ALTER TABLE claims ADD COLUMN IF NOT EXISTS released_at timestamptz;
UPDATE claims cl SET expires_at = cl.created_at + make_interval(mins => c.use_minutes)
    FROM campaigns c WHERE c.id = cl.campaign_id AND c.use_minutes IS NOT NULL AND cl.status = 'granted' AND cl.expires_at IS NULL;

CREATE INDEX IF NOT EXISTS claims_due_idx ON claims (campaign_id, expires_at)
    WHERE status = 'granted' AND redeemed_at IS NULL AND released_at IS NULL AND expires_at IS NOT NULL;

-- Coupons still giving out seats that have claims out of time. claims is
-- closed per shop, so this runs as the owner and hands back ids of coupons only.
CREATE OR REPLACE FUNCTION campaigns_due()
RETURNS TABLE (campaign_id uuid, workspace_id uuid)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public AS $$
    SELECT c.id, c.workspace_id FROM public.campaigns c
    WHERE c.status = 'open' AND c.closes_at > now() AND EXISTS (
        SELECT 1 FROM public.claims cl WHERE cl.campaign_id = c.id AND cl.status = 'granted'
          AND cl.redeemed_at IS NULL AND cl.released_at IS NULL AND cl.expires_at <= now())
$$;
REVOKE ALL ON FUNCTION campaigns_due() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION campaigns_due() TO app_user;
