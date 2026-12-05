-- Search, round 2: same-meaning vs related word groups, search events
-- (search -> click -> claim, no people), and "searched X, found nothing,
-- searched Y" pairs the admin can turn into synonyms.

-- 'same': names, aliases, spellings, languages of one thing (Brew Lab = บรูแล็บ).
-- 'related': things that go together but are not the same (หมูกระทะ ~ ปิ้งย่าง);
-- they rank below the real thing.
ALTER TABLE search_synonyms ADD COLUMN IF NOT EXISTS kind text NOT NULL DEFAULT 'same'
    CHECK (kind IN ('same', 'related'));

-- One row per search, opened result and claim made from a search. No user
-- id, no session: search_id ties the three together and nothing to a person.
-- Kept 90 days (worker).
CREATE TABLE IF NOT EXISTS search_events (
    id          bigserial PRIMARY KEY,
    at          timestamptz NOT NULL DEFAULT now(),
    search_id   uuid NOT NULL,
    kind        text NOT NULL CHECK (kind IN ('search', 'click', 'claim')),
    query       text NOT NULL DEFAULT '',
    corrected   text NOT NULL DEFAULT '', -- what a typo was read as
    found       integer NOT NULL DEFAULT 0, -- matches shown (search)
    related     integer NOT NULL DEFAULT 0, -- "ใกล้เคียง" shown (search)
    campaign_id uuid REFERENCES campaigns(id) ON DELETE SET NULL
);
CREATE INDEX IF NOT EXISTS search_events_at_idx ON search_events (at);
CREATE INDEX IF NOT EXISTS search_events_search_idx ON search_events (search_id);

-- Someone searched prev, saw no match, and soon searched next. Many people
-- doing the same is a missing synonym, alias or typo: the admin decides.
CREATE TABLE IF NOT EXISTS search_refines (
    prev    text NOT NULL,
    next    text NOT NULL,
    times   integer NOT NULL DEFAULT 0,
    found   integer NOT NULL DEFAULT 0, -- of those, how often next found something
    last_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (prev, next)
);

GRANT SELECT, INSERT, UPDATE, DELETE ON search_events, search_refines TO app_user;
GRANT USAGE, SELECT ON SEQUENCE search_events_id_seq TO app_user;

-- More starting groups, each added only if its first word is in no group yet.
INSERT INTO search_synonyms (words, kind)
SELECT w, k FROM (VALUES
    (ARRAY['สุนัข', 'หมา', 'น้องหมา', 'dog', 'puppy'], 'same'),
    (ARRAY['แมว', 'น้องแมว', 'cat', 'kitten'], 'same'),
    (ARRAY['สัตว์เลี้ยง', 'pet', 'pets', 'grooming'], 'same'),
    (ARRAY['ชาบู', 'shabu', 'สุกี้', 'sukiyaki'], 'same'),
    (ARRAY['หมูกระทะ', 'หมูกะทะ', 'moo kata'], 'same'),
    (ARRAY['ปิ้งย่าง', 'หมูกระทะ', 'บาร์บีคิว', 'bbq', 'ยากินิคุ', 'yakiniku'], 'related'),
    (ARRAY['ราคาถูก', 'ถูก', 'ประหยัด', 'cheap', 'ส่วนลด', 'ลดราคา'], 'related')
) AS s(w, k)
WHERE NOT EXISTS (SELECT 1 FROM search_synonyms g WHERE s.w[1] = ANY (g.words) AND g.kind = s.k);
