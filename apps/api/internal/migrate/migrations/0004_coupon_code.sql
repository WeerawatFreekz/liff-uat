-- Each won coupon gets its own code, shown to the customer as a QR code, a
-- barcode and text so the shop can scan or type it into its own POS.
--
-- 10 characters from 32 letters/digits without look-alikes (no 0/O, 1/I),
-- about 50 random bits taken from gen_random_uuid() (a strong random source,
-- built in since PostgreSQL 13, no extension needed). Byte 6 is skipped: its
-- high bits hold the UUID version.
CREATE OR REPLACE FUNCTION new_coupon_code() RETURNS text
LANGUAGE sql VOLATILE AS $$
    SELECT string_agg(substr('ABCDEFGHJKLMNPQRSTUVWXYZ23456789', get_byte(u.b, i) % 32 + 1, 1), '' ORDER BY i)
    FROM (SELECT uuid_send(gen_random_uuid()) AS b) u,
         unnest(ARRAY[0, 1, 2, 3, 4, 5, 9, 10, 11, 12]) AS i
$$;

-- Existing claims get a code too (a volatile default is evaluated per row).
ALTER TABLE claims ADD COLUMN IF NOT EXISTS code text NOT NULL DEFAULT new_coupon_code();
CREATE UNIQUE INDEX IF NOT EXISTS claims_code_idx ON claims (code);
