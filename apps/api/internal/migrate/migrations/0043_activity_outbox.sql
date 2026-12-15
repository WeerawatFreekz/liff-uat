-- Activity log: who did what, to what, with what result.
--
-- This table is only a waiting room. The app adds rows in the same
-- transaction as the change they describe; the logs container takes them out
-- within seconds, writes them to its append-only files (hash-chained, then
-- R2) and deletes them here. The app can add rows but never read, change or
-- delete them, so a fault or break-in in the app cannot rewrite the record.
-- Never put codes, OTPs, tokens, passwords, keys, full phone numbers or LINE
-- IDs in here (see docs/roles-and-logs.md).
CREATE TABLE activity_outbox (
    id           bigserial PRIMARY KEY,
    at           timestamptz NOT NULL DEFAULT clock_timestamp(),
    request_id   text NOT NULL DEFAULT '' CHECK (length(request_id) <= 16),
    actor_type   text NOT NULL CHECK (actor_type IN ('customer', 'admin', 'token', 'shop', 'system')),
    actor_id     text NOT NULL DEFAULT '' CHECK (length(actor_id) <= 64),
    actor_role   text NOT NULL DEFAULT '' CHECK (length(actor_role) <= 32),
    act_as       text NOT NULL DEFAULT '' CHECK (length(act_as) <= 64),   -- Admin acting as a shop role (later)
    action       text NOT NULL CHECK (action ~ '^[a-z_]+(\.[a-z_]+)+$' AND length(action) <= 64),
    target_type  text NOT NULL DEFAULT '' CHECK (length(target_type) <= 32),
    target_id    text NOT NULL DEFAULT '' CHECK (length(target_id) <= 128),
    workspace_id text NOT NULL DEFAULT '' CHECK (length(workspace_id) <= 64),
    result       text NOT NULL CHECK (result IN ('ok', 'denied', 'failed')),
    reason       text NOT NULL DEFAULT '' CHECK (length(reason) <= 300),
    ip           text NOT NULL DEFAULT '' CHECK (length(ip) <= 64),
    detail       jsonb NOT NULL DEFAULT '{}' CHECK (octet_length(detail::text) <= 8192)
);

-- The database's default privileges (infra/postgres/init) give app_user
-- SELECT, INSERT, UPDATE and DELETE on every new table, so the GRANTs alone
-- never made a log append-only: take the rest back.
REVOKE ALL ON activity_outbox FROM app_user;
GRANT INSERT ON activity_outbox TO app_user;
REVOKE ALL ON SEQUENCE activity_outbox_id_seq FROM app_user;
GRANT USAGE ON SEQUENCE activity_outbox_id_seq TO app_user;

-- The same gap on the two older logs: the app may add and read lines, never
-- change or remove them. (Cascades from deleted claims or branches still
-- work: Postgres runs them as the table owner.)
REVOKE UPDATE, DELETE, TRUNCATE ON admin_audit, redemption_events FROM app_user;
