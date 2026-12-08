-- The app's own texts as admins changed them (Admin, คำแปลในแอป). thai is the
-- text it stands for; what is not here is as in internal/apptexts/texts.json.
CREATE TABLE IF NOT EXISTS app_texts (
    lang       text NOT NULL CHECK (lang IN ('en', 'zh')),
    thai       text NOT NULL,
    text       text NOT NULL CHECK (text <> ''),
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (lang, thai)
);
GRANT SELECT, INSERT, UPDATE, DELETE ON app_texts TO app_user;
