-- Search: more brands people type their own way ("กูเม่" for Gourmet
-- Market, seen in what people searched on UAT). Kept if the admin already
-- has the name.
INSERT INTO search_brands (name, aliases, sells, category) VALUES
    ('กูร์เมต์ มาร์เก็ต', ARRAY['กูเม่', 'กูเม่มาเกต', 'กูเมต์', 'กูร์เมต์', 'กูร์เม่', 'gourmet market', 'gourmet']::text[], ARRAY['ซูเปอร์มาร์เก็ต', 'ของสด', 'supermarket']::text[], 'other'),
    ('เดอะมอลล์', ARRAY['เดอะมอล', 'เดอะมอลล์ ไลฟ์สโตร์', 'the mall', 'themall', 'the mall lifestore']::text[], ARRAY['ห้างสรรพสินค้า', 'department store']::text[], 'other'),
    ('วัตสัน', ARRAY['วัตสันส์', 'วัตสัน', 'watsons', 'watson']::text[], ARRAY['เครื่องสำอาง', 'สกินแคร์', 'ร้านขายยา']::text[], 'beauty'),
    ('เซ็นทารา', ARRAY['เซนทารา', 'centara', 'centara hotels']::text[], ARRAY['โรงแรม', 'ที่พัก', 'รีสอร์ท', 'hotel']::text[], 'travel')
ON CONFLICT (name) DO NOTHING;
