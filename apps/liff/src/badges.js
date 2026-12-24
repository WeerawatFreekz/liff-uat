// Badges a shop earned (rules: apps/api/internal/httpapi/badges.go). Small:
// a symbol with a short word, never on a picture. Large: น้องตั๋ว, with what the
// badge says and why the shop has it.
import { t } from './i18n.js';

const PICTURES = import.meta.glob('./badge/*.svg', { eager: true, query: '?url', import: 'default' });

const INK = '#411a30';
const p = (d, fill, w = 2) => `<path d="${d}" fill="${fill}" stroke="${INK}" stroke-width="${w}"/>`;
const PEOPLE =
  `<circle cx="16.5" cy="8" r="3.3" fill="#8bdc6a" stroke="${INK}" stroke-width="1.7"/>${p('M13 20C13 14.5 22 14 22 20Z', '#8bdc6a', 1.7)}` +
  `<circle cx="8.5" cy="7.5" r="4" fill="#35b562" stroke="${INK}" stroke-width="1.8"/>${p('M1.8 20.5C1.8 12 15.2 12 15.2 20.5Z', '#35b562', 1.8)}`;
const SYMBOLS = {
  top: p('M2.5 7.5L7.5 11L12 3.5L16.5 11L21.5 7.5L19.5 19.5H4.5Z', '#ffb21e') + p('M4.8 16H19.2', 'none', 1.7),
  hot:
    p('M12.5 2C13.5 6.5 19.5 9 19.5 15A7.5 7 0 0 1 4.5 15C4.5 12 6 10 7.5 8.5C8 10.5 9 11.5 10 11.5C11.5 9 11 5 12.5 2Z', '#ff5a2c') +
    p('M12 21.5C9.5 21.5 8.7 19.5 9.2 17.8C9.7 16.2 11.5 15.5 12 13.5C13.5 15 15 16.5 15 18.5C15 20.5 13.8 21.5 12 21.5Z', '#ffd23f', 1.2),
  area: `${p('M12 22C7 16.5 4.5 13 4.5 9.5A7.5 7.5 0 0 1 19.5 9.5C19.5 13 17 16.5 12 22Z', '#ff4560')}<circle cx="12" cy="9.5" r="3" fill="#fff"/>`,
  love: p('M12 20.5C5 15.8 2.5 12.3 2.5 8.8C2.5 3.3 9.5 2.2 12 7C14.5 2.2 21.5 3.3 21.5 8.8C21.5 12.3 19 15.8 12 20.5Z', '#ff385f'),
  people: PEOPLE,
  new: p('M12 22V12', 'none', 2.4) + p('M12 13C5.5 13.5 3 10 3 4.5C9 4.5 12 7 12 13Z', '#4dbd5b', 1.9) + p('M12 13C12 8.5 15 5.5 21 6C21 11 18 13.5 12 13Z', '#8bdc6a', 1.9),
};
// A kind from a newer API than this app is left out.
const known = (list) => (list ?? []).filter((b) => SYMBOLS[b.kind]);

const count = (kit, b) => kit.fmtNum(Math.min(b.n, 9999)); // the last step reads 9,999+

// The word beside the symbol: as short as it gets.
const short = (kit, b) =>
  ({
    top: () => t('อันดับ 1'),
    hot: () => t('กำลังป๊อป'),
    area: () => t('ดังในย่าน'),
    love: () => t('ขวัญใจ'),
    people: () => t('ใช้ {n}+', { n: count(kit, b) }),
    new: () => t('ร้านใหม่'),
  })[b.kind]();

const name = (kit, b) =>
  ({
    top: () => t('ที่ 1 ของหมวด{category}', { category: t(kit.categoryName(b.names?.[0]) ?? '') }),
    hot: () => t('กำลังป๊อป'),
    area: () => t('ร้านดังย่าน{places}', { places: (b.names ?? []).join(t(', ')) }),
    love: () => t('ขวัญใจลูกค้า'),
    people: () => t('คนใช้จริง {n}+', { n: count(kit, b) }),
    new: () => t('ร้านมาใหม่'),
  })[b.kind]();

const why = (kit, b) =>
  ({
    top: () => t('มีคนใช้คูปองที่ร้านมากที่สุดในเดือน{date}', { date: kit.fmtMonth(b.month) }),
    hot: () => t('24 ชั่วโมงที่ผ่านมามีคนรับคูปองเร็วกว่าปกติเกิน 2 เท่า'),
    area: () => t('ติด 3 อันดับแรกของย่านที่คนใช้คูปองมากที่สุดในเดือน{date}', { date: kit.fmtMonth(b.month) }),
    love: () => t('ลูกค้า {n}% กลับมาใช้คูปองอีกภายใน 90 วัน', { n: b.n }),
    people: () => t('นับเมื่อใช้คูปองที่ร้านแล้ว 1 คนนับครั้งเดียว'),
    new: () => t('เข้าร่วมไม่เกิน 30 วัน'),
  })[b.kind]();

function seg(kit, b) {
  const el = kit.h('span', { class: `badge ${b.kind}` });
  el.innerHTML = `<svg viewBox="0 0 24 24" stroke-linejoin="round" stroke-linecap="round" aria-hidden="true">${SYMBOLS[b.kind]}</svg>`; // ours, no user text
  el.append(kit.h('span', null, short(kit, b)));
  return el;
}

function picture(kit, b) {
  return kit.h('img', { class: 'badge-pic', src: PICTURES[`./badge/${b.kind === 'people' ? b.n : b.kind}.svg`], alt: '', width: 72, height: 67 });
}

// badgeOne: the most telling one, for a card. null when there is none.
export function badgeOne(kit, list) {
  const b = known(list)[0];
  return b ? seg(kit, b) : null;
}

// badgeStrip: joined on one line, as many as fit and then "+2"; tapped, it says
// what they mean.
export function badgeStrip(kit, list) {
  const all = known(list);
  if (!all.length) return null;
  const line = kit.h(
    'span',
    { class: 'badges' },
    all.map((b) => seg(kit, b)),
  );
  requestAnimationFrame(() => {
    for (let n = all.length - 1; n > 0 && line.scrollWidth > line.clientWidth; n--)
      line.replaceChildren(...all.slice(0, n).map((b) => seg(kit, b)), kit.h('span', { class: 'badge more' }, `+${all.length - n}`));
  });
  return kit.h(
    'button',
    { class: 'badges-open', type: 'button', 'aria-label': `${t('ป้ายของร้าน')}: ${all.map((b) => name(kit, b)).join(', ')}`, onclick: () => badgeSheet(kit, all) },
    line,
  );
}

// badgeWall: all of them, large, on the shop's page.
export function badgeWall(kit, list) {
  const all = known(list);
  if (!all.length) return null;
  return kit.h(
    'button',
    { class: `badge-wall${all.length === 1 ? ' one' : ''}`, type: 'button', onclick: () => badgeSheet(kit, all) },
    all.map((b) => kit.h('span', null, picture(kit, b), kit.h('span', null, name(kit, b)))),
  );
}

function badgeSheet(kit, all) {
  const { h, sheet } = kit;
  sheet((close) => [
    h('h2', null, t('ป้ายของร้าน')),
    h(
      'ul',
      { class: 'badge-list' },
      all.map((b) => h('li', null, picture(kit, b), h('div', null, h('strong', null, name(kit, b)), h('p', { class: 'muted small' }, why(kit, b))))),
    ),
    h('p', { class: 'muted small' }, t('ระบบให้ป้ายจากตัวเลขการใช้งาน ร้านซื้อป้ายไม่ได้')),
    h('button', { class: 'btn secondary', type: 'button', onclick: close }, t('ปิด')),
  ]);
}
