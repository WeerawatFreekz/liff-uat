-- "Near me" is managed like a campaign: one row with its name, picture and
-- text. Its coupons come by themselves, from the shops' branches.
CREATE TABLE IF NOT EXISTS near_campaign (
    one         boolean PRIMARY KEY DEFAULT true CHECK (one),
    name        text NOT NULL,
    image_url   text NOT NULL DEFAULT '',
    description text NOT NULL DEFAULT '',
    active      boolean NOT NULL DEFAULT true
);
INSERT INTO near_campaign (name) VALUES ('คูปองใกล้ฉัน') ON CONFLICT DO NOTHING;

-- Coupons the admin took out of it.
CREATE TABLE IF NOT EXISTS near_hidden (
    campaign_id uuid PRIMARY KEY REFERENCES campaigns(id) ON DELETE CASCADE
);
GRANT SELECT, UPDATE ON near_campaign TO app_user;
GRANT SELECT, INSERT, DELETE ON near_hidden TO app_user;

-- Earlier names of a campaign: links to it (rich menu, messages) go by name
-- and must survive a rename.
ALTER TABLE series_info ADD COLUMN IF NOT EXISTS was text[] NOT NULL DEFAULT '{}';
