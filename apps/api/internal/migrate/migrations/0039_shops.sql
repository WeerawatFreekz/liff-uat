-- Shops that join by themselves: areas, what kind of place a place is, link
-- names, and a shop's application until SLUXPOP approves it.
-- The rules are in docs/shop-links-rules.md.

-- An area people name ("ลาดพร้าว"), not an official district. Only SLUXPOP
-- makes them. A mall, a market or a shop on its own is a place, in one area.
CREATE TABLE IF NOT EXISTS areas (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name       text NOT NULL,
    province   text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (province, name)
);

-- store: one shop on its own, its place is its own pin. Guessed once from the
-- size chosen in the console (200 m = a shop outside a mall, 1 km = a mall).
ALTER TABLE places ADD COLUMN IF NOT EXISTS kind text NOT NULL DEFAULT 'other'
    CHECK (kind IN ('mall', 'market', 'store', 'other'));
ALTER TABLE places ADD COLUMN IF NOT EXISTS area_id uuid REFERENCES areas(id);
CREATE INDEX IF NOT EXISTS places_area_idx ON places (area_id);
UPDATE places SET kind = CASE
    WHEN radius_m <= 200 THEN 'store'
    WHEN name ILIKE '%ตลาด%' OR name ILIKE '%market%' THEN 'market'
    WHEN radius_m = 1000 AND lat IS NOT NULL THEN 'mall'
    ELSE 'other' END;

ALTER TABLE branches ADD COLUMN IF NOT EXISTS floor text NOT NULL DEFAULT '';

-- What a shop tells about itself when it joins.
ALTER TABLE workspaces ADD COLUMN IF NOT EXISTS category  text NOT NULL DEFAULT '';
ALTER TABLE workspaces ADD COLUMN IF NOT EXISTS hours     text NOT NULL DEFAULT '';
ALTER TABLE workspaces ADD COLUMN IF NOT EXISTS line_oa   text NOT NULL DEFAULT '';
ALTER TABLE workspaces ADD COLUMN IF NOT EXISTS photo_url text NOT NULL DEFAULT '';

-- Every name that may stand at the end of a link, one list so that none is
-- used twice. shop: a shop's own name; a shop's earlier names stay here
-- (current = false) and are never given to another shop. The other kinds are
-- special names: kept from shops whether or not the area or place exists yet.
CREATE TABLE IF NOT EXISTS link_names (
    name         text PRIMARY KEY CHECK (name ~ '^[a-z0-9]+(-[a-z0-9]+)*$' AND length(name) BETWEEN 2 AND 30),
    kind         text NOT NULL CHECK (kind IN ('shop', 'area', 'place', 'brand', 'system', 'rude')),
    area_id      uuid REFERENCES areas(id) ON DELETE SET NULL,
    place_id     uuid REFERENCES places(id) ON DELETE SET NULL,
    workspace_id uuid REFERENCES workspaces(id) ON DELETE CASCADE,
    current      boolean NOT NULL DEFAULT true,
    note         text NOT NULL DEFAULT '',
    added_by     text NOT NULL DEFAULT '',
    created_at   timestamptz NOT NULL DEFAULT now(),
    CHECK ((kind = 'shop') = (workspace_id IS NOT NULL)),
    CHECK (area_id IS NULL OR kind = 'area'),
    CHECK (place_id IS NULL OR kind = 'place')
);
CREATE UNIQUE INDEX IF NOT EXISTS link_names_area_idx  ON link_names (area_id)      WHERE area_id IS NOT NULL;
CREATE UNIQUE INDEX IF NOT EXISTS link_names_place_idx ON link_names (place_id)     WHERE place_id IS NOT NULL;
CREATE UNIQUE INDEX IF NOT EXISTS link_names_shop_idx  ON link_names (workspace_id) WHERE kind = 'shop' AND current;

-- A shop asking to join. The phone number is the account's (verified by OTP).
-- rev goes up each time it is sent, so nobody approves what they did not see.
CREATE TABLE IF NOT EXISTS shop_applications (
    id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id          uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    status           text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'changes', 'approved', 'rejected')),
    rev              integer NOT NULL DEFAULT 1,
    shop_name        text NOT NULL,
    link_name        text NOT NULL DEFAULT '',   -- wished for; nothing is held until approved
    category         text NOT NULL,
    in_place         boolean NOT NULL,           -- in a mall or market; false = on the street
    place_id         uuid REFERENCES places(id) ON DELETE SET NULL,
    place_other      text NOT NULL DEFAULT '',   -- a mall or market not in our list
    floor            text NOT NULL DEFAULT '',
    area_id          uuid REFERENCES areas(id) ON DELETE SET NULL,
    area_other       text NOT NULL DEFAULT '',
    province         text NOT NULL DEFAULT '',
    lat              double precision CHECK (lat BETWEEN -90 AND 90),
    lng              double precision CHECK (lng BETWEEN -180 AND 180),
    photo_url        text NOT NULL DEFAULT '',
    hours            text NOT NULL DEFAULT '',
    line_oa          text NOT NULL DEFAULT '',
    contact_name_enc bytea,
    terms_version    text NOT NULL,
    terms_at         timestamptz NOT NULL DEFAULT now(),
    note             text NOT NULL DEFAULT '',   -- to the shop: what to change, or why not
    workspace_id     uuid REFERENCES workspaces(id) ON DELETE SET NULL,
    reviewed_by      text NOT NULL DEFAULT '',
    reviewed_at      timestamptz,
    submitted_at     timestamptz NOT NULL DEFAULT now(),
    created_at       timestamptz NOT NULL DEFAULT now(),
    CHECK ((lat IS NULL) = (lng IS NULL))
);
-- One at a time per person.
CREATE UNIQUE INDEX IF NOT EXISTS shop_applications_open_idx ON shop_applications (user_id) WHERE status IN ('pending', 'changes');
CREATE INDEX IF NOT EXISTS shop_applications_status_idx ON shop_applications (status, submitted_at);

GRANT SELECT, INSERT, UPDATE, DELETE ON areas, link_names, shop_applications TO app_user;

-- ---------------------------------------------------------------------------
-- Special names to begin with. The console adds to and removes from them.

INSERT INTO link_names (name, kind, note)
SELECT n, 'system', 'คำของระบบ' FROM unnest(ARRAY[
    'sluxpop', 'admin', 'administrator', 'api', 'app', 'www', 'mail', 'login', 'logout', 'signup', 'register', 'shop', 'shops',
    'store', 'stores', 'mall', 'market', 'area', 'areas', 'place', 'places', 'branch', 'near', 'nearby', 'nearme', 'map', 'maps',
    'qr', 'link', 'links', 'help', 'support', 'about', 'contact', 'terms', 'privacy', 'policy', 'coupon', 'coupons', 'deal', 'deals',
    'promo', 'promotion', 'promotions', 'discount', 'free', 'line', 'liff', 'official', 'test', 'demo', 'static', 'assets', 'images',
    'news', 'blog', 'home', 'search', 'wallet', 'account', 'profile', 'payment', 'billing', 'partner', 'partners', 'staff', 'system',
    'status', 'settings', 'null', 'undefined']) AS n
ON CONFLICT DO NOTHING;

INSERT INTO link_names (name, kind, note)
SELECT n, 'rude', 'คำไม่เหมาะสม' FROM unnest(ARRAY[
    'fuck', 'fucking', 'shit', 'bitch', 'asshole', 'porn', 'sex', 'xxx', 'kuy', 'kuay', 'hee', 'hia', 'yed',
    'casino', 'baccarat', 'slot', 'slots', 'pgslot', 'huay', 'gambling']) AS n
ON CONFLICT DO NOTHING;

INSERT INTO link_names (name, kind, note)
SELECT n, 'area', 'ชื่อย่านหรือเมือง' FROM unnest(ARRAY[
    'bangkok', 'siam', 'silom', 'sathorn', 'sathon', 'asok', 'asoke', 'sukhumvit', 'nana', 'phromphong', 'thonglor', 'thonglo', 'ekkamai',
    'phrakhanong', 'onnut', 'bangna', 'bangchak', 'udomsuk', 'ari', 'phayathai', 'ratchathewi', 'victory-monument', 'pratunam',
    'ratchaprasong', 'chidlom', 'phloenchit', 'ploenchit', 'samyan', 'charoenkrung', 'yaowarat', 'khaosan', 'banglamphu', 'ladprao',
    'latphrao', 'bangkapi', 'ramkhamhaeng', 'ratchada', 'huaikhwang', 'rama2', 'rama3', 'rama4', 'rama9', 'chatuchak', 'kaset',
    'ramintra', 'minburi', 'laksi', 'donmueang', 'rangsit', 'changwattana', 'chaengwattana', 'nonthaburi', 'pinklao', 'thonburi',
    'wongwianyai', 'talatphlu', 'bangkhae', 'nakhonpathom', 'samutprakan', 'ayutthaya', 'pattaya', 'chonburi', 'bangsaen', 'sriracha',
    'rayong', 'huahin', 'phuket', 'krabi', 'samui', 'hatyai', 'songkhla', 'chiangmai', 'nimman', 'chiangrai', 'khonkaen', 'korat',
    'khaoyai', 'udonthani', 'ubon', 'phitsanulok']) AS n
ON CONFLICT DO NOTHING;

INSERT INTO link_names (name, kind, note)
SELECT n, 'place', 'ชื่อห้างหรือตลาด' FROM unnest(ARRAY[
    'centralworld', 'central-ladprao', 'central-rama9', 'central-rama2', 'central-rama3', 'central-pinklao', 'central-embassy',
    'central-chidlom', 'central-eastville', 'central-westgate', 'central-village', 'central-bangna', 'iconsiam', 'siam-paragon',
    'siam-center', 'siam-discovery', 'siam-square', 'siamscape', 'mbk', 'mbk-center', 'emporium', 'emquartier', 'emsphere',
    'one-bangkok', 'terminal21', 'mega-bangna', 'the-mall', 'the-mall-bangkapi', 'the-mall-bangkhae', 'the-mall-ngamwongwan',
    'the-mall-thapra', 'the-mall-korat', 'fashion-island', 'the-promenade', 'future-park', 'zpell', 'seacon-square', 'seacon-bangkae',
    'paradise-park', 'gaysorn', 'platinum', 'union-mall', 'imperial-world', 'samyan-mitrtown', 'gateway-ekamai', 'gateway-bangsue',
    'the-street-ratchada', 'esplanade', 'asiatique', 'the-commons', 'jodd-fairs', 'jj-mall', 'chatuchak-market', 'or-tor-kor',
    'market-village', 'bluport', 'k-village', 'maya']) AS n
ON CONFLICT DO NOTHING;

INSERT INTO link_names (name, kind, note)
SELECT n, 'brand', 'ชื่อแบรนด์' FROM unnest(ARRAY[
    '7-eleven', 'seven-eleven', 'lotuss', 'big-c', 'makro', 'tops', 'family-mart', 'cj-more', 'boots', 'eveandboy', 'uniqlo', 'muji',
    'shopee', 'lazada', 'grab', 'grabfood', 'lineman', 'wongnai', 'foodpanda', 'truemoney', 'ais', 'dtac', 'apple', 'samsung',
    'google', 'facebook', 'instagram', 'tiktok', 'youtube', 'yayoi', 'oishi', 'shabushi', 'bonchon', 'dairy-queen', 'dunkin',
    'mister-donut', 'krispy-kreme', 'auntie-annes', 'chatime', 'gong-cha', 'mixue', 'haidilao', 'sushiro', 'katsuya', 'pepper-lunch',
    'santa-fe', 'punthai', 'all-cafe', 'true-coffee', 'tim-hortons', 'subway', 'texas-chicken', 'chesters', 'five-star-chicken']) AS n
ON CONFLICT DO NOTHING;

-- And the brands already in the search dictionary, by their names in English.
INSERT INTO link_names (name, kind, note)
SELECT DISTINCT ON (s.slug) s.slug, 'brand', s.brand FROM (
    SELECT b.name AS brand, trim(BOTH '-' FROM regexp_replace(translate(lower(a), 'é''’', 'e'), '[^a-z0-9]+', '-', 'g')) AS slug
    FROM search_brands b CROSS JOIN LATERAL unnest(b.aliases || b.name) AS a
    WHERE a !~ '[ก-๛]') AS s
WHERE length(s.slug) BETWEEN 3 AND 30
ORDER BY s.slug, s.brand
ON CONFLICT DO NOTHING;

-- Malls and markets there are already, by their English name.
INSERT INTO link_names (name, kind, place_id, note)
SELECT DISTINCT ON (s.slug) s.slug, 'place', s.id, s.name FROM (
    SELECT id, name, trim(BOTH '-' FROM regexp_replace(translate(lower(i18n -> 'en' ->> 'title'), '''’', ''), '[^a-z0-9]+', '-', 'g')) AS slug
    FROM places WHERE kind IN ('mall', 'market')) AS s
WHERE length(s.slug) BETWEEN 2 AND 30
ORDER BY s.slug, s.name
ON CONFLICT (name) DO UPDATE SET kind = 'place', place_id = EXCLUDED.place_id, note = EXCLUDED.note
    WHERE link_names.kind IN ('place', 'brand') AND link_names.place_id IS NULL;
