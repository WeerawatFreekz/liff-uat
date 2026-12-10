-- Words testers looked for that found nothing or the wrong thing (approved
-- by the admin, 2026-12-10). New groups only where their first word is new,
-- like 0010; words added to existing groups only once.
INSERT INTO search_synonyms (words, kind)
SELECT w, k FROM (VALUES
    (ARRAY['บิงซู', 'bingsu', 'น้ำแข็งไส', 'เกล็ดหิมะ', '刨冰', '雪冰'], 'same'),
    (ARRAY['ไอศกรีม', 'ไอติม', 'ไอศครีม', 'ice cream', '冰淇淋', '雪糕'], 'same'),
    (ARRAY['ความงาม', 'อยากสวย', 'บิวตี้', 'beauty', '美容'], 'same'),
    (ARRAY['มิชลิน', 'michelin', 'มิชลินไกด์', '米其林'], 'same'),
    (ARRAY['ปีใหม่', 'new year', 'ส่งท้ายปี', 'เคาท์ดาวน์', 'countdown', '新年'], 'same'),
    (ARRAY['ง่วง', 'ง่วงนอน', 'กาแฟ', 'coffee'], 'related')
) AS s(w, k)
WHERE NOT EXISTS (SELECT 1 FROM search_synonyms g WHERE s.w[1] = ANY (g.words) AND g.kind = s.k);

UPDATE search_synonyms SET words = words || ARRAY['บับเบิ้ลที', 'บับเบิลที', 'ไข่มุก', '珍珠奶茶']
WHERE kind = 'same' AND 'bubble tea' = ANY (words) AND NOT 'บับเบิ้ลที' = ANY (words);
UPDATE search_synonyms SET words = words || ARRAY['折扣', '优惠']
WHERE kind = 'same' AND 'discount' = ANY (words) AND NOT '折扣' = ANY (words);
UPDATE search_synonyms SET words = words || ARRAY['电影', '电影院']
WHERE kind = 'same' AND 'cinema' = ANY (words) AND NOT '电影' = ANY (words);

INSERT INTO search_synonyms (words, kind)
SELECT w, k FROM (VALUES
    (ARRAY['พิซซ่า', 'พิซซา', 'พิซา', 'pizza', '披萨'], 'same')
) AS s(w, k)
WHERE NOT EXISTS (SELECT 1 FROM search_synonyms g WHERE s.w[1] = ANY (g.words) AND g.kind = s.k);

INSERT INTO search_synonyms (words, kind)
SELECT w, k FROM (VALUES
    (ARRAY['1 แถม 1', 'ซื้อ 1 แถม 1', '1แถม1', 'bogo', 'buy 1 get 1', 'buy one get one', '买一送一'], 'same')
) AS s(w, k)
WHERE NOT EXISTS (SELECT 1 FROM search_synonyms g WHERE s.w[1] = ANY (g.words) AND g.kind = s.k);
