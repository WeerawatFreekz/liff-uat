-- Homepage: "Most popular" and "For you" shelves, and campaign categories.
--
-- popular: open campaigns ranked by how many people pressed "รับสิทธิ์" in the
--          last 3 days (counted by the worker in Redis, newer days weigh more).
-- for_you: per person, from what they looked at (kept in Redis, not here):
--          campaigns others viewed alongside them, same category, same shop.

ALTER TABLE home_shelves DROP CONSTRAINT IF EXISTS home_shelves_kind_check;
ALTER TABLE home_shelves ADD CONSTRAINT home_shelves_kind_check
    CHECK (kind IN ('manual', 'open_now', 'upcoming', 'ending_soon', 'newest', 'popular', 'for_you'));

-- One of a fixed list in the API (food, drink, dessert, ...); '' = not set.
ALTER TABLE campaigns ADD COLUMN IF NOT EXISTS category text NOT NULL DEFAULT '';
