-- A copy of the customer's LINE picture in our bucket, made the first time
-- they come in through LINE, so the web app (which does not load LINE's
-- pictures) shows it too. Their own picture (avatar_url) still wins.
ALTER TABLE users ADD COLUMN IF NOT EXISTS line_avatar_url text NOT NULL DEFAULT '';
