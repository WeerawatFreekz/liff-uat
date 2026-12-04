-- Admin console accounts: email + password (Argon2id) + authenticator app (TOTP).
-- Platform-level tables, so no row-level security; only the API reaches them.

CREATE TABLE IF NOT EXISTS admin_users (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    email          text NOT NULL UNIQUE CHECK (email = lower(email)),
    password_hash  text,                       -- NULL until setup is finished
    totp_enc       bytea,                      -- authenticator secret, encrypted with a key from DATA_KEY
    totp_last_step bigint NOT NULL DEFAULT 0,  -- last accepted 30-second step: a code works only once
    status         text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'active', 'disabled')),
    failed_count   integer NOT NULL DEFAULT 0,
    locked_until   timestamptz,
    created_at     timestamptz NOT NULL DEFAULT now(),
    last_login_at  timestamptz
);

-- One-time links to set a password and pair the authenticator (invite or reset).
CREATE TABLE IF NOT EXISTS admin_setup_tokens (
    token_hash bytea PRIMARY KEY,               -- sha256 of the token; the token itself is never stored
    admin_id   uuid NOT NULL REFERENCES admin_users(id) ON DELETE CASCADE,
    expires_at timestamptz NOT NULL,
    used_at    timestamptz
);

CREATE TABLE IF NOT EXISTS admin_recovery_codes (
    admin_id  uuid NOT NULL REFERENCES admin_users(id) ON DELETE CASCADE,
    code_hash bytea NOT NULL,
    used_at   timestamptz,
    PRIMARY KEY (admin_id, code_hash)
);

CREATE TABLE IF NOT EXISTS admin_sessions (
    id_hash      bytea PRIMARY KEY,             -- sha256 of the cookie value
    admin_id     uuid NOT NULL REFERENCES admin_users(id) ON DELETE CASCADE,
    created_at   timestamptz NOT NULL DEFAULT now(),
    expires_at   timestamptz NOT NULL,
    last_seen_at timestamptz NOT NULL DEFAULT now(),
    ip           text NOT NULL DEFAULT '',
    user_agent   text NOT NULL DEFAULT '',
    revoked_at   timestamptz
);
CREATE INDEX IF NOT EXISTS admin_sessions_admin_idx ON admin_sessions (admin_id);

-- Who did what in the admin console.
CREATE TABLE IF NOT EXISTS admin_audit (
    id         bigserial PRIMARY KEY,
    admin_id   uuid REFERENCES admin_users(id) ON DELETE SET NULL,
    actor      text NOT NULL,                  -- email, "token" (scripts) or "-" (failed login)
    action     text NOT NULL,
    target     text NOT NULL DEFAULT '',
    ip         text NOT NULL DEFAULT '',
    detail     jsonb NOT NULL DEFAULT '{}',
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS admin_audit_time_idx ON admin_audit (created_at DESC);

GRANT SELECT, INSERT, UPDATE, DELETE ON admin_users, admin_setup_tokens, admin_recovery_codes, admin_sessions TO app_user;
GRANT SELECT, INSERT ON admin_audit TO app_user;   -- the app can add to the audit log but not rewrite it
GRANT USAGE ON SEQUENCE admin_audit_id_seq TO app_user;
