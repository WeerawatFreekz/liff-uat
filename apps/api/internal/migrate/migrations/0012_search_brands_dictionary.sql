-- Search, round 3: a brand dictionary, what the language model made of
-- search texts (for the admin to turn into dictionary entries), spellings.

-- Brands people search for, with or without campaigns here. aliases are
-- other ways to write the name (same thing: a campaign of a shop with that
-- name is a match); sells is what the brand offers (related: "สตาบัค" with
-- no Starbucks campaign shows other coffee under "ที่ใกล้เคียง").
CREATE TABLE IF NOT EXISTS search_brands (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name       text NOT NULL UNIQUE CHECK (length(name) BETWEEN 1 AND 60),
    aliases    text[] NOT NULL DEFAULT '{}' CHECK (cardinality(aliases) <= 20),
    sells      text[] NOT NULL DEFAULT '{}' CHECK (cardinality(sells) <= 10),
    category   text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

INSERT INTO search_brands (name, aliases, sells, category) VALUES
    ('สตาร์บัคส์', ARRAY['สตาบัค', 'สตาบัก', 'สตาร์บัค', 'สตาร์บัก', 'starbucks', 'starbuck']::text[], ARRAY['กาแฟ', 'คาเฟ่', 'coffee']::text[], 'drink'),
    ('คาเฟ่อเมซอน', ARRAY['อเมซอน', 'cafe amazon', 'café amazon']::text[], ARRAY['กาแฟ', 'คาเฟ่', 'coffee']::text[], 'drink'),
    ('แบล็คแคนยอน', ARRAY['black canyon', 'แบล็คแคนย่อน']::text[], ARRAY['กาแฟ', 'คาเฟ่', 'coffee']::text[], 'drink'),
    ('อินทนิล', ARRAY['inthanin']::text[], ARRAY['กาแฟ', 'coffee']::text[], 'drink'),
    ('ชาตรามือ', ARRAY['cha tra mue', 'chatramue', 'ชาตรา']::text[], ARRAY['ชาไทย', 'ชานม', 'tea']::text[], 'drink'),
    ('เคเอฟซี', ARRAY['kfc']::text[], ARRAY['ไก่ทอด', 'fried chicken']::text[], 'food'),
    ('แมคโดนัลด์', ARRAY['แมคโดนัล', 'แมคดี', 'mcdonald''s', 'mcdonalds', 'mcdonald', 'mc']::text[], ARRAY['เบอร์เกอร์', 'burger', 'ไก่ทอด']::text[], 'food'),
    ('เบอร์เกอร์คิง', ARRAY['burger king']::text[], ARRAY['เบอร์เกอร์', 'burger']::text[], 'food'),
    ('พิซซ่าฮัท', ARRAY['pizza hut']::text[], ARRAY['พิซซ่า', 'pizza']::text[], 'food'),
    ('เดอะพิซซ่าคอมปะนี', ARRAY['the pizza company', 'พิซซ่าคอมปะนี']::text[], ARRAY['พิซซ่า', 'pizza']::text[], 'food'),
    ('เอ็มเค', ARRAY['mk', 'mk restaurants', 'เอ็มเคสุกี้']::text[], ARRAY['สุกี้', 'ชาบู', 'shabu']::text[], 'food'),
    ('สุกี้ตี๋น้อย', ARRAY['ตี๋น้อย']::text[], ARRAY['สุกี้', 'ชาบู', 'shabu', 'บุฟเฟ่ต์']::text[], 'food'),
    ('บาร์บีคิวพลาซ่า', ARRAY['บาบีคิวพลาซ่า', 'bar b q plaza', 'barbq plaza']::text[], ARRAY['ปิ้งย่าง', 'bbq']::text[], 'food'),
    ('ซิซซ์เลอร์', ARRAY['ซิสเลอร์', 'sizzler']::text[], ARRAY['สเต็ก', 'steak', 'สลัด']::text[], 'food'),
    ('ฟูจิ', ARRAY['fuji']::text[], ARRAY['อาหารญี่ปุ่น', 'ซูชิ', 'sushi']::text[], 'food'),
    ('สเวนเซ่นส์', ARRAY['สเวนเซ่น', 'swensen''s', 'swensens']::text[], ARRAY['ไอศกรีม', 'ice cream', 'ของหวาน']::text[], 'dessert'),
    ('อาฟเตอร์ยู', ARRAY['after you']::text[], ARRAY['บิงซู', 'ของหวาน', 'dessert']::text[], 'dessert'),
    ('เมเจอร์ ซีนีเพล็กซ์', ARRAY['เมเจอร์', 'major cineplex']::text[], ARRAY['โรงหนัง', 'หนัง', 'cinema']::text[], 'lifestyle'),
    ('เอสเอฟ', ARRAY['sf cinema', 'เอสเอฟซีเนม่า']::text[], ARRAY['โรงหนัง', 'หนัง', 'cinema']::text[], 'lifestyle')
ON CONFLICT (name) DO NOTHING;

-- 0011 put these brands in related word groups, which made a campaign of
-- the brand itself only "related". Groups still exactly as seeded move to
-- the dictionary above; groups the admin changed stay.
DELETE FROM search_synonyms g USING (VALUES
    (ARRAY['สตาร์บัคส์', 'สตาบัค', 'สตาบัก', 'สตาร์บัค', 'สตาร์บัก', 'starbucks', 'starbuck', 'กาแฟ', 'คาเฟ่', 'coffee']),
    (ARRAY['คาเฟ่อเมซอน', 'อเมซอน', 'cafe amazon', 'กาแฟ', 'คาเฟ่', 'coffee']),
    (ARRAY['แบล็คแคนยอน', 'black canyon', 'กาแฟ', 'คาเฟ่', 'coffee']),
    (ARRAY['อินทนิล', 'inthanin', 'กาแฟ', 'coffee']),
    (ARRAY['ชาตรามือ', 'cha tra mue', 'chatramue', 'ชาไทย', 'ชานม', 'tea']),
    (ARRAY['เคเอฟซี', 'kfc', 'ไก่ทอด', 'fried chicken']),
    (ARRAY['แมคโดนัลด์', 'แมคโดนัล', 'แมคดี', 'mcdonald''s', 'mcdonalds', 'เบอร์เกอร์', 'burger', 'ไก่ทอด']),
    (ARRAY['เบอร์เกอร์คิง', 'burger king', 'เบอร์เกอร์', 'burger']),
    (ARRAY['พิซซ่าฮัท', 'pizza hut', 'พิซซ่า', 'pizza']),
    (ARRAY['เดอะพิซซ่าคอมปะนี', 'the pizza company', 'พิซซ่า', 'pizza']),
    (ARRAY['เอ็มเค', 'mk', 'mk restaurants', 'สุกี้', 'ชาบู', 'shabu']),
    (ARRAY['สุกี้ตี๋น้อย', 'ตี๋น้อย', 'สุกี้', 'ชาบู', 'shabu', 'บุฟเฟ่ต์']),
    (ARRAY['บาร์บีคิวพลาซ่า', 'บาบีคิวพลาซ่า', 'bar b q plaza', 'barbq plaza', 'ปิ้งย่าง', 'bbq']),
    (ARRAY['ซิซซ์เลอร์', 'ซิสเลอร์', 'sizzler', 'สเต็ก', 'steak', 'สลัด']),
    (ARRAY['ฟูจิ', 'fuji', 'อาหารญี่ปุ่น', 'ซูชิ', 'sushi']),
    (ARRAY['สเวนเซ่นส์', 'สเวนเซ่น', 'swensen''s', 'swensens', 'ไอศกรีม', 'ice cream', 'ของหวาน']),
    (ARRAY['อาฟเตอร์ยู', 'after you', 'บิงซู', 'ของหวาน', 'dessert']),
    (ARRAY['เมเจอร์', 'เมเจอร์ ซีนีเพล็กซ์', 'major cineplex', 'โรงหนัง', 'หนัง', 'cinema']),
    (ARRAY['เอสเอฟ', 'sf cinema', 'โรงหนัง', 'หนัง', 'cinema'])
) AS s(w)
WHERE g.kind = 'related' AND g.words = s.w;

-- What the language model made of a search text: one row per text, kept
-- 180 days after last use (worker). No person in it. The admin turns a good
-- answer into a word group or a brand, so the next search needs no model.
CREATE TABLE IF NOT EXISTS search_interpretations (
    query      text PRIMARY KEY,
    version    text NOT NULL,          -- prompt version
    model      text NOT NULL,
    result     jsonb NOT NULL,
    times      integer NOT NULL DEFAULT 1, -- searches answered with it (cache included)
    status     text NOT NULL DEFAULT 'new' CHECK (status IN ('new', 'promoted', 'dismissed')),
    first_at   timestamptz NOT NULL DEFAULT now(),
    last_at    timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS search_interpretations_last_idx ON search_interpretations (last_at);

GRANT SELECT, INSERT, UPDATE, DELETE ON search_brands, search_interpretations TO app_user;

-- 0009 seeded buffet as the same as food, so "บุฟเฟ่ต์" matched any
-- campaign that mentions อาหาร ("อาหารเช้า"). If that group is still as
-- seeded, buffet gets its own group (two spellings) and goes with food.
UPDATE search_synonyms SET words = ARRAY['อาหาร', 'ร้านอาหาร', 'food', 'restaurant']
WHERE kind = 'same' AND (words = ARRAY['อาหาร', 'ร้านอาหาร', 'food', 'restaurant', 'บุฟเฟ่ต์', 'buffet']
    OR words = ARRAY['อาหาร', 'ร้านอาหาร', 'food', 'restaurant', 'บุฟเฟ่ต์', 'buffet', 'บุฟเฟต์']);
INSERT INTO search_synonyms (words, kind)
SELECT w, k FROM (VALUES
    (ARRAY['บุฟเฟ่ต์', 'บุฟเฟต์', 'buffet', 'ไม่อั้น'], 'same'),
    (ARRAY['บุฟเฟ่ต์', 'บุฟเฟต์', 'buffet', 'อาหาร'], 'related')
) AS s(w, k)
WHERE NOT EXISTS (SELECT 1 FROM search_synonyms g WHERE s.w[1] = ANY (g.words) AND g.kind = s.k);
-- Groups the admin made with buffet: the other spelling too.
UPDATE search_synonyms SET words = words || ARRAY['บุฟเฟต์']
WHERE 'บุฟเฟ่ต์' = ANY (words) AND NOT 'บุฟเฟต์' = ANY (words) AND cardinality(words) < 20;
