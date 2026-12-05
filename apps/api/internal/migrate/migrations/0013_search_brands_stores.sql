-- Search: home-improvement stores and department stores for the brand
-- dictionary, so "ไทวัสดุ" or "บุญถาวร" with no campaign here says so and
-- shows the same kind of store, instead of a bare "not found". sells stays
-- narrow (the kind of store, not everything it stocks), so "เซ็นทรัล" does
-- not bring every fashion shop; plain "ห้าง" is left out too, as campaigns
-- say "เดินห้าง". Kept if the admin already has the name.
INSERT INTO search_brands (name, aliases, sells, category) VALUES
    ('ไทวัสดุ', ARRAY['ไทยวัสดุ', 'ไทวัส', 'thai watsadu', 'thaiwatsadu']::text[], ARRAY['วัสดุก่อสร้าง', 'ของแต่งบ้าน', 'เครื่องมือช่าง', 'home improvement']::text[], 'other'),
    ('บุญถาวร', ARRAY['บุญถาวอน', 'boonthavorn', 'boon thavorn']::text[], ARRAY['กระเบื้อง', 'สุขภัณฑ์', 'ของแต่งบ้าน', 'home improvement']::text[], 'other'),
    ('โฮมโปร', ARRAY['homepro', 'home pro', 'โฮมโปรฯ']::text[], ARRAY['ของแต่งบ้าน', 'เครื่องใช้ไฟฟ้า', 'วัสดุก่อสร้าง', 'home improvement']::text[], 'other'),
    ('โกลบอลเฮ้าส์', ARRAY['โกลบอลเฮาส์', 'global house', 'globalhouse']::text[], ARRAY['วัสดุก่อสร้าง', 'ของแต่งบ้าน', 'home improvement']::text[], 'other'),
    ('ดูโฮม', ARRAY['dohome', 'do home']::text[], ARRAY['วัสดุก่อสร้าง', 'ของแต่งบ้าน', 'home improvement']::text[], 'other'),
    ('อิเกีย', ARRAY['ikea', 'ไอเกีย', 'อีเกีย']::text[], ARRAY['เฟอร์นิเจอร์', 'ของแต่งบ้าน', 'furniture']::text[], 'other'),
    ('เซ็นทรัล', ARRAY['เซนทรัล', 'central', 'central department store', 'ห้างเซ็นทรัล']::text[], ARRAY['ห้างสรรพสินค้า', 'department store']::text[], 'other'),
    ('โรบินสัน', ARRAY['robinson', 'โรบินสันส์', 'ห้างโรบินสัน']::text[], ARRAY['ห้างสรรพสินค้า', 'department store']::text[], 'other')
ON CONFLICT (name) DO NOTHING;
