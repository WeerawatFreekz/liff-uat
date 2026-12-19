// Prices and the rules behind them. Draft numbers: they change in one place
// here and both the build (plan cards) and the calculator follow.
// Rules: docs/website/concept.md section 6.

export type Plan = {
  id: string;
  name: string;
  price: number; // baht a month, before VAT
  quota: number; // claims a month
  over: number; // baht a claim above the quota: the plan's own average (price / quota)
  for: string;
  small?: boolean;
  tag?: string;
  invoice?: boolean;
};

// Overage costs what a claim costs on average in the plan (price / quota),
// rounded to satang, so going over never costs more per claim than the plan.
const withOver = (p: Omit<Plan, 'over'>): Plan => ({ ...p, over: Math.round((p.price / p.quota) * 100) / 100 });

// The opening offer: shops that apply before FREE_MONTH_UNTIL get the first of
// these, later ones the second, counted from the day we approve the shop. The
// API does the same by itself (apps/api/internal/httpapi/trial.go); the website
// says what is true on the day it is built, so build it again on that day.
const FREE_MONTH_UNTIL = '2027-02-01T00:00:00+07:00';
const promo = Date.now() < Date.parse(FREE_MONTH_UNTIL);
const trial = promo ? { days: 30, cap: 300 } : { days: 14, cap: 100 };

export const RULE = {
  vat: 0.07,
  trialDays: trial.days,
  trialCap: trial.cap,
  trialWho: promo ? ' สำหรับร้านที่สมัครภายใน 31 ม.ค. 2570' : '',
  priceLockMonths: 12,
  overLimitPct: 100, // a shop may go over by this share of its quota, then new claims stop
  limitAlerts: [80, 95],
  enterpriseFrom: 20000,
  plans: [
    { id: 'starter', name: 'Starter', price: 199, quota: 100, for: 'ร้านเล็ก ลองทำคูปองครั้งแรก', small: true },
    { id: 'lite', name: 'Lite', price: 490, quota: 300, for: 'ร้านเล็กที่มีลูกค้าประจำ', small: true },
    { id: 'plus', name: 'Plus', price: 990, quota: 500, for: 'ร้านเดียว ทำคูปองทุกเดือน', small: true },
    { id: 'basic', name: 'Basic', price: 1990, quota: 1500, for: 'ร้านที่มีแคมเปญทุกเดือน' },
    { id: 'business', name: 'Business', price: 3490, quota: 3000, for: 'หลายสาขา หรือแคมเปญต่อเนื่อง', tag: 'แนะนำ' },
    { id: 'pro', name: 'Professional', price: 7990, quota: 10000, for: 'เชนร้านและแฟรนไชส์', invoice: true },
  ].map(withOver),
};

export const planById = (id: string) => RULE.plans.find((p) => p.id === id)!;

export const fmt = (n: number) => Number(n).toLocaleString('th-TH');
export const baht = (n: number) => '฿' + Math.round(n).toLocaleString('th-TH');
export const baht2 = (n: number) => '฿' + n.toLocaleString('th-TH', { minimumFractionDigits: 2, maximumFractionDigits: 2 });

// One month's bill on plan i for n claims. Best Price Protection: never more
// than the next plan would cost for the same claims.
export function billFor(i: number, n: number) {
  const p = RULE.plans[i];
  const over = Math.max(0, n - p.quota);
  let total = p.price + over * p.over;
  let protectedBy: Plan | null = null;
  const nx = RULE.plans[i + 1];
  if (nx) {
    const alt = nx.price + Math.max(0, n - nx.quota) * nx.over;
    if (alt < total) {
      total = alt;
      protectedBy = nx;
    }
  }
  return { plan: p, over, overCost: over * p.over, total, protectedBy };
}

// Most claims a plan can take in a month: its quota plus the overage ceiling.
export const maxClaims = (p: Plan) => p.quota + Math.round((p.quota * RULE.overLimitPct) / 100);

// The plan with the lowest bill among those that can take n claims; on a tie
// the bigger plan (same money, more quota).
export function bestPlan(n: number) {
  let b: ReturnType<typeof billFor> | null = null;
  RULE.plans.forEach((p, i) => {
    if (n > maxClaims(p)) return;
    const r = billFor(i, n);
    if (!b || r.total <= b.total + 0.001) b = r;
  });
  return b!;
}
