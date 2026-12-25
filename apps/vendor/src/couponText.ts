// What a shop answered about a coupon, and the words it becomes in Thai,
// English and Chinese. The sentences are fixed, so numbers are always the
// shop's own; words the shop typed stay as typed in every language.
import type { Coupon, CouponInput } from './api';
import { WEEK, nf, whole } from './Steps';

export type Lang = 'th' | 'en' | 'zh';
export const LANGS: [Lang, string][] = [
  ['th', 'ไทย'],
  ['en', 'English'],
  ['zh', '中文'],
];
export type Kind = 'pct' | 'baht' | 'bogo' | 'free' | 'other';
export type CondKey = 'min' | 'cap' | 'day' | 'time' | 'book' | 'exc' | 'bill' | 'mix' | 'fresh' | 'oth';

export interface Answers {
  kind: Kind | '';
  n: string; // off: percent or baht
  gift: string;
  other: string;
  scope: 'all' | 'some' | '';
  item: string;
  price: string; // the usual price; "" = not given
  branches: string[]; // ids; empty = every branch
  seats: string;
  from: string; // 2026-12-25
  days: string; // "" = until was chosen
  until: string;
  use: 'now' | 'keep' | 'end';
  within: string; // minutes (now) or days (keep)
  by: 'staff' | 'self' | 'web';
  timer: string;
  url: string;
  conds: Partial<Record<CondKey, string>>; // day: "0,1,4"; time: "10:00-14:00"
  art: number | null; // a ready-made picture; null = the shop's own
}

export const today = () => new Date().toLocaleDateString('en-CA', { timeZone: 'Asia/Bangkok' });
export const dayOf = (iso: string) => new Date(iso).toLocaleDateString('en-CA', { timeZone: 'Asia/Bangkok' });
export const addDays = (day: string, n: number) => {
  const d = new Date(`${day}T00:00:00Z`);
  d.setUTCDate(d.getUTCDate() + n);
  return d.toISOString().slice(0, 10);
};
export const sayDay = (day: string, l: Lang = 'th') =>
  day
    ? new Date(`${day}T00:00:00Z`).toLocaleDateString({ th: 'th-TH', en: 'en-GB', zh: 'zh-CN' }[l], {
        day: 'numeric',
        month: 'short',
        year: 'numeric',
        timeZone: 'UTC',
      })
    : '';
export const endOf = (day: string) => `${day}T23:59:59+07:00`;

// The usual answers are given already: a shop only has to answer the first two.
export const blank = (): Answers => ({
  kind: '',
  n: '',
  gift: '',
  other: '',
  scope: '',
  item: '',
  price: '',
  branches: [],
  seats: '100',
  from: today(),
  days: '30',
  until: addDays(today(), 30),
  use: 'keep',
  within: '7',
  by: 'staff',
  timer: '15',
  url: '',
  conds: {},
  art: 0,
});

// Read back from the server, where they are kept as the page sent them.
export function answersOf(x: unknown): Answers | null {
  if (!x || typeof x !== 'object') return null;
  const a = { ...blank(), ...(x as Partial<Answers>) };
  return a.kind && Array.isArray(a.branches) && typeof a.conds === 'object' && a.conds ? a : null;
}

export const KINDS: Record<Kind, [string, string]> = {
  pct: ['ลดเป็น %', 'เช่น ลด 20%'],
  baht: ['ลดเป็นบาท', 'เช่น ลด 100 บาท'],
  bogo: ['ซื้อ 1 แถม 1', 'ได้เพิ่มอีก 1 ฟรี'],
  free: ['ของแถมฟรี', 'ของหรือบริการ'],
  other: ['อื่นๆ', 'พิมพ์เองได้เลย'],
};
export const USES: Record<Answers['use'], [string, string]> = {
  now: ['ใช้เลย', 'เหมาะกับแจกตอนลูกค้าอยู่ที่ร้าน'],
  keep: ['เก็บไว้ได้ระยะหนึ่ง', 'ให้เวลาลูกค้านัดหรือเดินทางมา'],
  end: ['ใช้วันไหนก็ได้จนหมดเขต', 'ไม่จำกัดเวลาหลังกดรับ'],
};
export const BYS: Record<Answers['by'], [string, string]> = {
  staff: ['พนักงานสแกน QR', 'หรือกรอกรหัสสาขาบนมือถือลูกค้า'],
  self: ['ลูกค้ากดใช้เอง', 'กดแล้วเริ่มจับเวลา โชว์หน้าจอให้พนักงานดู'],
  web: ['ใช้บนเว็บไซต์ของร้าน', 'ลูกค้านำรหัสไปใส่ตอนสั่งซื้อหรือจอง'],
};

const DAYS: Record<Exclude<Lang, 'th'>, string[]> = {
  en: ['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun'],
  zh: ['周一', '周二', '周三', '周四', '周五', '周六', '周日'],
};
export const pickedDays = (v = '') => (v ? v.split(',').map(Number) : []);
const daysIn = (v: string, l: Lang) =>
  v === '0,1,2,3,4'
    ? { th: 'จันทร์ถึงศุกร์', en: 'Mon to Fri', zh: '周一至周五' }[l]
    : pickedDays(v)
        .map((i) => (l === 'th' ? WEEK : DAYS[l])[i])
        .join(l === 'zh' ? '、' : ', ');
const half = (v: string, i: number) => v.split('-')[i] ?? '';

interface Cond {
  label: string;
  ask: string; // "" = nothing more to ask
  ok: (v: string) => boolean;
  say: (v: string, l: Lang) => string;
}
const yes = () => true;
const text = (v: string) => !!v.trim();
const amount = (v: string) => whole(v, 1e7);
export const CONDS: Record<CondKey, Cond> = {
  min: {
    label: 'มียอดซื้อขั้นต่ำ',
    ask: 'ซื้อขั้นต่ำกี่บาท',
    ok: amount,
    say: (v, l) => ({ th: `ซื้อขั้นต่ำ ${nf(v)} บาท`, en: `Minimum spend ฿${nf(v)}`, zh: `最低消费${nf(v)}泰铢` })[l],
  },
  cap: {
    label: 'จำกัดส่วนลดสูงสุด',
    ask: 'ลดสูงสุดกี่บาท',
    ok: amount,
    say: (v, l) => ({ th: `ลดสูงสุด ${nf(v)} บาท`, en: `Maximum discount ฿${nf(v)}`, zh: `最高优惠${nf(v)}泰铢` })[l],
  },
  day: {
    label: 'เฉพาะบางวัน',
    ask: 'ใช้ได้วันไหน',
    ok: text,
    say: (v, l) => ({ th: `ใช้ได้เฉพาะวัน${daysIn(v, l)}`, en: `Valid ${daysIn(v, l)} only`, zh: `仅限${daysIn(v, l)}使用` })[l],
  },
  time: {
    label: 'เฉพาะบางเวลา',
    ask: 'ใช้ได้ช่วงไหน',
    ok: (v) => !!half(v, 0) && !!half(v, 1) && half(v, 0) !== half(v, 1),
    say: (v, l) =>
      ({
        th: `ใช้ได้เวลา ${half(v, 0)} ถึง ${half(v, 1)} น.`,
        en: `Valid from ${half(v, 0)} to ${half(v, 1)}`,
        zh: `使用时间${half(v, 0)}至${half(v, 1)}`,
      })[l],
  },
  book: {
    label: 'ต้องจองล่วงหน้า',
    ask: 'ลูกค้าจองทางไหน',
    ok: text,
    say: (v, l) => ({ th: `ต้องจองล่วงหน้า: ${v.trim()}`, en: `Book in advance: ${v.trim()}`, zh: `需提前预约：${v.trim()}` })[l],
  },
  exc: {
    label: 'มีของที่ไม่ร่วมรายการ',
    ask: 'อะไรที่ใช้คูปองไม่ได้',
    ok: text,
    say: (v, l) => ({ th: `ไม่รวม ${v.trim()}`, en: `Excludes ${v.trim()}`, zh: `不包括${v.trim()}` })[l],
  },
  bill: {
    label: '1 สิทธิ์ต่อบิล',
    ask: '',
    ok: yes,
    say: (_, l) => ({ th: 'ใช้ได้ 1 สิทธิ์ต่อบิล', en: 'One coupon per bill', zh: '每单限用一张' })[l],
  },
  mix: {
    label: 'ห้ามใช้ร่วมโปรอื่น',
    ask: '',
    ok: yes,
    say: (_, l) => ({ th: 'ใช้ร่วมกับโปรอื่นไม่ได้', en: 'Cannot be combined with other offers', zh: '不可与其他优惠同时使用' })[l],
  },
  fresh: {
    label: 'เฉพาะลูกค้าใหม่',
    ask: '',
    ok: yes,
    say: (_, l) => ({ th: 'เฉพาะลูกค้าใหม่', en: 'New customers only', zh: '仅限新顾客' })[l],
  },
  oth: { label: 'อื่นๆ', ask: 'เงื่อนไขอื่น', ok: text, say: (v) => v.trim() },
};
export const condShown = (a: Answers, k: CondKey) => (k !== 'cap' || a.kind === 'pct') && (k !== 'exc' || a.scope === 'all');
export const condsOf = (a: Answers) => (Object.keys(CONDS) as CondKey[]).filter((k) => a.conds[k] !== undefined && condShown(a, k));

export const priced = (a: Answers) => a.scope === 'some' && (a.kind === 'pct' || a.kind === 'baht');
export const priceFault = (a: Answers) =>
  !priced(a) || a.price === ''
    ? ''
    : !whole(a.price, 1e7)
      ? 'ใส่ราคาเป็นเลขเต็ม'
      : a.kind === 'baht' && +a.n >= +a.price
        ? `ส่วนลด ${nf(a.n)} บาท มากกว่าหรือเท่ากับราคาปกติ`
        : '';
// net: what the customer pays; 0 = the usual price is not given, or nothing is left to pay.
export function net(a: Answers): number {
  if (!priced(a) || a.price === '' || priceFault(a)) return 0;
  const off = a.kind === 'baht' ? +a.n : (+a.price * +a.n) / 100;
  const cap = a.conds.cap !== undefined && condShown(a, 'cap') && amount(a.conds.cap) ? +a.conds.cap : Infinity;
  return Math.round((+a.price - Math.min(off, cap)) * 100) / 100;
}

const offOk = (a: Answers) => whole(a.n, a.kind === 'pct' ? 100 : 1e7);
export const isWeb = (u: string) => {
  try {
    const x = new URL(u.trim());
    return x.protocol === 'https:' && x.hostname.includes('.') && !/\s/.test(u.trim());
  } catch {
    return false;
  }
};

// Is each question answered? 1 to 5.
export const answered: ((a: Answers) => boolean)[] = [
  yes,
  (a) => (a.kind === 'bogo' ? true : a.kind === 'free' ? text(a.gift) : a.kind === 'other' ? text(a.other) : !!a.kind && offOk(a)),
  (a) => (a.scope === 'all' && a.kind !== 'bogo') || (a.scope === 'some' && text(a.item) && !priceFault(a)),
  (a) => whole(a.seats, 100_000) && a.from >= today() && a.until >= a.from && a.until <= addDays(a.from, 365),
  (a) =>
    (a.use === 'end' || whole(a.within, a.use === 'now' ? 1440 : 365)) &&
    (a.by === 'staff' || (a.by === 'self' && whole(a.timer, 1440)) || (a.by === 'web' && isWeb(a.url))),
  (a) => condsOf(a).every((k) => CONDS[k].ok(a.conds[k] ?? '')),
];
export const firstOpen = (a: Answers) => [1, 2, 3, 4, 5].find((i) => !answered[i](a));

export function offer(a: Answers): string {
  if (a.kind === 'pct' || a.kind === 'baht') return offOk(a) ? `ลด ${nf(a.n)}${a.kind === 'pct' ? '%' : ' บาท'}` : '';
  if (a.kind === 'bogo') return 'ซื้อ 1 แถม 1';
  if (a.kind === 'free') return text(a.gift) ? `ฟรี ${a.gift.trim()}` : '';
  return a.other.trim();
}
export const on = (a: Answers) => (a.scope === 'all' ? (a.kind === 'free' ? 'ไม่ต้องซื้ออะไร' : 'ทุกรายการ') : a.item.trim());

export function title(a: Answers, l: Lang): string {
  const all = a.scope === 'all';
  const [i, g, o, n] = [a.item.trim(), a.gift.trim(), a.other.trim(), nf(a.n || 0)];
  if (!a.kind) return '';
  return {
    pct: { th: `ลด ${n}% ${all ? 'ทุกรายการ' : i}`, en: `${n}% off ${all ? 'everything' : i}`, zh: `${all ? '全部项目' : i}立减${n}%` },
    baht: {
      th: `ลด ${n} บาท ${all ? 'ทุกรายการ' : i}`,
      en: `฿${n} off ${all ? 'everything' : i}`,
      zh: `${all ? '全部项目' : i}立减${n}泰铢`,
    },
    bogo: { th: `${i} ซื้อ 1 แถม 1`, en: `Buy 1 get 1 free: ${i}`, zh: `${i}买一送一` },
    free: {
      th: all ? `รับฟรี ${g}` : `ซื้อ${i} แถมฟรี ${g}`,
      en: all ? `Free ${g}` : `Free ${g} with ${i}`,
      zh: all ? `免费领取${g}` : `购买${i}，免费送${g}`,
    },
    other: { th: all ? o : `${o} เฉพาะ${i}`, en: all ? o : `${o} (${i} only)`, zh: all ? o : `${o}（仅限${i}）` },
  }[a.kind][l];
}

export const how = (a: Answers, l: Lang) =>
  ({
    staff: { th: 'แสดงคูปองนี้ให้พนักงานเพื่อรับสิทธิ์', en: 'Show this coupon to staff to redeem.', zh: '向店员出示此优惠券即可使用。' },
    self: {
      th: `กดใช้ที่ร้าน แล้วแสดงหน้าจอภายใน ${nf(a.timer)} นาที`,
      en: `Tap to use at the shop, then show the screen within ${nf(a.timer)} min.`,
      zh: `到店点击使用，并在${nf(a.timer)}分钟内出示屏幕。`,
    },
    web: { th: 'นำรหัสไปใช้ที่เว็บไซต์ของร้าน', en: "Use the code on the shop's website.", zh: '在商家网站使用优惠码。' },
  })[a.by][l];

export function within(a: Answers, l: Lang = 'th'): string {
  if (a.use === 'end') return { th: 'ใช้ได้จนหมดเขต', en: 'Use any time before it ends', zh: '有效期内随时可用' }[l];
  const now = a.use === 'now';
  const n = nf(a.within || 0);
  const s = +a.within === 1 ? '' : 's';
  return {
    th: `ใช้ภายใน ${n} ${now ? 'นาที' : 'วัน'}หลังกดรับ`,
    en: `Use within ${n} ${now ? 'minute' : 'day'}${s} of claiming`,
    zh: `领取后${n}${now ? '分钟' : '天'}内使用`,
  }[l];
}

const priceLine = (a: Answers, l: Lang) =>
  net(a)
    ? {
        th: `ปกติ ${nf(a.price)} บาท เหลือ ${nf(net(a))} บาท`,
        en: `Usually ฿${nf(a.price)}, now ฿${nf(net(a))}`,
        zh: `原价${nf(a.price)}泰铢，现价${nf(net(a))}泰铢`,
      }[l]
    : '';
export const description = (a: Answers, l: Lang) => [priceLine(a, l), how(a, l)].filter(Boolean).join('\n');
export const terms = (a: Answers, l: Lang) =>
  condsOf(a)
    .map((k) => CONDS[k].say(a.conds[k] ?? '', l))
    .join('\n');

export type Titles = Record<Lang, string>;
export const titles = (a: Answers): Titles => ({ th: title(a, 'th'), en: title(a, 'en'), zh: title(a, 'zh') });

export function toInput(a: Answers, t: Titles, imageUrl: string): CouponInput {
  const other = (l: 'en' | 'zh') => ({ title: t[l].trim(), description: description(a, l), conditions: terms(a, l) });
  return {
    title: t.th.trim(),
    description: description(a, 'th'),
    conditions: terms(a, 'th'),
    imageUrl,
    i18n: { en: other('en'), zh: other('zh') },
    capacity: +a.seats,
    opensAt: a.from <= today() ? new Date().toISOString() : `${a.from}T00:00:00+07:00`,
    closesAt: endOf(a.until),
    useMinutes: a.use === 'end' ? 0 : +a.within * (a.use === 'now' ? 1 : 1440),
    useBy: a.by,
    timerMinutes: a.by === 'self' ? +a.timer : 0,
    useUrl: a.by === 'web' ? a.url.trim() : '',
    branchIds: a.branches,
    answers: a,
  };
}

// The answers of a coupon as it is now: seats and days may have been added since.
export function current(c: Coupon): Answers | null {
  const a = answersOf(c.answers);
  if (!a) return null;
  const from = dayOf(c.opensAt);
  return { ...a, seats: String(c.capacity), from: from < today() ? today() : from, until: dayOf(c.closesAt), days: '' };
}
