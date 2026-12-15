-- Parts 4 and 5: helping a shop, and checking how coupons are used.

-- A branch closed for a while: its coupons cannot be claimed for it or used there.
ALTER TABLE branches ADD COLUMN IF NOT EXISTS paused_at   timestamptz;
ALTER TABLE branches ADD COLUMN IF NOT EXISTS paused_note text NOT NULL DEFAULT '' CHECK (length(paused_note) <= 300);

-- What SLUXPOP did to a shop, shown in the shop's back office: a branch code
-- changed, a branch closed or opened, an Admin acting as the shop.
CREATE TABLE IF NOT EXISTS shop_notices (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id uuid NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
    kind         text NOT NULL CHECK (kind IN ('code_reset', 'branch_paused', 'branch_resumed', 'act_start', 'act_end')),
    branch_id    uuid REFERENCES branches (id) ON DELETE SET NULL,
    title        text NOT NULL,
    body         text NOT NULL DEFAULT '' CHECK (length(body) <= 2000),
    by_admin     text NOT NULL DEFAULT '', -- the Admin's email
    created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS shop_notices_ws_idx ON shop_notices (workspace_id, created_at DESC);

-- An Admin acting as a shop: who, as what, why, and what they did. The pass
-- itself lives in Redis and ends at ends_at.
CREATE TABLE IF NOT EXISTS act_sessions (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id uuid NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
    admin_id     uuid REFERENCES admin_users (id) ON DELETE SET NULL,
    admin_email  text NOT NULL,
    role         text NOT NULL REFERENCES roles (id),
    branch_id    uuid REFERENCES branches (id) ON DELETE SET NULL,
    reason       text NOT NULL CHECK (length(reason) BETWEEN 3 AND 300),
    started_at   timestamptz NOT NULL DEFAULT now(),
    ends_at      timestamptz NOT NULL,
    ended_at     timestamptz,
    actions      text[] NOT NULL DEFAULT '{}'
);
CREATE INDEX IF NOT EXISTS act_sessions_ws_idx ON act_sessions (workspace_id, started_at DESC);

-- Codes typed wrong at a shop, per day: a code that is guessed or passed around shows here.
CREATE TABLE IF NOT EXISTS redeem_misses (
    workspace_id uuid NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
    day          date NOT NULL,
    kind         text NOT NULL CHECK (kind IN ('wrong_code', 'wrong_branch', 'branch_paused')),
    n            integer NOT NULL DEFAULT 0,
    PRIMARY KEY (workspace_id, day, kind)
);

-- A usage check an Admin looked into and closed, with what they found.
CREATE TABLE IF NOT EXISTS usage_reviews (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id uuid NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
    branch_id    uuid REFERENCES branches (id) ON DELETE CASCADE,
    kind         text NOT NULL,
    note         text NOT NULL CHECK (length(note) BETWEEN 3 AND 500),
    closed_by    text NOT NULL,
    closed_at    timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS usage_reviews_ws_idx ON usage_reviews (workspace_id, closed_at DESC);

-- For the report by method: events of a shop over a time.
CREATE INDEX IF NOT EXISTS redemption_events_ws_at_idx ON redemption_events (workspace_id, created_at DESC);

-- Coupons used per branch and how, uses undone at the counter, and coupons
-- whose time ran out unused, between t0 and t1; one shop or (NULL) every shop.
-- method '' rows carry only undone and timed_out.
CREATE OR REPLACE FUNCTION usage_by_branch(t0 timestamptz, t1 timestamptz, ws uuid)
RETURNS TABLE (workspace_id uuid, branch_id uuid, method text, used integer, undone integer, timed_out integer)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public AS $$
    SELECT x.w, x.b, x.m, sum(x.u)::int, sum(x.d)::int, sum(x.t)::int FROM (
        SELECT e.workspace_id AS w, e.branch_id AS b, e.method AS m, count(*) AS u, 0 AS d, 0 AS t
        FROM public.redemption_events e
        WHERE e.action = 'used' AND e.created_at >= t0 AND e.created_at < t1 AND (ws IS NULL OR e.workspace_id = ws)
        GROUP BY 1, 2, 3
        UNION ALL
        SELECT e.workspace_id, e.branch_id, '', 0, count(*), 0
        FROM public.redemption_events e
        WHERE e.action = 'unused' AND e.method = 'shop' AND e.created_at >= t0 AND e.created_at < t1 AND (ws IS NULL OR e.workspace_id = ws)
        GROUP BY 1, 2
        UNION ALL
        SELECT c.workspace_id, c.branch_id, '', 0, 0, count(*)
        FROM public.claims c
        WHERE c.status = 'granted' AND c.redeemed_at IS NULL AND c.expires_at >= t0 AND c.expires_at < least(t1, now())
          AND (ws IS NULL OR c.workspace_id = ws)
        GROUP BY 1, 2
    ) x GROUP BY 1, 2, 3
$$;
REVOKE ALL ON FUNCTION usage_by_branch(timestamptz, timestamptz, uuid) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION usage_by_branch(timestamptz, timestamptz, uuid) TO app_user;

GRANT SELECT, INSERT, UPDATE, DELETE ON shop_notices, act_sessions, redeem_misses, usage_reviews TO app_user;
