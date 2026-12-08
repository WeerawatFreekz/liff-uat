-- Places, a shop's branches at them, and seats per branch.

-- A place, shared by every shop there ("เดอะมอลล์บางกะปิ"). Its name, province
-- and tags are what customers can be grouped by.
CREATE TABLE IF NOT EXISTS places (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name       text NOT NULL UNIQUE,
    province   text NOT NULL,
    tags       text[] NOT NULL DEFAULT '{}',    -- district, area, road ...
    lat        double precision CHECK (lat BETWEEN -90 AND 90),
    lng        double precision CHECK (lng BETWEEN -180 AND 180),   -- for "near me"
    created_at timestamptz NOT NULL DEFAULT now(),
    CHECK ((lat IS NULL) = (lng IS NULL))
);
GRANT SELECT, INSERT, UPDATE, DELETE ON places TO app_user;

-- A shop's branch. Its code is typed by staff on the customer's phone and
-- says where the coupon is used, so it differs from the shop's other codes.
CREATE TABLE IF NOT EXISTS branches (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    place_id     uuid NOT NULL REFERENCES places(id),
    name         text NOT NULL,
    redeem_code  text NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now(),
    UNIQUE (workspace_id, name),
    UNIQUE (workspace_id, redeem_code)
);
CREATE INDEX IF NOT EXISTS branches_place_idx ON branches (place_id);

-- The branches a coupon works at. quota: seats of that branch; NULL for every
-- branch of the coupon = they share the coupon's seats.
CREATE TABLE IF NOT EXISTS campaign_branches (
    campaign_id  uuid NOT NULL REFERENCES campaigns(id) ON DELETE CASCADE,
    branch_id    uuid NOT NULL REFERENCES branches(id),
    workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    quota        integer CHECK (quota > 0),
    granted      integer NOT NULL DEFAULT 0,
    PRIMARY KEY (campaign_id, branch_id),
    CHECK (granted >= 0 AND (quota IS NULL OR granted <= quota))
);
CREATE INDEX IF NOT EXISTS campaign_branches_branch_idx ON campaign_branches (branch_id);

-- Read by the customers' pages across shops (as campaigns are); changed only
-- for the shop the API works for.
ALTER TABLE branches ENABLE ROW LEVEL SECURITY;
CREATE POLICY read_all ON branches FOR SELECT USING (true);
CREATE POLICY tenant_isolation ON branches
    USING (workspace_id = NULLIF(current_setting('app.workspace_id', true), '')::uuid)
    WITH CHECK (workspace_id = NULLIF(current_setting('app.workspace_id', true), '')::uuid);
ALTER TABLE campaign_branches ENABLE ROW LEVEL SECURITY;
CREATE POLICY read_all ON campaign_branches FOR SELECT USING (true);
CREATE POLICY tenant_isolation ON campaign_branches
    USING (workspace_id = NULLIF(current_setting('app.workspace_id', true), '')::uuid)
    WITH CHECK (workspace_id = NULLIF(current_setting('app.workspace_id', true), '')::uuid);
GRANT SELECT, INSERT, UPDATE, DELETE ON branches, campaign_branches TO app_user;

-- true: seats are per branch, and customers choose the branch when claiming.
ALTER TABLE campaigns ADD COLUMN IF NOT EXISTS branch_quota boolean NOT NULL DEFAULT false;
-- The branch chosen when claiming, and the one it was used at.
ALTER TABLE claims ADD COLUMN IF NOT EXISTS branch_id uuid REFERENCES branches(id);
ALTER TABLE claims ADD COLUMN IF NOT EXISTS used_branch_id uuid REFERENCES branches(id);
CREATE INDEX IF NOT EXISTS claims_branch_idx ON claims (branch_id) WHERE branch_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS claims_used_branch_idx ON claims (used_branch_id) WHERE used_branch_id IS NOT NULL;

-- The agreement to get offers now also covers the places a person claims or
-- uses coupons at. Those who agreed to the earlier text (their province only)
-- have to be asked again.
UPDATE users SET offers_consent_at = NULL WHERE offers_consent_at IS NOT NULL;

-- Across shops, counts only (see dash_claims in 0015).
CREATE OR REPLACE FUNCTION branch_counts()
RETURNS TABLE (branch_id uuid, taken integer, used integer)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public AS $$
    SELECT x.b, sum(x.t)::int, sum(x.u)::int FROM (
        SELECT c.branch_id AS b, count(*) AS t, 0 AS u FROM public.claims c
        WHERE c.status = 'granted' AND c.branch_id IS NOT NULL GROUP BY 1
        UNION ALL
        SELECT c.used_branch_id, 0, count(*) FROM public.claims c WHERE c.used_branch_id IS NOT NULL GROUP BY 1
    ) x GROUP BY 1
$$;

-- People who took a coupon for, or used one at, a place with the tag. agreed:
-- those who want offers over LINE.
CREATE OR REPLACE FUNCTION tag_people()
RETURNS TABLE (tag text, people integer, agreed integer)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public AS $$
    SELECT t.tag, count(DISTINCT c.user_id)::int,
           (count(DISTINCT c.user_id) FILTER (WHERE u.offers_consent_at IS NOT NULL))::int
    FROM public.claims c
    JOIN public.users u ON u.id = c.user_id
    JOIN public.branches b ON b.id IN (c.branch_id, c.used_branch_id)
    JOIN public.places p ON p.id = b.place_id
    CROSS JOIN LATERAL unnest(ARRAY[p.name, p.province] || p.tags) AS t(tag)
    WHERE c.status = 'granted' GROUP BY 1
$$;
REVOKE ALL ON FUNCTION branch_counts(), tag_people() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION branch_counts(), tag_people() TO app_user;
