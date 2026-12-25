// The coupon being answered, kept in this tab: a reload or the phone's back
// button does not lose it.
import type { Coupon } from './api';
import { addDays, blank, current, titles, today, type Answers, type Titles } from './couponText';

export interface Draft {
  shop: string;
  id: string; // the coupon being changed; "" = a new one
  locked: boolean; // customers have it: only its name and picture change
  step: number; // 1 to 5, 6 the picture, 7 the whole coupon
  a: Answers;
  t: Titles;
  named: boolean; // the shop wrote the name: answers do not write over it
  picture: string; // address of the shop's own picture; "" = the ready-made one
}
const KEY = 'couponDraft';

export function read(shop: string): Draft | null {
  try {
    const d = JSON.parse(sessionStorage.getItem(KEY) ?? '') as Draft;
    return d.shop === shop && d.a && d.t ? d : null;
  } catch {
    return null;
  }
}
export function keep(d: Draft) {
  try {
    sessionStorage.setItem(KEY, JSON.stringify(d));
  } catch {
    // no room, or private browsing: it is only a convenience
  }
}
export const drop = () => sessionStorage.removeItem(KEY);

// begin writes the draft the questions open with: empty, or from a coupon.
export function begin(shop: string, c?: Coupon, as: 'edit' | 'copy' = 'copy') {
  const a = blank();
  const now = c && current(c);
  if (!c) return keep({ shop, id: '', locked: false, step: 1, a, t: titles(a), named: false, picture: '' });
  const got = now ?? { ...a, art: null }; // made by SLUXPOP: only its name and picture are known
  const t = { th: c.title, en: c.i18n.en?.title ?? '', zh: c.i18n.zh?.title ?? '' };
  const picture = got.art === null ? c.imageUrl : '';
  const named = !now || JSON.stringify(t) !== JSON.stringify(titles(got));
  if (as === 'edit') return keep({ shop, id: c.id, locked: c.started || !now, step: 7, a: got, t, named, picture });
  keep({ shop, id: '', locked: false, step: 7, a: { ...got, from: today(), days: '30', until: addDays(today(), 30) }, t, named, picture });
}

// A line for the list to say once, after the questions.
let said = '';
export const say = (s: string) => (said = s);
export const takeSaid = () => {
  const s = said;
  setTimeout(() => (said = '')); // React may ask twice
  return s;
};
