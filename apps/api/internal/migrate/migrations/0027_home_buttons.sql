-- The buttons of a "choose a category" shelf, set in the console: each one's
-- icon or picture, name and where it leads. NULL = one button per category.
ALTER TABLE home_shelves ADD COLUMN IF NOT EXISTS buttons jsonb;
