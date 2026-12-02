-- Initial schema. Runs once on an empty volume.
-- Later changes go in versioned migrations, not in this file.

CREATE EXTENSION IF NOT EXISTS pgcrypto;

-- Platform-level tables (not tenant-scoped) ---------------------------------

CREATE TABLE users (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    email        text UNIQUE,
    display_name text NOT NULL DEFAULT '',
    created_at   timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE plans (
    id            text PRIMARY KEY,           -- e.g. liff_monthly, liff_app_yearly
    name          text NOT NULL,
    interval      text NOT NULL CHECK (interval IN ('month', 'year')),
    price_satang  integer NOT NULL CHECK (price_satang >= 0),
    features      jsonb NOT NULL DEFAULT '{}'
);

-- Tenant root: one row per subscribing business ("บ้าน" of each customer).
CREATE TABLE workspaces (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    slug       text NOT NULL UNIQUE,          -- used in URLs: shop-a.<domain>
    name       text NOT NULL,
    branding   jsonb NOT NULL DEFAULT '{}',   -- logo, colors
    status     text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'read_only', 'suspended')),
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE memberships (
    workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    user_id      uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role         text NOT NULL CHECK (role IN ('owner', 'admin', 'staff')),
    created_at   timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (workspace_id, user_id)
);
CREATE INDEX memberships_user_idx ON memberships (user_id);

CREATE TABLE subscriptions (
    id                 uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id       uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    plan_id            text NOT NULL REFERENCES plans(id),
    status             text NOT NULL CHECK (status IN ('trialing', 'active', 'past_due', 'canceled', 'expired')),
    current_period_end timestamptz NOT NULL,
    provider           text,                  -- stripe | omise
    provider_ref       text,
    created_at         timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX subscriptions_workspace_idx ON subscriptions (workspace_id);

-- Tenant-scoped tables ------------------------------------------------------
-- Every tenant table has workspace_id and an RLS policy on it. The API sets
-- app.workspace_id per transaction (platform.WithWorkspace).

CREATE TABLE line_channels (
    workspace_id    uuid PRIMARY KEY REFERENCES workspaces(id) ON DELETE CASCADE,
    liff_id         text NOT NULL,
    login_channel_id text NOT NULL,           -- checked against ID token "aud"
    created_at      timestamptz NOT NULL DEFAULT now()
);

ALTER TABLE line_channels ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON line_channels
    USING (workspace_id = current_setting('app.workspace_id', true)::uuid)
    WITH CHECK (workspace_id = current_setting('app.workspace_id', true)::uuid);

ALTER TABLE subscriptions ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON subscriptions
    USING (workspace_id = current_setting('app.workspace_id', true)::uuid)
    WITH CHECK (workspace_id = current_setting('app.workspace_id', true)::uuid);

-- Grants (tables created above, after the default privileges were set).
GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO app_user;
