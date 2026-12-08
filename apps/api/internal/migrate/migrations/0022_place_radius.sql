-- How far from its pin (metres) a customer still counts as being at a place: a
-- big mall is wide, a shop on its own or places next to each other are not.
ALTER TABLE places ADD COLUMN IF NOT EXISTS radius_m integer NOT NULL DEFAULT 1000 CHECK (radius_m BETWEEN 50 AND 5000);
