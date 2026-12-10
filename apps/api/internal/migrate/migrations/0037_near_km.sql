-- "Near me": when a customer is in no place, the places within this many km
-- of them show their coupons as "near you". 0 = only the place they are in.
ALTER TABLE near_campaign ADD COLUMN IF NOT EXISTS nearby_km numeric(4,1) NOT NULL DEFAULT 5 CHECK (nearby_km BETWEEN 0 AND 50);
