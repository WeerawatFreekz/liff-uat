-- Campaign search in LIFF.
--
-- The search itself runs in the API's memory over the live campaigns (a few
-- thousand at most), so it needs no search engine. Stored here:
--   tags             words the admin adds so a campaign is found by them
--   embedding        the campaign's meaning as numbers (BGE-M3, made by the
--                    worker when EMBED_URL is set); embedding_key says which
--                    model and text it was made from, to know when to redo it
--   search_synonyms  groups of words that mean the same (นวด / สปา / massage)
--   search_stats     per day and search text: searches, no results, clicks
--                    (no user ids: only totals)
--   search_clicks    which campaign people opened after searching a text, so
--                    those come first next time
ALTER TABLE campaigns ADD COLUMN IF NOT EXISTS tags text[] NOT NULL DEFAULT '{}';
ALTER TABLE campaigns ADD COLUMN IF NOT EXISTS embedding real[];
ALTER TABLE campaigns ADD COLUMN IF NOT EXISTS embedding_key text NOT NULL DEFAULT '';

CREATE TABLE IF NOT EXISTS search_synonyms (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    words      text[] NOT NULL CHECK (cardinality(words) BETWEEN 2 AND 20),
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS search_stats (
    day      date    NOT NULL,
    query    text    NOT NULL,
    searches integer NOT NULL DEFAULT 0,
    zero     integer NOT NULL DEFAULT 0,  -- searches that found nothing
    clicks   integer NOT NULL DEFAULT 0,
    PRIMARY KEY (day, query)
);

CREATE TABLE IF NOT EXISTS search_clicks (
    query       text    NOT NULL,
    campaign_id uuid    NOT NULL REFERENCES campaigns(id) ON DELETE CASCADE,
    clicks      integer NOT NULL DEFAULT 0,
    last_at     timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (query, campaign_id)
);

GRANT SELECT, INSERT, UPDATE, DELETE ON search_synonyms, search_stats, search_clicks TO app_user;

-- A starting set; the admin console edits them.
INSERT INTO search_synonyms (words)
SELECT w FROM (VALUES
    (ARRAY['นวด', 'สปา', 'massage', 'spa', 'ผ่อนคลาย']),
    (ARRAY['กาแฟ', 'คาเฟ่', 'coffee', 'cafe', 'ลาเต้', 'อเมริกาโน่']),
    (ARRAY['ชา', 'ชานม', 'tea', 'ชาไข่มุก', 'bubble tea']),
    (ARRAY['ขนม', 'เบเกอรี่', 'bakery', 'เค้ก', 'cake', 'ของหวาน', 'dessert']),
    (ARRAY['อาหาร', 'ร้านอาหาร', 'food', 'restaurant', 'บุฟเฟ่ต์', 'buffet']),
    (ARRAY['ฟิตเนส', 'ยิม', 'gym', 'fitness', 'ออกกำลังกาย', 'โยคะ', 'yoga']),
    (ARRAY['เสริมสวย', 'ทำผม', 'ตัดผม', 'salon', 'ร้านทำผม']),
    (ARRAY['ทำเล็บ', 'เล็บ', 'nail', 'nails']),
    (ARRAY['โรงแรม', 'ที่พัก', 'hotel', 'resort', 'รีสอร์ท']),
    (ARRAY['หนัง', 'ภาพยนตร์', 'โรงหนัง', 'movie', 'cinema']),
    (ARRAY['ส่วนลด', 'ลดราคา', 'discount', 'sale', 'โปรโมชั่น', 'โปร']),
    (ARRAY['ฟรี', 'free', 'แถม', 'ของแถม'])
) AS s(w)
WHERE NOT EXISTS (SELECT 1 FROM search_synonyms);
