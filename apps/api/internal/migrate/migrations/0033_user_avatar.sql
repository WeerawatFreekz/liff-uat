-- A picture the customer chose (Your details). It wins over the LINE
-- profile picture, which is refreshed each time they open the LINE app.
ALTER TABLE users ADD COLUMN IF NOT EXISTS avatar_url text NOT NULL DEFAULT '';
