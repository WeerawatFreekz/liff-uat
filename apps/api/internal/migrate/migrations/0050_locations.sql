-- Where a shop is, in words people use: the station near it in Bangkok and the
-- provinces around it, the district and sub-district elsewhere. The names
-- themselves are in the code (httpapi/geo), not in tables.
-- An area (0039) is now a road or a spot people know ("เลียบด่วนรามอินทรา"),
-- chosen by a shop that is near no station. It is no longer needed to open one.

ALTER TABLE areas  ADD COLUMN IF NOT EXISTS district text NOT NULL DEFAULT '';
ALTER TABLE places ADD COLUMN IF NOT EXISTS district text NOT NULL DEFAULT '';

-- near_place: place_id is only what it is near; the shop is not inside it.
ALTER TABLE site_applications ADD COLUMN IF NOT EXISTS district   text NOT NULL DEFAULT '';
ALTER TABLE site_applications ADD COLUMN IF NOT EXISTS tambon     text NOT NULL DEFAULT '';
ALTER TABLE site_applications ADD COLUMN IF NOT EXISTS station    text NOT NULL DEFAULT '';
ALTER TABLE site_applications ADD COLUMN IF NOT EXISTS near_place boolean NOT NULL DEFAULT false;

ALTER TABLE shop_applications ADD COLUMN IF NOT EXISTS district   text NOT NULL DEFAULT '';
ALTER TABLE shop_applications ADD COLUMN IF NOT EXISTS tambon     text NOT NULL DEFAULT '';
ALTER TABLE shop_applications ADD COLUMN IF NOT EXISTS stations   text[] NOT NULL DEFAULT '{}';
ALTER TABLE shop_applications ADD COLUMN IF NOT EXISTS near_place boolean NOT NULL DEFAULT false;
