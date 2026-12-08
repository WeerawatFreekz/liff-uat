-- What customers read, in other languages: {"en": {"title", "description",
-- "imageUrl"}, "zh": {…}}. Thai stays in the columns it has always been in and
-- is shown where a translation is missing. "title" is also the name of shops,
-- branches, places and campaigns.
ALTER TABLE campaigns     ADD COLUMN IF NOT EXISTS i18n jsonb NOT NULL DEFAULT '{}';
ALTER TABLE series_info   ADD COLUMN IF NOT EXISTS i18n jsonb NOT NULL DEFAULT '{}';
ALTER TABLE near_campaign ADD COLUMN IF NOT EXISTS i18n jsonb NOT NULL DEFAULT '{}';
ALTER TABLE home_banners  ADD COLUMN IF NOT EXISTS i18n jsonb NOT NULL DEFAULT '{}';
ALTER TABLE home_shelves  ADD COLUMN IF NOT EXISTS i18n jsonb NOT NULL DEFAULT '{}';
ALTER TABLE workspaces    ADD COLUMN IF NOT EXISTS i18n jsonb NOT NULL DEFAULT '{}';
ALTER TABLE branches      ADD COLUMN IF NOT EXISTS i18n jsonb NOT NULL DEFAULT '{}';
ALTER TABLE places        ADD COLUMN IF NOT EXISTS i18n jsonb NOT NULL DEFAULT '{}';
