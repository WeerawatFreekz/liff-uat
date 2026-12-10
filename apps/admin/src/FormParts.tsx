// Pieces shared by the coupon and campaign forms: the form split into parts,
// what customers will see next to it, what is still missing, and a save bar
// that stays on screen.
import type { ReactNode } from 'react';
import { noImage, noImageOnError } from './noImage';

// need: how much the section asks of the person filling the form.
// locked: it cannot change once customers have claimed.
const needLabel = { must: 'ต้องกรอก', show: 'ต้องมีก่อนลูกค้าเห็น', default: 'มีค่าเริ่มต้นแล้ว', optional: 'ไม่บังคับ', later: 'ทำหลังบันทึก' } as const;
export type Need = keyof typeof needLabel;

export function FormSection({
  id,
  title,
  text,
  need,
  locked,
  children,
}: {
  id: string;
  title: string;
  text?: string;
  need?: Need;
  locked?: boolean;
  children: ReactNode;
}) {
  return (
    <section className="card form fsec" id={id} aria-labelledby={`${id}-h`}>
      <header>
        <div className="fsec-title">
          <h2 id={`${id}-h`}>{title}</h2>
          {need && <span className={`need ${need}`}>{needLabel[need]}</span>}
        </div>
        {text && <p className="muted small">{text}</p>}
        {locked && (
          <p className="lock-note small">
            <span aria-hidden>🔒</span> แก้ไม่ได้หลังมีลูกค้ากดรับ ตรวจให้ถูกก่อนเผยแพร่
          </p>
        )}
      </header>
      {children}
    </section>
  );
}

export interface Check {
  label: string;
  done: boolean;
  to: string; // the section's id
  must?: boolean; // cannot be saved without it; others are advice
}

export function Checklist({ items }: { items: Check[] }) {
  const left = items.filter((c) => c.must && !c.done).length;
  return (
    <nav className="checklist" aria-label="สิ่งที่ต้องกรอก">
      <p className="small">
        <b>{left ? `ยังขาด ${left} อย่างก่อนบันทึก` : 'ข้อมูลที่จำเป็นครบแล้ว'}</b>
      </p>
      <ul>
        {items.map((c) => (
          <li key={c.label} className={c.done ? 'done' : c.must ? 'must' : 'tip'}>
            <a
              href={`#${c.to}`}
              onClick={(e) => {
                e.preventDefault(); // the hash is the console's own router
                const el = document.getElementById(c.to);
                el?.scrollIntoView({ behavior: 'smooth', block: 'start' });
                el?.querySelector<HTMLElement>('input:not([type=hidden]):not([disabled]), textarea, select, button')?.focus({ preventScroll: true });
              }}
            >
              <span className="mark" aria-hidden="true" />
              {c.label}
              <span className="sr-only">{c.done ? ' (มีแล้ว)' : c.must ? ' (ต้องกรอก)' : ' (แนะนำ)'}</span>
              {!c.done && !c.must && <span className="muted"> แนะนำ</span>}
            </a>
          </li>
        ))}
      </ul>
    </nav>
  );
}

/** Stays at the bottom of the screen; says why saving will not work yet. */
export function SaveBar({ problem, err, loud, children }: { problem: string; err: string; loud?: boolean; children: ReactNode }) {
  const red = !!err || (loud && !!problem);
  return (
    <div className="savebar">
      <p className={red ? 'err' : 'muted small'} role={red ? 'alert' : undefined} aria-live="polite">
        {err || (problem ? `ก่อนบันทึก: ${problem}` : '')}
      </p>
      <div className="row">{children}</div>
    </div>
  );
}

const thaiDate = new Intl.DateTimeFormat('th-TH', { day: 'numeric', month: 'short', year: '2-digit', hour: '2-digit', minute: '2-digit' });
/** A datetime-local value in Thai, e.g. 10 ธ.ค. 69 13:00 */
export const fmtLocal = (v: string) => {
  const d = new Date(v);
  return Number.isNaN(d.getTime()) ? '–' : thaiDate.format(d);
};
/** How long between two datetime-local values, in words. */
export function howLong(from: string, to: string): string {
  const h = Math.round((new Date(to).getTime() - new Date(from).getTime()) / 3600_000);
  if (!(h >= 0)) return '';
  const d = Math.floor(h / 24);
  const r = h % 24;
  return [d && `${d} วัน`, r && `${r} ชั่วโมง`].filter(Boolean).join(' ') || 'ไม่ถึงชั่วโมง';
}

export function CouponPreview({
  shop,
  title,
  imageUrl,
  description,
  conditions = '',
  seats,
  opensAt,
  closesAt,
}: {
  shop: string;
  title: string;
  imageUrl: string;
  description: string;
  conditions?: string;
  seats: number;
  opensAt: string;
  closesAt: string;
}) {
  const soon = new Date(opensAt).getTime() > Date.now();
  const n = Number.isFinite(seats) && seats > 0 ? seats.toLocaleString('th-TH') : '–';
  return (
    <figure className="preview-phone" aria-label="ตัวอย่างหน้าคูปองในแอป">
      <figcaption>ลูกค้าเห็นแบบนี้</figcaption>
      <div className="pv-screen">
        <div className="pv-hero">
          {imageUrl ? <img src={imageUrl} alt="" onError={noImageOnError} /> : <img src={noImage} alt="" className="pv-none" />}
        </div>
        <div className="pv-card">
          <span className={`pv-pill${soon ? ' soon' : ''}`}>{soon ? 'เร็ว ๆ นี้' : 'เปิดรับ'}</span>
          <p className="pv-left">
            <b>เหลือ {n}</b> <span>จาก {n}</span>
          </p>
          <div className="pv-bar" />
          <h3 className={title.trim() ? '' : 'empty'}>{title.trim() || 'ชื่อคูปอง'}</h3>
          <p className={`pv-shop${shop ? '' : ' empty'}`}>{shop || 'ชื่อร้าน'}</p>
          {conditions.trim() && (
            <p className="pv-tabs">
              <b>รายละเอียด</b>
              <span>เงื่อนไข</span>
            </p>
          )}
          {description.trim() && <p className="pv-desc">{description.trim()}</p>}
          <p className="pv-dates">
            เปิด {fmtLocal(opensAt)} · ปิด {fmtLocal(closesAt)}
          </p>
        </div>
        <div className="pv-btn">{soon ? 'ยังไม่เปิดรับ' : 'รับสิทธิ์'}</div>
      </div>
    </figure>
  );
}

export function CampaignPreview({ name, imageUrl, description, titles }: { name: string; imageUrl: string; description: string; titles: { title: string; image: string }[] }) {
  const img = imageUrl || titles.find((t) => t.image)?.image || '';
  return (
    <figure className="preview-phone" aria-label="ตัวอย่างแคมเปญในแอป">
      <figcaption>ลูกค้าเห็นแบบนี้</figcaption>
      <div className="pv-screen">
        <div className="pv-hero wide">{img ? <img src={img} alt="" onError={noImageOnError} /> : <img src={noImage} alt="" className="pv-none" />}</div>
        <div className="pv-card">
          <h3 className={name.trim() ? '' : 'empty'}>{name.trim() || 'ชื่อแคมเปญ'}</h3>
          {description.trim() && <p className="pv-desc">{description.trim()}</p>}
          <p className="pv-left">
            <b>{titles.length.toLocaleString('th-TH')} คูปอง</b>
          </p>
          <ul className="pv-list">
            {titles.slice(0, 4).map((t, i) => (
              <li key={i}>
                <img src={t.image || noImage} alt="" onError={noImageOnError} />
                <span>{t.title}</span>
              </li>
            ))}
            {titles.length > 4 && <li className="muted">และอีก {(titles.length - 4).toLocaleString('th-TH')} คูปอง</li>}
            {!titles.length && <li className="muted">ยังไม่ได้เลือกคูปอง</li>}
          </ul>
        </div>
      </div>
    </figure>
  );
}
