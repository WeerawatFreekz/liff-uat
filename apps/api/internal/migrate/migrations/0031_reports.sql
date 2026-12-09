-- Admin, รายงานทางอีเมล: reports an admin builds (filters, grouping, numbers)
-- and sends by email every day, week or month. Counts only, never people.

CREATE TABLE IF NOT EXISTS report_schedules (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name       text NOT NULL CHECK (length(name) BETWEEN 1 AND 120),
    spec       jsonb NOT NULL DEFAULT '{}',              -- filters, grouping, numbers (reports.Spec)
    every      text NOT NULL CHECK (every IN ('day', 'week', 'month')),
    weekday    smallint NOT NULL DEFAULT 1 CHECK (weekday BETWEEN 1 AND 7),   -- week: 1 = Monday
    monthday   smallint NOT NULL DEFAULT 1 CHECK (monthday BETWEEN 1 AND 28), -- month
    hour       smallint NOT NULL DEFAULT 8 CHECK (hour BETWEEN 0 AND 23),     -- Thai time
    recipients text[] NOT NULL DEFAULT '{}',
    enabled    boolean NOT NULL DEFAULT true,
    next_at    timestamptz,                               -- NULL when paused
    created_by text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_by text NOT NULL DEFAULT '',
    updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS report_schedules_next_idx ON report_schedules (next_at) WHERE enabled;

-- Every email sent, or tried.
CREATE TABLE IF NOT EXISTS report_sends (
    id          bigserial PRIMARY KEY,
    report_id   uuid NOT NULL REFERENCES report_schedules(id) ON DELETE CASCADE,
    at          timestamptz NOT NULL DEFAULT now(),
    period_from date NOT NULL,
    period_to   date NOT NULL,                 -- included
    recipients  text[] NOT NULL DEFAULT '{}',
    test        boolean NOT NULL DEFAULT false, -- "ส่งทดสอบถึงฉัน"
    ok          boolean NOT NULL,
    error       text NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS report_sends_report_idx ON report_sends (report_id, at DESC);

GRANT SELECT, INSERT, UPDATE, DELETE ON report_schedules, report_sends TO app_user;
GRANT USAGE, SELECT ON SEQUENCE report_sends_id_seq TO app_user;

-- claims is closed per shop. A report adds up shops, so this runs as the owner
-- and hands back counts only: taken (by created_at) and used (by redeemed_at)
-- in [t0, t1), per Thai day, campaign, source, and the branch and province it
-- was used at.
CREATE OR REPLACE FUNCTION report_claims(t0 timestamptz, t1 timestamptz)
RETURNS TABLE (day date, campaign_id uuid, source text, branch_id uuid, province text, granted integer, used integer)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public AS $$
    SELECT x.d, x.cid, x.s, x.b, x.p, sum(x.g)::int, sum(x.u)::int FROM (
        SELECT (c.created_at AT TIME ZONE 'Asia/Bangkok')::date AS d, c.campaign_id AS cid, c.source AS s,
               NULL::uuid AS b, ''::text AS p, count(*) AS g, 0 AS u
        FROM public.claims c
        WHERE c.status = 'granted' AND c.created_at >= t0 AND c.created_at < t1 GROUP BY 1, 2, 3
        UNION ALL
        SELECT (c.redeemed_at AT TIME ZONE 'Asia/Bangkok')::date, c.campaign_id, c.source,
               c.used_branch_id, coalesce(c.used_province, ''), 0, count(*)
        FROM public.claims c
        WHERE c.redeemed_at IS NOT NULL AND c.redeemed_at >= t0 AND c.redeemed_at < t1 GROUP BY 1, 2, 3, 4, 5
    ) x GROUP BY 1, 2, 3, 4, 5
$$;
REVOKE ALL ON FUNCTION report_claims(timestamptz, timestamptz) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION report_claims(timestamptz, timestamptz) TO app_user;
