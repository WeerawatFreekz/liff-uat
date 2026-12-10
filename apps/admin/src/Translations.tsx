// What customers read in English and Chinese: folded away under the Thai
// fields of a form. What is left empty is shown in Thai.
import type { I18n, Translation } from './api';
import { useState } from 'react';
import { ImageField } from './ImageField';

const LANGS = [
  ['en', 'อังกฤษ'],
  ['zh', 'จีนตัวย่อ'],
] as const;

export function TranslationFields({
  value,
  onChange,
  name,
  text,
  image,
  note,
}: {
  value: I18n;
  onChange: (v: I18n) => void;
  name: string; // what the title is called in this form
  text?: number; // rows of the description; none = it has no description
  image?: 'square' | 'wide'; // can have its own picture
  note?: string; // where the other texts are translated
}) {
  const done = LANGS.filter(([id]) => value[id]?.title).map(([, label]) => label);
  return (
    <details className="i18n">
      <summary>
        ภาษาอังกฤษ / จีน{' '}
        <span className="hint">{done.length ? `มีชื่อภาษา${done.join('และ')}แล้ว` : 'ยังไม่แปล ลูกค้าต่างชาติเห็นภาษาไทย'}</span>
      </summary>
      <p className="muted small">ช่องที่เว้นว่างจะแสดงภาษาไทย · แก้ข้อความไทยแล้ว อย่าลืมแก้คำแปลด้วย{note ? ` · ${note}` : ''}</p>
      {LANGS.map(([id, label]) => {
        const w = value[id] ?? {};
        const set = (part: Translation) => onChange({ ...value, [id]: { ...w, ...part } });
        return (
          <fieldset key={id} className="codes">
            <legend>{label}</legend>
            <label className="field">
              {name}
              <input lang={id} aria-label={`${name} (${label})`} value={w.title ?? ''} maxLength={200} onChange={(e) => set({ title: e.target.value })} />
            </label>
            {text && (
              <label className="field">
                รายละเอียด
                <textarea lang={id} aria-label={`รายละเอียด (${label})`} rows={text} value={w.description ?? ''} onChange={(e) => set({ description: e.target.value })} />
              </label>
            )}
            {image && <ImageField value={w.imageUrl ?? ''} onChange={(imageUrl) => set({ imageUrl })} hint="ใส่เมื่อรูปเดิมมีตัวหนังสือไทย ไม่ใส่ = ใช้รูปเดิม" wide={image === 'wide'} />}
          </fieldset>
        );
      })}
    </details>
  );
}

// A coupon's two long texts, on the tabs customers see, each in Thai and its
// translations in one place: no going down to the language section.
type TextTab = 'details' | 'conditions';
const TEXT_TABS: [TextTab, string, string][] = [
  ['details', 'รายละเอียด', 'ข้อเสนอคืออะไร ได้อะไร ใช้กับเมนูหรือสินค้าไหน'],
  ['conditions', 'เงื่อนไข', 'ข้อจำกัดการใช้ เช่น 1 สิทธิ์ต่อคน ใช้ร่วมกับโปรอื่นไม่ได้'],
];
const TEXT_LANGS = [['th', 'ไทย'], ...LANGS] as const;

export function TextTabs({
  tab,
  setTab,
  details,
  setDetails,
  conditions,
  setConditions,
  i18n,
  setI18n,
}: {
  tab: TextTab;
  setTab: (t: TextTab) => void;
  details: string;
  setDetails: (v: string) => void;
  conditions: string;
  setConditions: (v: string) => void;
  i18n: I18n;
  setI18n: (v: I18n) => void;
}) {
  const [lang, setLang] = useState<'th' | 'en' | 'zh'>('th');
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
      <div className="chips tt-langs" aria-label="ภาษา">
        {TEXT_LANGS.map(([id, name]) => (
          <button key={id} type="button" aria-pressed={lang === id} onClick={() => setLang(id)}>
            {name}
            {id !== 'th' && <span>{textOf(id).trim() ? ' ✓' : ''}</span>}
          </button>
        ))}
      </div>
      <span className="hint">
        {lang === 'th' ? hint : 'เว้นว่าง = ลูกค้าเห็นภาษาไทย · แก้ข้อความไทยแล้ว อย่าลืมแก้คำแปลด้วย'} · {value.length.toLocaleString('th-TH')} / 30,000
      </span>
      {/* no maxLength: it would cut a pasted text without a word */}
      <textarea
        rows={7}
        lang={lang}
        aria-label={`${label} (${TEXT_LANGS.find(([id]) => id === lang)![1]})`}
        value={value}
        onChange={(e) => set(e.target.value)}
      />
    </div>
  );
}
