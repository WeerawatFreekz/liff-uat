// One question on a page: the parts the coupon and branch questions share.
import { useEffect, useRef, type ReactNode } from 'react';

export const nf = (n: number | string) => Number(n).toLocaleString('en-US');
export const whole = (v: string, most: number) => /^\d+$/.test(v) && +v >= 1 && +v <= most;

export function StepPage({
  name,
  back,
  step,
  of,
  onBack,
  foot,
  children,
}: {
  name: string; // changes with the page: focus goes to its heading
  back: string;
  step?: string; // "ข้อ 2 จาก 5"
  of?: [number, number];
  onBack: () => void;
  foot?: ReactNode;
  children: ReactNode;
}) {
  const body = useRef<HTMLDivElement>(null);
  useEffect(() => {
    scrollTo(0, 0);
    body.current?.querySelector<HTMLElement>('h1')?.focus({ preventScroll: true });
  }, [name]);
  return (
    <div className="steps">
      <div className="steps-top">
        <button className="link" type="button" onClick={onBack}>
          ‹ {back}
        </button>
        {step && <span className="muted">{step}</span>}
      </div>
      {of && (
        <div className="steps-bar" aria-hidden="true">
          {Array.from({ length: of[1] }, (_, i) => (
            <i key={i} className={i < of[0] ? 'on' : ''} />
          ))}
        </div>
      )}
      <div className="steps-body" ref={body}>
        {children}
      </div>
      {foot && <div className="steps-foot">{foot}</div>}
    </div>
  );
}

export function Tile({ on, title, note, pick, wide }: { on: boolean; title: string; note?: string; pick: () => void; wide?: boolean }) {
  return (
    <button type="button" className={wide ? 'tile wide' : 'tile'} aria-pressed={on} onClick={pick}>
      <b>{title}</b>
      {note && <span>{note}</span>}
    </button>
  );
}

export function Chip({ on, pick, children, more }: { on?: boolean; pick: () => void; children: ReactNode; more?: boolean }) {
  return (
    <button type="button" className={more ? 'chip more' : 'chip'} aria-pressed={more ? undefined : !!on} onClick={pick}>
      {children}
    </button>
  );
}

// A number to choose, or to type.
export function NumberPick({
  label,
  unit,
  choices,
  value,
  own,
  onChange,
  say = (n) => nf(n),
}: {
  label: string;
  unit: string;
  choices: number[];
  value: string;
  own: boolean; // typing their own
  onChange: (v: string, own: boolean) => void;
  say?: (n: number) => string;
}) {
  return (
    <>
      <div className="row">
        {choices.map((n) => (
          <Chip key={n} on={!own && value === String(n)} pick={() => onChange(String(n), false)}>
            {say(n)}
          </Chip>
        ))}
        <Chip on={own} pick={() => onChange('', true)}>
          ใส่เอง
        </Chip>
      </div>
      {own && <NumberBox label={label} unit={unit} value={value} onChange={(v) => onChange(v, true)} start />}
    </>
  );
}

export function NumberBox({
  label,
  unit,
  value,
  onChange,
  start,
  hint = 'พิมพ์ตัวเลข',
}: {
  label: string;
  unit: string;
  value: string;
  onChange: (v: string) => void;
  start?: boolean;
  hint?: string;
}) {
  return (
    <div className="unit-box">
      <input
        type="text"
        inputMode="numeric"
        maxLength={8}
        aria-label={`${label} (${unit})`}
        placeholder={hint}
        value={value}
        autoFocus={start}
        onChange={(e) => onChange(e.target.value.replace(/\D/g, ''))}
      />
      <b>{unit}</b>
    </div>
  );
}

// An answer already filled in, out of the way until someone wants to change it.
export function Fold({
  label,
  value,
  open,
  onOpen,
  children,
}: {
  label: string;
  value: string;
  open: boolean;
  onOpen: () => void;
  children: ReactNode;
}) {
  if (open) return <>{children}</>;
  return (
    <div className="fold">
      <span>
        <span className="muted">{label}</span>
        <b>{value}</b>
      </span>
      <button className="link" type="button" aria-label={`เปลี่ยน${label}`} onClick={onOpen}>
        เปลี่ยน
      </button>
    </div>
  );
}

export const WEEK = ['จันทร์', 'อังคาร', 'พุธ', 'พฤหัสบดี', 'ศุกร์', 'เสาร์', 'อาทิตย์'];

export function DayChips({ value, onChange }: { value: number[]; onChange: (v: number[]) => void }) {
  return (
    <div className="row">
      {WEEK.map((d, i) => (
        <Chip key={d} on={value.includes(i)} pick={() => onChange(value.includes(i) ? value.filter((x) => x !== i) : [...value, i].sort())}>
          {d}
        </Chip>
      ))}
    </div>
  );
}

// Opening hours, asked and never typed as a sentence.
export interface Hours {
  days: 'all' | 'week' | 'pick';
  pick: number[];
  full: boolean; // 24 hours
  from: string;
  to: string;
}
export const HOURS: Hours = { days: 'all', pick: [], full: false, from: '09:00', to: '18:00' };
export const hoursOk = (h: Hours) => (h.days !== 'pick' || h.pick.length > 0) && (h.full || (!!h.from && !!h.to && h.from !== h.to));
export const hoursText = (h: Hours) =>
  `${h.days === 'all' ? 'ทุกวัน' : h.days === 'week' ? 'จันทร์–ศุกร์' : h.pick.map((i) => WEEK[i]).join(', ')} ${h.full ? '24 ชั่วโมง' : `${h.from}–${h.to}`}`;

export function HoursAsk({ value, onChange }: { value: Hours; onChange: (h: Hours) => void }) {
  const set = (part: Partial<Hours>) => onChange({ ...value, ...part });
  return (
    <>
      <div className="ask">
        <h2>วันที่เปิด</h2>
        <div className="row">
          <Chip on={value.days === 'all'} pick={() => set({ days: 'all' })}>
            ทุกวัน
          </Chip>
          <Chip on={value.days === 'week'} pick={() => set({ days: 'week' })}>
            จันทร์ถึงศุกร์
          </Chip>
          <Chip on={value.days === 'pick'} pick={() => set({ days: 'pick' })}>
            เลือกวันเอง
          </Chip>
        </div>
        {value.days === 'pick' && <DayChips value={value.pick} onChange={(pick) => set({ pick })} />}
      </div>
      <div className="ask">
        <h2>เวลา</h2>
        <div className="row">
          <Chip on={!value.full} pick={() => set({ full: false })}>
            ตั้งเวลา
          </Chip>
          <Chip on={value.full} pick={() => set({ full: true })}>
            เปิด 24 ชั่วโมง
          </Chip>
        </div>
        {!value.full && (
          <div className="pair">
            <label className="field">
              เปิด
              <input type="time" value={value.from} onChange={(e) => set({ from: e.target.value })} />
            </label>
            <label className="field">
              ปิด
              <input type="time" value={value.to} onChange={(e) => set({ to: e.target.value })} />
            </label>
          </div>
        )}
      </div>
    </>
  );
}
