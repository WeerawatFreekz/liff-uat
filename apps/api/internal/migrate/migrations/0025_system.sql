-- Admin, สถานะระบบ.

-- The switch that stops every new claim; one row. Who and when are also in
-- admin_audit.
CREATE TABLE IF NOT EXISTS claims_pause (
    id         boolean PRIMARY KEY DEFAULT true CHECK (id),
    paused     boolean NOT NULL DEFAULT false,
    reason     text NOT NULL DEFAULT '',
    changed_by text NOT NULL DEFAULT '',
    changed_at timestamptz NOT NULL DEFAULT now()
);
INSERT INTO claims_pause DEFAULT VALUES ON CONFLICT DO NOTHING;
GRANT SELECT, UPDATE ON claims_pause TO app_user;

-- When the server's own jobs last succeeded. Written by scripts/db-backup.sh
-- and scripts/db-restore-test.sh, only read by the app.
CREATE TABLE IF NOT EXISTS system_jobs (
    name   text PRIMARY KEY,
    ok_at  timestamptz NOT NULL,
    detail text NOT NULL DEFAULT ''
);
GRANT SELECT ON system_jobs TO app_user;
