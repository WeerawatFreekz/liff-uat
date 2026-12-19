-- A shop's free time: it starts when SLUXPOP approves the shop and ends at
-- midnight after its last day. NULL = no time limit (shops from before this,
-- and those on a package). New claims stop at the end, like at claim_cap;
-- coupons already claimed still work.
ALTER TABLE workspaces ADD COLUMN IF NOT EXISTS trial_started_at timestamptz;
ALTER TABLE workspaces ADD COLUMN IF NOT EXISTS trial_ends_at timestamptz;
-- When the team sent the shop its offer of a package. NULL = not yet.
ALTER TABLE workspaces ADD COLUMN IF NOT EXISTS trial_offered_at timestamptz;

-- What shops with a limit used since their free time began, for the console's
-- list. Claims are behind row-level security, so it says only these numbers.
-- redeemed: as redeemedSQL in the API counts it.
CREATE OR REPLACE FUNCTION trial_use(shop uuid)
RETURNS TABLE (workspace_id uuid, first_at timestamptz, last_at timestamptz, claimed integer, used integer)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public AS $$
    SELECT cl.workspace_id, min(cl.created_at), max(cl.created_at), count(*)::int,
           (count(*) FILTER (WHERE cl.redeemed_at IS NOT NULL OR (cl.released_at IS NULL AND cl.auto_used_at <= now())))::int
    FROM public.claims cl JOIN public.workspaces w ON w.id = cl.workspace_id
    WHERE (w.claim_cap IS NOT NULL OR w.trial_ends_at IS NOT NULL) AND (shop IS NULL OR w.id = shop)
      AND cl.status = 'granted' AND cl.created_at >= COALESCE(w.trial_started_at, '-infinity')
    GROUP BY 1
$$;
REVOKE ALL ON FUNCTION trial_use(uuid) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION trial_use(uuid) TO app_user;
