// The buttons of a "choose a category" shelf: each one's icon or picture,
// name in three languages, and where it leads inside the app.
import { useState } from 'react';
import { categories, type HomeButton, type HomeButtonTarget } from './api';
import { ImageField } from './ImageField';
import ICONS from '../../liff/src/icons.json';

const MAX = 16; // as in the API
const MAX_LABEL = 30;
// The customer app's hand-drawn icons that make sense on a button (as the API).
const ICON_CHOICES = ['food', 'drink', 'dessert', 'beauty', 'fashion', 'travel', 'lifestyle', 'other', 'gift', 'ticket', 'pin', 'search', 'home'] as const;
const CATS = categories.filter(([id]) => id);
const catName = (id: string) => CATS.find(([c]) => c === id)?.[1] ?? id;
const TARGETS: [HomeButtonTarget, string][] = [
  ['category', 'หมวดหมู่'],
  ['series', 'แคมเปญ'],
  ['coupon', 'คูปอง'],
  ['search', 'คำค้นหา'],
];

export const defaultButtons = (): HomeButton[] => CATS.map(([id]) => ({ label: '', icon: id, image: '', target: 'category', value: id }));

interface Option {
  id: string;
  label: string;
}

export function Icon({ name }: { name: string }) {
  const d = (ICONS as Record<string, string[]>)[name] ?? (ICONS as Record<string, string[]>).other;
  return (
    <svg className="ic" viewBox="0 0 24 24" aria-hidden="true">
      <path className="ic-patch" d={d[0]} transform="translate(1.3 1.5)" />
      <path className="ic-line" d={d[1]} />
    </svg>
  );
}

const labelOf = (b: HomeButton) => b.label || (b.target === 'category' ? catName(b.value) : '');

function ButtonFace({ b }: { b: HomeButton }) {
  return (
    <span className="btn-face">
      <span className="category-icon">{b.image ? <img src={b.image} alt="" /> : <Icon name={b.icon || 'other'} />}</span>
      <span className={labelOf(b) ? '' : 'muted'}>{labelOf(b) || 'ชื่อปุ่ม'}</span>
    </span>
  );
}

export function ShelfButtons({
  value,
  onChange,
  series,
  coupons,
}: {
  value: HomeButton[] | null; // null = one per category
  onChange: (v: HomeButton[] | null) => void;
  series: Option[];
  coupons: Option[];
}) {
  const [open, setOpen] = useState<number | null>(null);
  const list = value ?? defaultButtons();
  const where = (b: HomeButton) => {
    const v = b.value;
    switch (b.target) {
      case 'category':
        return `หมวด ${catName(v)}`;
      case 'series':
        return `แคมเปญ ${series.find((o) => o.id === v)?.label ?? (v || '—')}`;
      case 'coupon':
        return `คูปอง ${coupons.find((o) => o.id === v)?.label ?? (v ? 'ที่ปิดไปแล้ว' : '—')}`;
      case 'search':
        return `ค้นหา "${v}"`;
    }
  };
  const set = (i: number, patch: Partial<HomeButton>) => onChange(list.map((b, j) => (j === i ? { ...b, ...patch } : b)));
  const move = (i: number, by: number) => {
    const next = [...list];
    [next[i], next[i + by]] = [next[i + by], next[i]];
    onChange(next);
    if (open === i) setOpen(i + by);
  };

  return (
    <fieldset className="codes buttons-editor">
      <legend>ปุ่มในแถวนี้</legend>
      <div>
        <p className="muted small">ลูกค้าเห็นแบบนี้ · ปุ่มที่ไม่มีคูปองเปิดรับจะซ่อนเอง</p>
        <div className="btn-preview">
          {list.map((b, i) => (
            <ButtonFace key={i} b={b} />
          ))}
        </div>
      </div>
      {value === null ? (
        <div className="row">
          <p className="muted small grow">ตอนนี้ใช้ปุ่มตั้งต้น: หนึ่งปุ่มต่อหมวด กดแล้วเห็นคูปองของหมวดนั้น</p>
          <button type="button" className="btn small" onClick={() => onChange(defaultButtons())}>
            ปรับแต่งปุ่ม
          </button>
        </div>
      ) : (
        <>
          <ul className="lines">
            {list.map((b, i) => (
              <li key={i}>
                <div className="btn-row">
                  <span className="category-icon small">{b.image ? <img src={b.image} alt="" /> : <Icon name={b.icon || 'other'} />}</span>
                  <span className="grow">
                    <b>{labelOf(b) || 'ยังไม่มีชื่อ'}</b>
                    <span className="muted small"> · {where(b)}</span>
                  </span>
                  <span className="actions">
                    <button type="button" className="btn ghost small" aria-label="เลื่อนขึ้น" disabled={i === 0} onClick={() => move(i, -1)}>
                      ↑
                    </button>
                    <button type="button" className="btn ghost small" aria-label="เลื่อนลง" disabled={i === list.length - 1} onClick={() => move(i, 1)}>
                      ↓
                    </button>
                    <button type="button" className="btn ghost small" aria-expanded={open === i} onClick={() => setOpen(open === i ? null : i)}>
                      {open === i ? 'ปิด' : 'แก้ไข'}
                    </button>
                    <button
                      type="button"
                      className="btn ghost small"
                      aria-label={`ลบปุ่ม ${labelOf(b)}`}
                      disabled={list.length === 1}
                      onClick={() => {
                        onChange(list.filter((_, j) => j !== i));
                        setOpen(null);
                      }}
                    >
                      ลบ
                    </button>
                  </span>
                </div>
                {open === i && <ButtonForm b={b} set={(p) => set(i, p)} series={series} coupons={coupons} />}
              </li>
            ))}
          </ul>
          <div className="row">
            <button
              type="button"
              className="btn ghost small"
              disabled={list.length >= MAX}
              onClick={() => {
                onChange([...list, { label: '', icon: 'gift', image: '', target: 'search', value: '' }]);
                setOpen(list.length);
              }}
            >
              + เพิ่มปุ่ม
            </button>
            <span className="muted small grow">
              {list.length} / {MAX} ปุ่ม
            </span>
            <button
              type="button"
              className="btn link small"
              onClick={() => {
                if (confirm('กลับไปใช้ปุ่มตั้งต้น หนึ่งปุ่มต่อหมวด? ปุ่มที่ตั้งไว้จะหายเมื่อกดบันทึก')) {
                  onChange(null);
                  setOpen(null);
                }
              }}
            >
              กลับไปใช้ปุ่มตั้งต้น
            </button>
          </div>
        </>
      )}
    </fieldset>
  );
}

function ButtonForm({ b, set, series, coupons }: { b: HomeButton; set: (p: Partial<HomeButton>) => void; series: Option[]; coupons: Option[] }) {
  const tr = (lang: 'en' | 'zh', title: string) => set({ i18n: { ...b.i18n, [lang]: { ...b.i18n?.[lang], title } } });
  return (
    <div className="subform">
      <div className="field">
        กดแล้วไปที่
        <div className="seg" role="group" aria-label="กดแล้วไปที่">
          {TARGETS.map(([id, label]) => (
            <button
              key={id}
              type="button"
              aria-pressed={b.target === id}
              onClick={() => b.target !== id && set({ target: id, value: id === 'category' ? 'food' : '' })}
            >
              {label}
            </button>
          ))}
        </div>
      </div>
      {b.target === 'category' ? (
        <label className="field">
          หมวดหมู่ <span className="hint">เปิดหน้าค้นหาพร้อมเลือกหมวดนี้ไว้</span>
          <select value={b.value} onChange={(e) => set({ value: e.target.value })}>
            {CATS.map(([id, label]) => (
              <option key={id} value={id}>
                {label}
              </option>
            ))}
          </select>
        </label>
      ) : b.target === 'series' || b.target === 'coupon' ? (
        <label className="field">
          {b.target === 'series' ? 'แคมเปญ' : 'คูปอง'} <span className="hint">{b.target === 'series' ? 'เปิดหน้ารวมคูปองของแคมเปญ' : 'เปิดหน้าคูปองใบนี้'}</span>
          <select value={b.value} onChange={(e) => set({ value: e.target.value })}>
            <option value="">— เลือก —</option>
            {b.value && !(b.target === 'series' ? series : coupons).some((o) => o.id === b.value) && <option value={b.value}>ที่ปิดไปแล้ว</option>}
            {(b.target === 'series' ? series : coupons).map((o) => (
              <option key={o.id} value={o.id}>
                {o.label}
              </option>
            ))}
          </select>
        </label>
      ) : (
        <label className="field">
          คำค้นหา <span className="hint">เปิดหน้าค้นหาพร้อมคำนี้ เช่น ชาบู หรือ บุฟเฟ่ต์</span>
          <input value={b.value} maxLength={60} onChange={(e) => set({ value: e.target.value })} />
        </label>
      )}
      <label className="field">
        ชื่อปุ่ม{' '}
        <span className="hint">
          {b.target === 'category' ? 'เว้นว่าง = ชื่อหมวด แปลให้ครบ 3 ภาษาแล้ว' : 'สั้น ๆ 1–2 คำ'} · {b.label.length} / {MAX_LABEL}
        </span>
        <input value={b.label} maxLength={MAX_LABEL} placeholder={b.target === 'category' ? catName(b.value) : ''} onChange={(e) => set({ label: e.target.value })} />
      </label>
      {(b.label || b.target !== 'category') && (
        <div className="grid2">
          <label className="field">
            ชื่อภาษาอังกฤษ <span className="hint">เว้นว่าง = ใช้ภาษาไทย</span>
            <input lang="en" value={b.i18n?.en?.title ?? ''} maxLength={MAX_LABEL} onChange={(e) => tr('en', e.target.value)} />
          </label>
          <label className="field">
            ชื่อภาษาจีน <span className="hint">เว้นว่าง = ใช้ภาษาไทย</span>
            <input lang="zh" value={b.i18n?.zh?.title ?? ''} maxLength={MAX_LABEL} onChange={(e) => tr('zh', e.target.value)} />
          </label>
        </div>
      )}
      <div className="field">
        ไอคอน
        <div className="icon-grid" role="radiogroup" aria-label="ไอคอน">
          {ICON_CHOICES.map((name) => (
            <button
              key={name}
              type="button"
              role="radio"
              aria-checked={!b.image && b.icon === name}
              aria-label={name}
              className={!b.image && b.icon === name ? 'on' : ''}
              onClick={() => set({ icon: name, image: '' })}
            >
              <Icon name={name} />
            </button>
          ))}
        </div>
      </div>
      <ImageField value={b.image} onChange={(image) => set({ image })} hint="ใช้รูปแทนไอคอน · สี่เหลี่ยมจัตุรัส แสดงในวงกลม" />
    </div>
  );
}
