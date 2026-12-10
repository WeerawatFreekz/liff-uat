-- Where a customer comes in, for audiences later: LINE (the LIFF app) and/or
-- the web app. joined_via: the first way in; *_seen_at: the last sign-in
-- each way (set = has used it). Customers before this: those with a LINE
-- account came in through LINE (the web app is new), the others on the web.
ALTER TABLE users ADD COLUMN IF NOT EXISTS joined_via text NOT NULL DEFAULT ''
  CHECK (joined_via IN ('', 'line', 'web'));
ALTER TABLE users ADD COLUMN IF NOT EXISTS line_seen_at timestamptz;
ALTER TABLE users ADD COLUMN IF NOT EXISTS web_seen_at timestamptz;

UPDATE users SET joined_via = CASE WHEN line_user_id IS NOT NULL THEN 'line' ELSE 'web' END,
                 line_seen_at = CASE WHEN line_user_id IS NOT NULL THEN COALESCE(last_login_at, created_at) END
WHERE joined_via = '' AND deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS users_line_seen ON users (line_seen_at) WHERE line_seen_at IS NOT NULL;
CREATE INDEX IF NOT EXISTS users_web_seen ON users (web_seen_at) WHERE web_seen_at IS NOT NULL;
