-- Claims made from the "near me" page are counted as their own source.
ALTER TABLE claims DROP CONSTRAINT IF EXISTS claims_source_check;
ALTER TABLE claims ADD CONSTRAINT claims_source_check
    CHECK (source IN ('', 'banner', 'shelf', 'search', 'link', 'near'));
