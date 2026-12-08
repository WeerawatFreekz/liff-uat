// What customers read in English and Chinese: folded away under the Thai
// fields of a form. What is left empty is shown in Thai.
import type { I18n, Translation } from './api';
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
}: {
  value: I18n;
  onChange: (v: I18n) => void;
  name: string; // what the title is called in this form
  text?: number; // rows of the description; none = it has no description
  image?: 'square' | 'wide'; // can have its own picture
}) {
  const done = LANGS.filter(([id]) => value[id]?.title).map(([, label]) => label);
  return (
    <details className="i18n">
      <summary>
        ภาษาอังกฤษ / จีน{' '}
        <span className="hint">{done.length ? `มีชื่อภาษา${done.join('และ')}แล้ว` : 'ยังไม่แปล ลูกค้าต่างชาติเห็นภาษาไทย'}</span>
      </summary>
      <p className="muted small">ช่องที่เว้นว่างจะแสดงภาษาไทย · แก้ข้อความไทยแล้ว อย่าลืมแก้คำแปลด้วย</p>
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
