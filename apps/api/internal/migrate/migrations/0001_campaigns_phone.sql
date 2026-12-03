-- Phone verification, campaigns and the claim queue.
-- Runs as the Postgres owner role (see internal/migrate), never as app_user.

-- Users: LINE identity + verified phone ---------------------------------------
ALTER TABLE users ADD COLUMN IF NOT EXISTS line_user_id      text UNIQUE;
ALTER TABLE users ADD COLUMN IF NOT EXISTS picture_url       text NOT NULL DEFAULT '';
-- HMAC of the phone number: lets us enforce "one phone, one account" without
-- storing the number in plain text.
ALTER TABLE users ADD COLUMN IF NOT EXISTS phone_hash        bytea UNIQUE;
-- AES-GCM encrypted phone number (for contacting the user).
ALTER TABLE users ADD COLUMN IF NOT EXISTS phone_enc         bytea;
ALTER TABLE users ADD COLUMN IF NOT EXISTS phone_verified_at timestamptz;
ALTER TABLE users ADD COLUMN IF NOT EXISTS pdpa_consent_at   timestamptz;

-- Fix tenant policies from the initial schema. Once a connection has run
-- SET LOCAL app.workspace_id, later transactions on that pooled connection
-- see '' (not NULL), and ''::uuid raises an error. NULLIF makes it NULL,
-- which matches no rows.
DROP POLICY IF EXISTS tenant_isolation ON line_channels;
CREATE POLICY tenant_isolation ON line_channels
    USING (workspace_id = NULLIF(current_setting('app.workspace_id', true), '')::uuid)
    WITH CHECK (workspace_id = NULLIF(current_setting('app.workspace_id', true), '')::uuid);

DROP POLICY IF EXISTS tenant_isolation ON subscriptions;
CREATE POLICY tenant_isolation ON subscriptions
    USING (workspace_id = NULLIF(current_setting('app.workspace_id', true), '')::uuid)
    WITH CHECK (workspace_id = NULLIF(current_setting('app.workspace_id', true), '')::uuid);

-- Campaigns -------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS campaigns (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id  uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    title         text NOT NULL,
    description   text NOT NULL DEFAULT '',
    image_url     text NOT NULL DEFAULT '',
    capacity      integer NOT NULL CHECK (capacity > 0),
    granted_count integer NOT NULL DEFAULT 0 CHECK (granted_count >= 0),
    opens_at      timestamptz NOT NULL,
    closes_at     timestamptz NOT NULL,
    status        text NOT NULL DEFAULT 'open' CHECK (status IN ('draft', 'open', 'closed')),
    created_at    timestamptz NOT NULL DEFAULT now(),
    CHECK (closes_at > opens_at),
    CHECK (granted_count <= capacity)
);
CREATE INDEX IF NOT EXISTS campaigns_workspace_idx ON campaigns (workspace_id);

ALTER TABLE campaigns ENABLE ROW LEVEL SECURITY;
-- Anyone may read a published campaign (the LIFF page shows it before login).
DROP POLICY IF EXISTS campaigns_public_read ON campaigns;
CREATE POLICY campaigns_public_read ON campaigns FOR SELECT
    USING (status <> 'draft');
DROP POLICY IF EXISTS tenant_isolation ON campaigns;
CREATE POLICY tenant_isolation ON campaigns
    USING (workspace_id = NULLIF(current_setting('app.workspace_id', true), '')::uuid)
    WITH CHECK (workspace_id = NULLIF(current_setting('app.workspace_id', true), '')::uuid);

-- Claims: the outcome of each queued request ----------------------------------
CREATE TABLE IF NOT EXISTS claims (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    campaign_id  uuid NOT NULL REFERENCES campaigns(id) ON DELETE CASCADE,
    workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    user_id      uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    queue_no     bigint NOT NULL,
    status       text NOT NULL CHECK (status IN ('granted', 'full', 'rejected')),
    reason       text NOT NULL DEFAULT '',
    created_at   timestamptz NOT NULL DEFAULT now(),
    UNIQUE (campaign_id, user_id)   -- one result per person per campaign, even if a job is retried
);
CREATE INDEX IF NOT EXISTS claims_user_idx ON claims (user_id, created_at DESC);

ALTER TABLE claims ENABLE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS tenant_isolation ON claims;
CREATE POLICY tenant_isolation ON claims
    USING (workspace_id = NULLIF(current_setting('app.workspace_id', true), '')::uuid)
    WITH CHECK (workspace_id = NULLIF(current_setting('app.workspace_id', true), '')::uuid);
-- A user may read their own claims across all shops ("สิทธิ์ของฉัน").
DROP POLICY IF EXISTS own_claims ON claims;
CREATE POLICY own_claims ON claims FOR SELECT
    USING (user_id = NULLIF(current_setting('app.user_id', true), '')::uuid);

GRANT SELECT, INSERT, UPDATE, DELETE ON campaigns, claims TO app_user;
