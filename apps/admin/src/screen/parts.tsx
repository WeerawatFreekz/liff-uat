import { useEffect, useRef, type ReactNode } from 'react';
import { noImage, noImageOnError } from '../noImage';
import { eta, fmtDay, num, pc, type Coupon, type CouponState } from './data';

export type Light = 'red' | 'yel' | 'ok';

// Each state has its own shape as well as its colour.
const MARK: Record<Light, [string, string]> = {
  red: ['M8 2h8l6 6v8l-6 6H8l-6-6V8Z', 'M12 7v6M12 17v.1'],
  yel: ['M12 2 23 21H1Z', 'M12 9v5M12 17.5v.1'],
  ok: ['M12 1a11 11 0 1 0 .01 0Z', 'M7 12.5l3.5 3.5L17 8.5'],
};
export const Mark = ({ k }: { k: Light }) => (
  <svg className="mk" viewBox="0 0 24 24" aria-hidden="true">
    <path d={MARK[k][0]} />
    <path d={MARK[k][1]} />
  </svg>
);

/** What a campaign's state means, in words. Seats cannot be added once people have claimed. */
export function needs(c: Coupon): { k: Light; short: string; what: string; so: string } {
  const states: Record<CouponState, () => { k: Light; short: string; what: string; so: string }> = {
    ending: () => ({
      k: 'red',
      short: 'ใกล้หมด',
      what: `สิทธิ์จะหมดใน ${eta(c)}`,
      so: `เหลือ ${num(c.left)} สิทธิ์ ควรเตรียมแคมเปญต่อไปไหม`,
    }),
    full: () => ({ k: 'yel', short: 'หมดแล้ว', what: 'สิทธิ์หมดแล้ว', so: 'ควรเปิดแคมเปญต่อไปไหม' }),
    few_claims: () => ({
      k: 'yel',
      short: 'คนรับน้อย',
      what: `คนดู ${num(c.views)} แต่รับแค่ ${pc(c.claims, c.views)}%`,
      so: 'ข้อเสนออาจยังไม่โดน',
    }),
    few_used: () => ({
      k: 'yel',
      short: 'ใช้จริงน้อย',
      what: `รับไปแล้ว มาใช้แค่ ${pc(c.allUsed, c.capacity - c.left)}%`,
      so: 'ควรเตือนให้มาใช้',
    }),
    ok: () => ({ k: 'ok', short: 'ปกติ', what: 'ปกติ', so: '' }),
  };
  return states[c.state]();
}

export const Badge = ({ c }: { c: Coupon }) => {
  const z = needs(c);
  return (
    <span className={z.k}>
      <Mark k={z.k} />
      {z.short}
    </span>
  );
};

/** A fall is yellow from 5%, red from 20%; small moves stay plain. */
export function Change({ now, was, none = 'เพิ่งเริ่ม' }: { now: number; was: number; none?: string }) {
  if (was < 1) return <span className="note">{none}</span>;
  const d = Math.round((now / was - 1) * 100);
  const k = d >= 5 ? 'ok' : d <= -20 ? 'red' : d <= -5 ? 'yel' : '';
  return <span className={k}>{d === 0 ? 'เท่าเดิม' : `${d > 0 ? '▲' : '▼'} ${num(Math.abs(d))}%`}</span>;
}

export const Pic = ({ src }: { src: string }) => (
  <img className="pic" src={src || noImage} alt="" onError={noImageOnError} />
);

export const Bar = ({ part }: { part: number }) => (
  <span className="bar">
    <i style={{ width: `${Math.min(100, Math.max(0, part * 100))}%` }} />
  </span>
);

export function Bars({ rows }: { rows: { name: string; n: number; text?: string }[] }) {
  const max = Math.max(1, ...rows.map((r) => r.n));
  return (
    <>
      {rows.map((r) => (
        <div className="row" key={r.name}>
          <span>{r.name}</span>
          <b>{r.text ?? num(r.n)}</b>
          <Bar part={r.n / max} />
        </div>
      ))}
    </>
  );
}

/** Steps people go through, each as a share of the step before. */
export const Steps = ({ rows }: { rows: [string, number][] }) => (
  <Bars
    rows={rows.map(([name, n], i) => ({
      name,
      n,
      text: i && rows[i - 1][1] ? `${num(n)} (${pc(n, rows[i - 1][1])}% ของขั้นก่อน)` : num(n),
    }))}
  />
);

export function DayBars({ days }: { days: { day: string; n: number }[] }) {
  const max = Math.max(1, ...days.map((x) => x.n));
  const few = days.length < 8;
  return (
    <div className={`days${few ? ' few' : ''}${days.length > 100 ? ' many' : ''}`}>
      {days.map((x) => (
        <i key={x.day} style={{ height: `${(x.n * 100) / max}%` }} data-t={`${fmtDay(x.day)}: ${num(x.n)}`}>
          {few && <u>{num(x.n)}</u>}
        </i>
      ))}
    </div>
  );
}

export function Detail({ title, lead, close, children }: { title: string; lead: ReactNode; close: () => void; children: ReactNode }) {
  const ref = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    const d = ref.current;
    if (d && !d.open) d.showModal();
  }, []);
  return (
    <dialog ref={ref} aria-labelledby="dtitle" onClose={close} onClick={(e) => e.target === ref.current && close()}>
      <div className="top">
        <h2 id="dtitle">{title}</h2>
        <button className="act" type="button" onClick={close}>
          ปิด
        </button>
      </div>
      <p className="note">{lead}</p>
      {children}
    </dialog>
  );
}
