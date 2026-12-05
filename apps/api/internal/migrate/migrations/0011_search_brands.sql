-- Well-known brands people search for even when they have no campaign here.
-- Each is a "related" group with what the brand sells, so "สตาบัค" shows
-- other coffee under "ที่ใกล้เคียง" (never as a match, never another
-- shop's name). Thai spellings and common misspellings included. The admin
-- edits or deletes them like any group; each is added only if its first
-- word is in no group yet.
INSERT INTO search_synonyms (words, kind)
SELECT w, 'related' FROM (VALUES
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
WHERE NOT EXISTS (SELECT 1 FROM search_synonyms g WHERE s.w[1] = ANY (g.words));
