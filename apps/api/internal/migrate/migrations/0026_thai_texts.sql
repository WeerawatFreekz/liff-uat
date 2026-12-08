-- The Thai texts can be changed too (Admin, ข้อความในแอป). Column thai stays the
-- text as it stands in the code.
ALTER TABLE app_texts DROP CONSTRAINT IF EXISTS app_texts_lang_check;
ALTER TABLE app_texts ADD CONSTRAINT app_texts_lang_check CHECK (lang IN ('th', 'en', 'zh'));
