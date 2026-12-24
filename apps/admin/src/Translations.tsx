// What customers read in English and Chinese, next to the Thai it translates.
// What is left empty is shown in Thai.
import type { I18n, Translation } from './api';
import { useState } from 'react';
import { ImageField } from './ImageField';

const LANGS = [
  ['en', 'อังกฤษ'],
  ['zh', 'จีนตัวย่อ'],
] as const;

// The language a form is showing; its fields change with it, so each text and
// its translations are in one place.
export type Lang = 'th' | 'en' | 'zh';
const LANG_NAMES = [['th', 'ไทย'], ...LANGS] as const;

export function LangSwitch({ lang, setLang, done }: { lang: Lang; setLang: (l: Lang) => void; done: (l: 'en' | 'zh') => boolean }) {
  return (
    <div className="lang-switch">
      <div className="chips" role="group" aria-label="ภาษาที่กำลังกรอก">
        {LANG_NAMES.map(([id, name]) => (
          <button key={id} type="button" aria-pressed={lang === id} onClick={() => setLang(id)}>
            {name}
            {id !== 'th' && <span>{done(id) ? ' ✓' : ''}</span>}
          </button>
        ))}
      </div>
      <p className="hint">
        {lang === 'th'
          ? 'กรอกภาษาไทยก่อน แล้วกดอังกฤษ / จีน เพื่อแปล ช่องที่เว้นว่างลูกค้าต่างชาติเห็นภาษาไทย'
          : 'ช่องที่เว้นว่างแสดงภาษาไทย · แก้ข้อความไทยแล้ว อย่าลืมแก้คำแปลด้วย'}
      </p>
    </div>
  );
}

// A coupon's two long texts, on the tabs customers see, in the language the
// form is showing.
type TextTab = 'details' | 'conditions';
const TEXT_TABS: [TextTab, string, string][] = [
  ['details', 'รายละเอียด', 'ข้อเสนอคืออะไร ได้อะไร ใช้กับเมนูหรือสินค้าไหน'],
  ['conditions', 'เงื่อนไข', 'ข้อจำกัดการใช้ เช่น 1 สิทธิ์ต่อคน ใช้ร่วมกับโปรอื่นไม่ได้'],
];

export function TextTabs({
  tab,
  setTab,
  details,
  setDetails,
  conditions,
  setConditions,
  i18n,
  setI18n,
  lang,
}: {
  lang: Lang;
  tab: TextTab;
  setTab: (t: TextTab) => void;
  details: string;
  setDetails: (v: string) => void;
  conditions: string;
  setConditions: (v: string) => void;
  i18n: I18n;
  setI18n: (v: I18n) => void;
}) {
  const key = tab === 'details' ? 'description' : 'conditions';
  const thai = tab === 'details' ? details : conditions;
  const textOf = (l: string) => (l === 'th' ? thai : (i18n[l as 'en' | 'zh']?.[key] ?? ''));
  const value = textOf(lang);
  const set = (v: string) => {
    if (lang === 'th') return tab === 'details' ? setDetails(v) : setConditions(v);
    setI18n({ ...i18n, [lang]: { ...i18n[lang], [key]: v } });
  };
  const [, label, hint] = TEXT_TABS.find(([id]) => id === tab)!;
  return (
    <div className="field text-tabs">
      <div className="tt-tabs" role="tablist" aria-label="ข้อความของคูปอง">
        {TEXT_TABS.map(([id, name]) => (
          <button key={id} type="button" role="tab" aria-selected={tab === id} onClick={() => setTab(id)}>
            {name}
            {!(id === 'details' ? details : conditions).trim() && <span className="tt-empty"> · ยังว่าง</span>}
          </button>
        ))}
      </div>
      <span className="hint">
        {lang === 'th' ? hint : 'เว้นว่าง = ลูกค้าเห็นภาษาไทย'} · {value.length.toLocaleString('th-TH')} / 30,000
      </span>
      {lang !== 'th' && thai.trim() && (
        <details className="thai-ref">
          <summary>ดูข้อความภาษาไทย</summary>
          <p>{thai}</p>
        </details>
      )}
      {/* no maxLength: it would cut a pasted text without a word */}
      <textarea
        rows={7}
        lang={lang}
        aria-label={`${label} (${LANG_NAMES.find(([id]) => id === lang)![1]})`}
        value={value}
        onChange={(e) => set(e.target.value)}
      />
    </div>
  );
}

interface LangText {
  label: string;
  hint?: string; // Thai only
  value: string; // Thai
  onChange?: (v: string) => void; // none = the Thai is set elsewhere: shown, not typed
  maxLength?: number;
  rows?: number; // a textarea
  autoFocus?: boolean;
  placeholder?: string; // Thai only
}

// A form's name, picture and text with the language switch above them: each
// thing and its translations in one place. Thai is typed first; the switch
// shows the same fields in English or Chinese, with the Thai beside them.
export function LangFields({
  i18n,
  setI18n,
  title,
  image,
  text,
  lang: shown,
  setLang: setShown,
}: {
  i18n: I18n;
  setI18n: (v: I18n) => void;
  title?: LangText; // none = the text is all there is
  image?: { value: string; onChange: (url: string) => void; hint: string; wide?: boolean };
  text?: LangText;
  lang?: Lang; // to follow it outside, e.g. in a preview
  setLang?: (l: Lang) => void;
}) {
  const [own, setOwn] = useState<Lang>('th');
  const lang = shown ?? own;
  const setLang = setShown ?? setOwn;
  const other = lang !== 'th' ? lang : null;
  const set = (part: Translation) => other && setI18n({ ...i18n, [other]: { ...i18n[other], ...part } });
  const langName = LANG_NAMES.find(([id]) => id === lang)![1];

  const field = (f: LangText, key: 'title' | 'description') => {
    const value = other ? (i18n[other]?.[key] ?? '') : f.value;
    const change = other ? (v: string) => set({ [key]: v }) : f.onChange;
    const props = {
      lang: other ?? undefined,
      value,
      maxLength: other && key === 'title' ? Math.max(f.maxLength ?? 0, 200) : f.maxLength,
      autoFocus: !other && f.autoFocus,
      placeholder: other ? undefined : f.placeholder,
      'aria-label': other ? `${f.label} (${langName})` : undefined,
    };
    return (
      <label className="field" key={`${key}-${lang}`}>
        <span>
          {f.label}
          {other && ` (${langName})`}{' '}
          <span className="hint">{other ? `ภาษาไทย: ${f.value.trim() ? (f.rows ? 'ดูด้านล่าง' : f.value) : '–'}` : f.hint}</span>
        </span>
        {other && f.rows && f.value.trim() ? (
          <details className="thai-ref">
            <summary>ดูข้อความภาษาไทย</summary>
            <p>{f.value}</p>
          </details>
        ) : null}
        {!change ? (
          <p className="readonly">{value || '–'}</p>
        ) : f.rows ? (
          <textarea rows={f.rows} {...props} onChange={(e) => change(e.target.value)} />
        ) : (
          <input {...props} onChange={(e) => change(e.target.value)} />
        )}
      </label>
    );
  };

  return (
    <>
      <LangSwitch lang={lang} setLang={setLang} done={(l) => !!(title ? i18n[l]?.title : i18n[l]?.description)} />
      {title && field(title, 'title')}
      {image &&
        (other ? (
          <ImageField
            key={other}
            value={i18n[other]?.imageUrl ?? ''}
            onChange={(imageUrl) => set({ imageUrl })}
            hint="ไม่บังคับ ใส่เมื่อรูปภาษาไทยมีตัวหนังสือไทย · ไม่ใส่ = ใช้รูปเดิม"
            wide={image.wide}
          />
        ) : (
          <ImageField value={image.value} onChange={image.onChange} hint={image.hint} wide={image.wide} />
        ))}
      {text && field(text, 'description')}
    </>
  );
}
