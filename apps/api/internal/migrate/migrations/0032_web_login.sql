-- Signing in with a phone number (the LINE app and app.sluxpop.com alike).
-- The verified number owns the wallet; a LINE account is only a way in and,
-- later, a way to send messages. See internal/httpapi/login.go.

-- What the customer tells us after the first OTP. Encrypted like the phone
-- number (DATA_KEY); the birth date may be changed once by the customer.
ALTER TABLE users ADD COLUMN IF NOT EXISTS first_name_enc   bytea;
ALTER TABLE users ADD COLUMN IF NOT EXISTS last_name_enc    bytea;
ALTER TABLE users ADD COLUMN IF NOT EXISTS birth_date_enc   bytea;
ALTER TABLE users ADD COLUMN IF NOT EXISTS birth_date_edits smallint NOT NULL DEFAULT 0;
ALTER TABLE users ADD COLUMN IF NOT EXISTS profile_at       timestamptz;

-- Which version of the terms and privacy notice they accepted ('' = the
-- consent from before versions were kept).
ALTER TABLE users ADD COLUMN IF NOT EXISTS terms_version text NOT NULL DEFAULT '';
-- Whether the LINE account is a friend of the Official Account, when the
-- LINE app last told us (NULL = not known). For messages, later.
ALTER TABLE users ADD COLUMN IF NOT EXISTS line_friend    boolean;
ALTER TABLE users ADD COLUMN IF NOT EXISTS last_login_at  timestamptz;

-- How long a sign-in lasts, set in the console. One row.
CREATE TABLE IF NOT EXISTS login_settings (
    id                 boolean PRIMARY KEY DEFAULT true CHECK (id),
    -- app.sluxpop.com, "remember this device": ends after this long unused,
    -- and in any case this many days after the OTP.
    web_idle_minutes   integer NOT NULL DEFAULT 10080 CHECK (web_idle_minutes BETWEEN 5 AND 43200),
    web_max_days       integer NOT NULL DEFAULT 30    CHECK (web_max_days BETWEEN 1 AND 365),
    -- app.sluxpop.com without "remember this device" (a shared computer).
    web_short_minutes  integer NOT NULL DEFAULT 30    CHECK (web_short_minutes BETWEEN 5 AND 1440),
    -- In the LINE app: this many days after the OTP.
    line_max_days      integer NOT NULL DEFAULT 60    CHECK (line_max_days BETWEEN 1 AND 365),
    -- Youngest age that may use the app (0 = no limit). PDPA: under 10 always
    -- needs a parent's consent; the DPO decides the number.
    min_age            smallint NOT NULL DEFAULT 10   CHECK (min_age BETWEEN 0 AND 25),
    -- Links shown next to the consent box ('' = no link).
    terms_url          text NOT NULL DEFAULT '',
    privacy_url        text NOT NULL DEFAULT '',
    updated_by         text NOT NULL DEFAULT '',
    updated_at         timestamptz NOT NULL DEFAULT now()
);
INSERT INTO login_settings DEFAULT VALUES ON CONFLICT DO NOTHING;
GRANT SELECT, UPDATE ON login_settings TO app_user;
