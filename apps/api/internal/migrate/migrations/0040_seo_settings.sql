-- What search engines and link previews (LINE, Facebook) show of the
-- customers' app on the web. Set in the console, "SEO และการแชร์". One row.
CREATE TABLE IF NOT EXISTS seo_settings (
    id                  boolean PRIMARY KEY DEFAULT true CHECK (id),
    title               text NOT NULL DEFAULT 'SLUXPOP | คูปองส่วนลดร้านอาหาร คาเฟ่ และร้านใกล้คุณ',
    description         text NOT NULL DEFAULT 'รวมคูปองส่วนลดจากร้านอาหาร คาเฟ่ ความงาม และที่เที่ยว ค้นหาดีลใกล้คุณ กดรับบนมือถือ แล้วแสดงที่ร้านเพื่อใช้ส่วนลด',
    image_url           text NOT NULL DEFAULT '',    -- 1200x630; '' = the app's own /og.png
    -- Search engines may list the site. Off until the real site opens: a
    -- test site must not compete with it.
    indexed             boolean NOT NULL DEFAULT false,
    google_verification text NOT NULL DEFAULT '',    -- Search Console, "HTML tag"
    updated_by          text NOT NULL DEFAULT '',
    updated_at          timestamptz NOT NULL DEFAULT now()
);
INSERT INTO seo_settings DEFAULT VALUES ON CONFLICT DO NOTHING;
GRANT SELECT, UPDATE ON seo_settings TO app_user;
