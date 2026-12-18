-- When the time after "use this coupon" (0051) runs out, the seat goes back to
-- the coupon ('expired') or not ('expired_keep'), as the coupon is set.
ALTER TABLE campaigns DROP CONSTRAINT IF EXISTS campaigns_timer_end_check;
ALTER TABLE campaigns ADD CONSTRAINT campaigns_timer_end_check
    CHECK (timer_end IN ('used', 'expired', 'expired_keep'));

-- Fixed when the customer taps, like the time itself.
ALTER TABLE claims ADD COLUMN IF NOT EXISTS seat_kept boolean NOT NULL DEFAULT false;
-- What expires_at was before the tap moved it closer: put back when a coupon
-- staff had confirmed is made unused again.
ALTER TABLE claims ADD COLUMN IF NOT EXISTS expires_before_use timestamptz;

DROP INDEX IF EXISTS claims_due_idx;
CREATE INDEX claims_due_idx ON claims (campaign_id, expires_at)
    WHERE status = 'granted' AND redeemed_at IS NULL AND released_at IS NULL AND expires_at IS NOT NULL AND NOT seat_kept;

CREATE OR REPLACE FUNCTION campaigns_due()
RETURNS TABLE (campaign_id uuid, workspace_id uuid)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public AS $$
    SELECT c.id, c.workspace_id FROM public.campaigns c
    WHERE c.status = 'open' AND c.closes_at > now() AND EXISTS (
        SELECT 1 FROM public.claims cl WHERE cl.campaign_id = c.id AND cl.status = 'granted' AND NOT cl.seat_kept
          AND cl.redeemed_at IS NULL AND cl.released_at IS NULL AND cl.auto_used_at IS NULL AND cl.expires_at <= now())
$$;
