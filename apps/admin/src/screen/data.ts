// What the executive dashboard reads, and its small calculations.
// Days are Thai calendar days written "2026-12-07".

export type CouponState = 'ending' | 'full' | 'few_claims' | 'few_used' | 'ok';
export type Source = 'banner' | 'shelf' | 'search' | 'near' | 'shop' | 'link' | '';

export interface Coupon {
  id: string;
  title: string;
  shop: string;
  imageUrl: string;
  claims: number; // today
  used: number; // today
  views: number; // today
  left: number;
  capacity: number;
  hour: number; // taken in the last 60 minutes
  allUsed: number; // since the campaign began
  by: Partial<Record<Source, number>>;
  closesAt: string;
  state: CouponState;
}

export interface Word {
  word: string;
  n: number;
  was: number;
}

export interface FeedEvent {
  at: string;
  kind: 'claim' | 'used' | 'search' | 'miss';
  title?: string;
  shop?: string;
  word?: string;
}

export interface Now {
  now: string;
  coupons: Coupon[];
  span: 'hour' | 'day';
  words: Word[];
  missing: Word[];
  feed: FeedEvent[];
}

export type Metric = 'open' | 'view' | 'claim' | 'used';
export interface Series {
  today: number[];
  past: number[]; // the same weekday last week
  soFar: number; // past, up to the same time of day
  from: string; // '' = last week can be compared; else the first day it can be
}
export interface AppData {
  now: string;
  series: Record<Metric, Series>;
  places: { source: Source; n: number; coupons: Named[] }[];
}

export interface Named {
  title: string;
  n: number;
}

export type Days = Record<string, [number, number]>; // [taken, used]

export interface Ranked {
  id: string;
  title: string;
  shop: string;
  imageUrl: string;
  category: string;
  closesAt: string;
  ended: boolean;
  days: Days;
  old: number;
}

export interface Redeemed {
  now: string;
  coupons: Ranked[];
}

export interface CampaignDetail {
  now: string;
  days: Days;
  words: Word[];
}

export interface WordDetail {
  today: number;
  opened: number;
  claimed: number;
  coupons: Named[];
  next: Named[];
}

export class ScreenError extends Error {
  constructor(
    public status: number,
    message: string,
  ) {
    super(message);
  }
}

const BASE = `${import.meta.env.VITE_API_URL ?? ''}/v1/admin/dashboard`;

async function call<T>(path: string, init?: RequestInit): Promise<T> {
  const stop = new AbortController();
  const timer = window.setTimeout(() => stop.abort(), 10000);
  try {
    const res = await fetch(BASE + path, { credentials: 'same-origin', signal: stop.signal, ...init });
    const data = await res.json().catch(() => null);
    if (!res.ok || data === null) throw new ScreenError(res.status, data?.message ?? 'ระบบขัดข้อง');
    return data as T;
  } catch (e) {
    throw e instanceof ScreenError ? e : new ScreenError(0, 'เชื่อมต่อไม่ได้');
  } finally {
    window.clearTimeout(timer);
  }
}

export const dash = {
  open: (token: string) =>
    call('/open', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ token }) }),
  now: () => call<Now>('/now'),
  app: () => call<AppData>('/app'),
  redeemed: (p: Period) => call<Redeemed>(`/redeemed?from=${p.from}&to=${p.to}&pfrom=${p.pfrom}&pto=${p.pto}`),
  campaign: (id: string) => call<CampaignDetail>(`/campaigns/${id}`),
  word: (q: string) => call<WordDetail>(`/word?q=${encodeURIComponent(q)}`),
};

// ---- numbers ----

export const num = (n: number) => Math.round(n).toLocaleString('th-TH');
export const sum = (a: number[]) => a.reduce((x, y) => x + y, 0);
export const pc = (a: number, b: number) => (b ? Math.round((a * 100) / b) : 0);

/** Time until the coupons run out at the pace of the last hour. */
export function eta(c: Coupon): string {
  const h = c.left / c.hour;
  if (h < 1) return `${Math.max(1, Math.round(h * 60))} นาที`;
  return h < 48 ? `${h.toFixed(1)} ชม.` : `${num(h / 24)} วัน`;
}

// ---- days ----

const DAY = 864e5;
const ms = (d: string) => Date.parse(`${d}T00:00:00Z`);
export const addDays = (d: string, n: number) => new Date(ms(d) + n * DAY).toISOString().slice(0, 10);
export const daysBetween = (a: string, b: string) => Math.round((ms(b) - ms(a)) / DAY);
export const thaiDay = (at: number) => new Date(at + 7 * 36e5).toISOString().slice(0, 10);
export const fmtDay = (d: string, o: Intl.DateTimeFormatOptions = { day: 'numeric', month: 'short' }) =>
  new Date(ms(d)).toLocaleDateString('th-TH', { timeZone: 'UTC', ...o });
export const clock = (at: number) => new Date(at + 7 * 36e5).toISOString().slice(11, 19);
export const thaiHour = (at: number) => new Date(at + 7 * 36e5).getUTCHours();
const WEEKDAY = ['อาทิตย์', 'จันทร์', 'อังคาร', 'พุธ', 'พฤหัส', 'ศุกร์', 'เสาร์'];
const weekday = (d: string) => WEEKDAY[new Date(ms(d)).getUTCDay()];
export const lastWeekday = (d: string) => `${weekday(d)}ก่อน`;
export const dayName = (d: string) => `${weekday(d)} ${fmtDay(d)}`;

export function dayList(from: string, to: string): string[] {
  return Array.from({ length: daysBetween(from, to) + 1 }, (_, i) => addDays(from, i));
}

export const within = (days: Days, from: string, to: string, i: 0 | 1) =>
  sum(Object.entries(days).map(([d, v]) => (d >= from && d <= to ? v[i] : 0)));

// ---- periods ----

export type PeriodKind = 'day' | 'week' | 'month' | 'own';
export interface Period {
  from: string;
  to: string;
  pfrom: string; // compared with
  pto: string;
  name: string;
  than: string;
}

const range = (a: string, b: string) => (a === b ? fmtDay(a) : `${fmtDay(a)} – ${fmtDay(b)}`);
const min = (a: string, b: string) => (a < b ? a : b);

/**
 * The period `back` steps before the current one, and the one it is compared
 * with: always as many days and the same weekdays, since a Saturday is no
 * match for a Monday. So a month is compared with the days a whole number of
 * weeks earlier, not with the calendar month before.
 */
export function period(kind: PeriodKind, back: number, own: [string, string], today: string): Period {
  if (kind === 'day') {
    const d = addDays(today, -back);
    const p = addDays(d, -7);
    return { from: d, to: d, pfrom: p, pto: p, name: back ? dayName(d) : 'วันนี้', than: dayName(p) };
  }
  if (kind === 'week') {
    const monday = addDays(today, -((new Date(ms(today)).getUTCDay() + 6) % 7) - back * 7);
    const to = min(addDays(monday, 6), today);
    const name = `${back ? '' : 'สัปดาห์นี้ '}${range(monday, to)}`;
    return { from: monday, to, ...before(monday, to), name };
  }
  if (kind === 'month') {
    const [y, m] = today.split('-').map(Number);
    const first = (n: number) => new Date(Date.UTC(y, m - 1 + n, 1)).toISOString().slice(0, 10);
    const from = first(-back);
    const to = min(addDays(first(1 - back), -1), today);
    return { from, to, ...before(from, to), name: fmtDay(from, { month: 'long', year: 'numeric' }) };
  }
  const [from, to] = own;
  return { from, to, ...before(from, to), name: range(from, to) };
}

function before(from: string, to: string) {
  const back = Math.ceil((daysBetween(from, to) + 1) / 7) * 7;
  const [pfrom, pto] = [addDays(from, -back), addDays(to, -back)];
  return { pfrom, pto, than: pfrom === pto ? dayName(pfrom) : `${range(pfrom, pto)} (วันในสัปดาห์ตรงกัน)` };
}
