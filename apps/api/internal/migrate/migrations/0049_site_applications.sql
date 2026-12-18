-- People asking to join from the website (sluxpop.com/apply): a shop, a
-- partner or a company. Nobody has signed in here: the phone number is only
-- what they typed. SLUXPOP reads it first; a shop's own full form
-- (shop_applications) comes after that.
CREATE TABLE IF NOT EXISTS site_applications (
    id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    ref              text NOT NULL UNIQUE,              -- what the applicant quotes: AP-7K2MQD
    send_id          uuid NOT NULL UNIQUE,              -- made by the page: sending again after a lost reply adds nothing
    status           text NOT NULL DEFAULT 'new' CHECK (status IN ('new', 'talking', 'approved', 'rejected')),
    rev              integer NOT NULL DEFAULT 1,        -- goes up each time the team saves, so nobody overwrites what they did not see
    role             text NOT NULL CHECK (role IN ('shop', 'partner', 'company')),
    kind             text NOT NULL DEFAULT '',          -- of partner or company
    name             text NOT NULL,                     -- shop, company or channel
    category         text NOT NULL DEFAULT '',          -- shop: same values as workspaces.category
    size             text NOT NULL DEFAULT '',          -- branches, shops looked after, or followers
    channel          text NOT NULL DEFAULT '',          -- creator: main channel
    profile_url      text NOT NULL DEFAULT '',          -- creator
    province         text NOT NULL,
    place_id         uuid REFERENCES places(id) ON DELETE SET NULL,
    area_id          uuid REFERENCES areas(id) ON DELETE SET NULL,
    place_other      text NOT NULL DEFAULT '',          -- a place we do not have
    contact_name_enc bytea,                             -- this and the four below: emptied 90 days after a refusal (worker)
    phone_enc        bytea,
    phone_hash       bytea,                             -- finds earlier ones of the same number
    email_enc        bytea,
    line_id_enc      bytea,
    src              text NOT NULL DEFAULT '',          -- where the link was: line, partner...
    note             text NOT NULL DEFAULT '',          -- the team's own; never shown to the applicant
    reviewed_by      text NOT NULL DEFAULT '',
    reviewed_at      timestamptz,
    -- The link a shop that passed is sent (shopinvite.go). It works once, for 7 days.
    invite_hash         bytea UNIQUE,                   -- sha256 of the token
    invite_expires_at   timestamptz,
    invited_by          text NOT NULL DEFAULT '',
    invite_user_id      uuid REFERENCES users(id) ON DELETE SET NULL,  -- the first account that opened it: nobody else can use it
    invite_claimed_at   timestamptz,
    invite_used_at      timestamptz,                    -- the full form was sent
    shop_application_id uuid REFERENCES shop_applications(id) ON DELETE SET NULL,  -- that form
    consent_version  text NOT NULL,
    consent_at       timestamptz NOT NULL DEFAULT now(),
    created_at       timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS site_applications_status_idx ON site_applications (status, created_at DESC);
CREATE INDEX IF NOT EXISTS site_applications_phone_idx ON site_applications (phone_hash);
CREATE INDEX IF NOT EXISTS site_applications_invite_user_idx ON site_applications (invite_user_id);
CREATE INDEX IF NOT EXISTS site_applications_shop_idx ON site_applications (shop_application_id);

GRANT SELECT, INSERT, UPDATE, DELETE ON site_applications TO app_user;
