// A shop's own page: its picture, words, coupons and branches. Opened by the
// shop's links and QR signs (/q/<code>, /s/<name>), and from inside the app.
// Rules: docs/shop-links-rules.md. main.js gives what it needs in kit.
import { badgeOne, badgeWall } from './badges.js';
import { icon } from './icons.js';
import { t } from './i18n.js';

// The way in, from an address: { q } or { s }, else null.
export function doorOf(path) {
  const m = /^\/([qs])\/([0-9A-Za-z-]{2,30})\/?(?:[?#]|$)/.exec(path || '');
  return m && { [m[1]]: m[2] };
}

// A shop's logo, or the first letter of its name.
export function shopLogo({ h, pic }, shop, size = '') {
  const letter = [...shop.name.trim()].find((c) => /[\p{L}\p{N}]/u.test(c)) ?? '';
  return shop.logoUrl
    ? pic(shop.logoUrl, { class: `shop-logo ${size}`, small: true })
    : h('span', { class: `shop-logo letter ${size}`, 'aria-hidden': 'true' }, letter.toUpperCase());
}

export const shopButton = (kit, shop, open) =>
  kit.h('button', { type: 'button', onclick: open }, shopLogo(kit, shop), kit.h('span', null, shop.name), badgeOne(kit.badgeKit, shop.badges));

// Coupons of other shops, one each, for a public shop. Someone who came by
// the shop's link gets the way to the rest of the app here.
export function otherShops(kit, r, open) {
  const { h, homeCard, state, leaveShop } = kit;
  if (r.shop.private || !(r.others.length || state.door)) return null;
  return h(
    'section',
    { class: 'related' },
    r.others.length ? [h('h2', null, t('ร้านอื่นที่น่าสนใจ')), h('div', { class: 'result-grid' }, r.others.map((c) => homeCard(c, () => open(c))))] : null,
    state.door ? h('button', { class: 'btn secondary', type: 'button', onclick: leaveShop }, t('ดูร้านทั้งหมดใน SLUXPOP')) : null,
  );
}

// After a coupon is used: the shop's LINE account, for those who did not come
// from it, and then other shops, or back to a private one.
export function afterUse(kit, r, open) {
  const { h, state, openLink, toShop } = kit;
  const oa = r.shop.lineOa && state.channel !== 'rich_menu';
  return [
    oa
      ? h(
          'section',
          { class: 'card stack' },
          h(
            'div',
            { class: 'shop-oa' },
            shopLogo(kit, r.shop, 'mid'),
            h('div', null, h('strong', null, r.shop.name), h('p', { class: 'muted small' }, t('รับข่าวจากร้านโดยตรง ไม่บังคับ'))),
          ),
          h(
            'button',
            { class: 'btn secondary', type: 'button', onclick: () => openLink(`https://line.me/R/ti/p/${encodeURIComponent(r.shop.lineOa)}`) },
            t('เพิ่มเพื่อน LINE ของร้าน'),
          ),
        )
      : null,
    r.shop.private || state.door ? h('button', { class: 'btn secondary', type: 'button', onclick: toShop }, t('กลับไปหน้าร้าน')) : null,
    otherShops(kit, r, open),
  ].filter(Boolean);
}

// The coupon as it stands at one branch.
function atBranch(c, branch) {
  if (!branch || !c.seats) return c;
  const left = c.seats[branch] ?? 0;
  return { ...c, byBranch: false, remaining: left, phase: left || c.phase !== 'open' ? c.phase : 'full' };
}

// r: what the API says (GET /v1/shop-page). branch: chosen before, else the
// one of the sign.
export function shopBody(kit, r, branch, { choose, open, openOther }) {
  const { h, framed, homeCard, fmtNum, openLink, category, state } = kit;
  const { shop } = r;
  const live = shop.coupons.some((c) => c.phase === 'upcoming' || (c.phase === 'open' && c.remaining > 0));
  const here = shop.branches.find((b) => b.id === branch);
  const list = shop.coupons.filter((c) => !here || !c.branches.length || c.branches.includes(here.id)).map((c) => atBranch(c, here?.id));
  const facts = [category && t(category), shop.branches.length > 1 ? t('{n} สาขา', { n: fmtNum(shop.branches.length) }) : ''].filter(Boolean).join(', ');
  const chip = (id, label) =>
    h('button', { class: `chip${(here?.id ?? '') === id ? ' on' : ''}`, type: 'button', 'aria-pressed': String((here?.id ?? '') === id), onclick: () => choose(id) }, label);
  const map = (b) => (b.lat == null ? null : `https://www.google.com/maps/search/?api=1&query=${b.lat},${b.lng}`);

  return [
    h(
      'section',
      { class: 'shop-head' },
      shop.coverUrl ? framed(shop.coverUrl, 'wide', { alt: '', decoding: 'async' }) : h('div', { class: 'shop-nocover' }),
      h('div', { class: 'shop-id' }, shopLogo(kit, shop, 'big'), h('div', null, h('h1', null, shop.name), facts ? h('p', { class: 'muted small' }, facts) : null)),
      shop.about ? h('p', { class: 'shop-about' }, shop.about) : null,
      badgeWall(kit.badgeKit, shop.badges),
    ),
    r.branchClosed ? h('p', { class: 'notice', role: 'status' }, t('สาขานี้ปิดชั่วคราว เลือกสาขาอื่น')) : null,
    live
      ? [
          shop.branches.length > 1 ? h('div', { class: 'chips' }, chip('', t('ทุกสาขา')), shop.branches.filter((b) => !b.paused).map((b) => chip(b.id, b.name))) : null,
          h(
            'section',
            null,
            h('div', { class: 'shelf-head' }, h('h2', null, t('คูปองของร้าน')), h('span', { class: 'muted small' }, t('{n} คูปอง', { n: fmtNum(list.length) }))),
            list.length
              ? h('div', { class: 'result-grid' }, list.map((c) => homeCard(c, () => open(c, here?.id))))
              : h('div', { class: 'card empty compact' }, h('p', null, t('สาขานี้ยังไม่มีคูปอง')), h('p', { class: 'small' }, t('ลองเลือกสาขาอื่นหรือดูทุกสาขา'))),
          ),
        ]
      : h(
          'section',
          { class: 'card empty compact' },
          h('h2', null, t('คูปองของร้านนี้หมดแล้ว')),
          h('p', { class: 'small' }, t('กลับมาดูใหม่ได้เมื่อร้านเปิดคูปองชุดใหม่')),
        ),
    live ? null : otherShops(kit, r, openOther),
    shop.branches.length
      ? h(
          'section',
          null,
          h('h2', { class: 'shop-h2' }, t('สาขา')),
          h(
            'div',
            { class: 'places' },
            shop.branches.map((b) =>
              h(
                'div',
                { class: 'place still' },
                h(
                  'span',
                  { class: 'where' },
                  h('strong', null, b.name),
                  b.place && b.place !== b.name && b.place !== shop.name ? h('span', { class: 'muted small' }, b.place) : null,
                  b.hours && !b.paused ? h('span', { class: 'muted small', lang: 'th' }, b.hours) : null,
                  b.paused ? h('span', { class: 'small paused' }, t('ปิดชั่วคราว')) : null,
                ),
                map(b)
                  ? h('button', { class: 'btn secondary', type: 'button', 'aria-label': `${t('แผนที่')} ${b.name}`, onclick: () => openLink(map(b)) }, t('แผนที่'))
                  : null,
              ),
            ),
          ),
        )
      : null,
    live && !state.door ? otherShops(kit, r, openOther) : null,
    h('p', { class: 'muted small shop-by' }, t('คูปองให้บริการโดย SLUXPOP')),
  ].flat();
}
