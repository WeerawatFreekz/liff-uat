// The first page, for customers: coupons open now (GET /v1/site/home, no
// sign-in). Claiming happens in the app, so every coupon is a link to it.
// Lists live in the address (#q=, #cat=, #shop=, #series=), so Back works and
// they can be shared. Everything is built as DOM nodes with textContent: shop
// and coupon names never become markup.
import '@fontsource-variable/anuphan';
import '@fontsource/ibm-plex-sans-thai/600.css';
import '@fontsource/ibm-plex-sans-thai/700.css';
import './home.css';

type Coupon = {
  id: string;
  title: string;
  imageUrl: string;
  shopName: string;
  category: string;
  series?: string;
  remaining?: number;
  closesAt: string;
};
type Home = { coupons: Coupon[]; best: string[]; series: { name: string; imageUrl: string; coupons: number }[] };

const APP = document.body.dataset.app!;
const DAY = 864e5;
const PAGE = 40; // coupons shown at once in a list
const SHOPS = 12;
const TICKET = 'M3 8a2 2 0 0 1 0 4v5h18v-5a2 2 0 0 1 0-4V5H3zM14 5v2M14 10v2M14 15v2';

// Same ids and order as the API's homeCategories.
const CATS: [string, string, string][] = [
  ['food', 'อาหาร', 'M3 11h18a9 9 0 0 1-5 8H8a9 9 0 0 1-5-8zM8 7c0-2 2-2 2-4M13 7c0-2 2-2 2-4'],
  ['drink', 'เครื่องดื่ม', 'M6 8h12l-1.5 13h-9zM5 8h14M12 8l1-5h3'],
  ['dessert', 'ของหวาน', 'M7 11h10l-5 11zM7 11a5 5 0 1 1 10 0'],
  ['beauty', 'ความงาม', 'M12 20c-5 0-9-3-9-8 3 0 5 1 6 3 0-4 1-7 3-10 2 3 3 6 3 10 1-2 3-3 6-3 0 5-4 8-9 8z'],
  ['fashion', 'แฟชั่น', 'M5 8h14l1 13H4zM9 11V7a3 3 0 0 1 6 0v4'],
  ['travel', 'ท่องเที่ยว', 'M5 7h14v13H5zM9 7V4h6v3M9 11v5M15 11v5M8 20v2M16 20v2'],
  ['lifestyle', 'ไลฟ์สไตล์', TICKET],
  ['other', 'อื่นๆ', 'M5 5h5v5H5zM14 5h5v5h-5zM5 14h5v5H5zM14 14h5v5h-5z'],
];
// Offered under the search box when they find something.
const HOT = ['1 แถม 1', 'กาแฟ', 'หนัง', 'ฟรี', 'บุฟเฟต์', 'ห้องพัก', 'ลด 50%'];

const $ = <T extends HTMLElement = HTMLElement>(id: string) => document.getElementById(id) as T;
const num = (n: number) => n.toLocaleString('th-TH');

type Props = Record<string, string | boolean | ((e: Event) => void) | undefined>;
function h(tag: string, props: Props = {}, ...kids: (Node | string | null | false)[]) {
  const el = document.createElement(tag);
  for (const [k, v] of Object.entries(props)) {
    if (typeof v === 'function') el.addEventListener(k, v);
    else if (v !== undefined && v !== false) el.setAttribute(k, v === true ? '' : v);
  }
  el.append(...kids.filter((x): x is Node | string => x !== null && x !== false));
  return el;
}

function icon(d: string) {
  const ns = 'http://www.w3.org/2000/svg';
  const svg = document.createElementNS(ns, 'svg');
  svg.setAttribute('viewBox', '0 0 24 24');
  svg.setAttribute('class', 'ic');
  svg.setAttribute('aria-hidden', 'true');
  const p = document.createElementNS(ns, 'path');
  p.setAttribute('d', d);
  svg.append(p);
  return svg;
}

// The 640 px copy of our own pictures, else the picture, else a plain tile
// (no picture, or one that does not load).
function picture(url: string, large = false, lazy = true) {
  const src = /^(https:\/\/|data:image\/)/.test(url) ? url : '';
  const small = !large && /\/i\/[0-9a-f]{40}\.(jpg|png)$/.test(src) ? src.replace(/(\.\w+)$/, '-640$1') : '';
  const none = () => h('span', { class: 'img none-img' }, icon(TICKET));
  if (!src) return none();
  const img = h('img', {
    class: 'img',
    alt: '',
    src: small || src,
    loading: lazy ? 'lazy' : 'eager',
    decoding: 'async',
  }) as HTMLImageElement;
  img.addEventListener('error', () => {
    if (small && img.getAttribute('src') === small) img.src = src;
    else img.replaceWith(none());
  });
  return img;
}

const shop = (c: Coupon) => c.shopName.replace(/\s*\([^)]*\)\s*$/, '') || c.shopName;
const claimUrl = (c: Coupon) => `${APP}/?c=${encodeURIComponent(c.id)}`;
const listUrl = (k: string, v: string) => `#${k}=${encodeURIComponent(v)}`;

function timeLeft(c: Coupon) {
  const ms = Date.parse(c.closesAt) - Date.now();
  if (ms <= 0) return 'หมดเวลาแล้ว';
  if (ms < DAY) return `เหลืออีก ${Math.max(1, Math.floor(ms / 36e5))} ชม.`;
  return `เหลืออีก ${num(Math.floor(ms / DAY))} วัน`;
}

// A plain click shows the coupon here; new tab, copy link and no script go to the app.
const opens = (c: Coupon) => (e: Event) => {
  const m = e as MouseEvent;
  if (m.ctrlKey || m.metaKey || m.shiftKey || m.button) return;
  e.preventDefault();
  show(c);
};

function ticket(c: Coupon, note = '', lazy = true) {
  return h(
    'a',
    { class: 'tk', href: claimUrl(c), click: opens(c) },
    picture(c.imageUrl, false, lazy),
    h('span', { class: 'b' }, h('b', {}, c.title), h('span', { class: 's' }, shop(c)), !!note && h('span', { class: 'u' }, note)),
  );
}
const card = (c: Coupon, note = '') => h('div', { class: 'cardsh' }, ticket(c, note));

function show(c: Coupon) {
  const dlg = $<HTMLDialogElement>('dlg');
  const left = c.remaining !== undefined ? `เหลือ ${num(c.remaining)} สิทธิ์ ` : '';
  dlg.replaceChildren(
    h('button', { class: 'x', type: 'button', 'aria-label': 'ปิด', click: () => dlg.close() }, icon('M6 6l12 12M18 6L6 18')),
    h(
      'div',
      { class: 'd' },
      picture(c.imageUrl, true, false),
      h(
        'div',
        {},
        h('h2', { id: 'dlgTitle' }, c.title),
        h('p', {}, c.shopName),
        h('p', { class: 's' }, left + timeLeft(c).replace('เหลืออีก', 'กดรับได้อีก')),
        h('a', { class: 'btn', href: claimUrl(c) }, 'รับคูปองฟรี'),
        h('p', { class: 's' }, 'ดูเงื่อนไขและสาขาที่ใช้ได้ในหน้าถัดไป ครั้งแรกเข้าระบบด้วยเบอร์มือถือ'),
      ),
    ),
  );
  dlg.showModal();
}

let data: Home = { coupons: [], best: [], series: [] };

const norm = (s: string) => s.normalize('NFC').toLowerCase();
const CAT_NAMES = Object.fromEntries(CATS.map(([id, name]) => [id, name]));
function search(q: string) {
  const words = norm(q).split(/\s+/).filter(Boolean);
  // "1 แถม 1" and "ลด 50%" mean the phrase; other words may be apart.
  const phrase = /\d/.test(q);
  return data.coupons.filter((c) => {
    const text = norm(`${c.title} ${c.shopName} ${c.series ?? ''} ${CAT_NAMES[c.category] ?? ''}`);
    return phrase ? text.includes(norm(q)) : words.every((w) => text.includes(w));
  });
}

function kinds(current = '') {
  const has = new Set(data.coupons.map((c) => c.category));
  $('kinds').replaceChildren(
    ...CATS.filter(([id]) => has.has(id)).map(([id, name, d]) =>
      h('a', { href: listUrl('cat', id), 'aria-current': id === current && 'true' }, h('span', { class: 'i' }, icon(d)), name),
    ),
  );
}

function front() {
  const byId = new Map(data.coupons.map((c) => [c.id, c]));
  const best = data.best.map((id) => byId.get(id)).filter((c): c is Coupon => !!c);

  $('hot').replaceChildren(
    ...HOT.filter((q) => search(q).length)
      .slice(0, 4)
      .map((q) => h('a', { href: listUrl('q', q) }, q)),
  );

  // The fan: the best one on top, so it comes last.
  const top = best.filter((c) => c.imageUrl).slice(0, 4);
  const spots = [[], ['m'], ['ml', 'mr'], ['l', 'r', 'm'], ['l', 'r', 'ml', 'mr']][top.length];
  $('fan').replaceChildren(...top.reverse().map((c, i) => h('div', { class: `drop ${spots[i]}` }, ticket(c, '', false))));

  // One large and four beside it, or a plain row when there are too few.
  const list = $('bestList');
  if (best.length >= 5) {
    const [c, ...rest] = best;
    list.className = 'cards best';
    list.replaceChildren(
      h(
        'a',
        { class: 'big', href: claimUrl(c), click: opens(c) },
        picture(c.imageUrl, true, false),
        h(
          'span',
          { class: 'bt' },
          h('span', {}, h('b', {}, c.title), h('span', { class: 's' }, shop(c))),
          h('span', { class: 'btn' }, 'รับคูปอง'),
        ),
      ),
      ...rest.slice(0, 4).map((x) => card(x)),
    );
  } else {
    list.className = 'cards';
    list.replaceChildren(...best.map((c) => card(c)));
  }

  const camps = data.series.slice(0, 5);
  $('camps').hidden = !camps.length;
  $('campList').className = `camp n${camps.length}`;
  $('campList').replaceChildren(
    ...camps.map((g) =>
      h(
        'a',
        { href: listUrl('series', g.name) },
        h('span', { class: 'pic' }, picture(g.imageUrl, true)),
        h('b', {}, g.name),
        h('span', { class: 's' }, `${num(g.coupons)} คูปอง`),
      ),
    ),
  );

  const soon = data.coupons.filter((c) => Date.parse(c.closesAt) - Date.now() < 14 * DAY).slice(0, 4);
  $('soon').hidden = !soon.length;
  $('soonList').replaceChildren(...soon.map((c) => card(c, timeLeft(c))));

  const shops = new Map<string, Coupon[]>();
  for (const c of new Set([...best, ...data.coupons])) shops.set(shop(c), [...(shops.get(shop(c)) ?? []), c]);
  // Shops with a picture first.
  const pictured = (own: Coupon[]) => Number(own.some((c) => c.imageUrl));
  const tiles = [...shops]
    .sort((a, b) => pictured(b[1]) - pictured(a[1]))
    .map(([name, own], i) =>
      h(
        'a',
        { href: listUrl('shop', name), hidden: i >= SHOPS },
        picture((own.find((c) => c.imageUrl) ?? own[0]).imageUrl),
        h('b', {}, name),
        h('span', { class: 's' }, `${num(own.length)} คูปอง`),
      ),
    );
  $('shops').hidden = tiles.length < 3;
  $('shopList').replaceChildren(...tiles);
  const all = $('allShops');
  all.hidden = tiles.length <= SHOPS;
  all.textContent = `ดูทั้ง ${num(tiles.length)} ร้าน`;
  all.onclick = () => {
    tiles.forEach((x) => (x.hidden = false));
    all.hidden = true;
    tiles[SHOPS].focus();
  };
}

function results(title: string, list: Coupon[]) {
  const grid = h('div', { class: 'cards' });
  const more = h('button', { class: 'btn more', type: 'button', click: () => add() }, 'ดูเพิ่ม');
  let shown = 0;
  const add = () => {
    grid.append(...list.slice(shown, shown + PAGE).map((c) => card(c)));
    shown += PAGE;
    more.hidden = shown >= list.length;
  };
  add();
  $('result').replaceChildren(
    h(
      'div',
      { class: 'h' },
      h('div', {}, h('h2', {}, title), h('p', {}, `${num(list.length)} คูปอง`)),
      h('a', { class: 'back', href: '#' }, 'กลับหน้าแรก'),
    ),
    list.length ? grid : h('p', { class: 'none' }, 'ยังไม่มีคูปองนี้ ลองค้นด้วยชื่อร้าน หรือเลือกหมวดด้านบน'),
    more,
  );
}

let opened = false; // the first draw keeps the scroll the browser restores
function route() {
  if (location.hash === '#main') return; // the skip link
  const m = location.hash.match(/^#(q|cat|shop|series)=(.+)$/);
  let v = '';
  try {
    v = m ? decodeURIComponent(m[2]) : '';
  } catch {
    // a broken link: the first page
  }
  const by = v ? m![1] : '';
  $('hero').hidden = !!by && by !== 'q';
  $('front').hidden = !!by;
  $('result').hidden = !by;
  kinds(by === 'cat' ? v : '');
  $<HTMLInputElement>('q').value = by === 'q' ? v : '';
  if (by === 'q') results(`ผลค้นหา “${v}”`, search(v));
  if (by === 'cat')
    results(
      CAT_NAMES[v] ?? v,
      data.coupons.filter((c) => c.category === v),
    );
  if (by === 'shop')
    results(
      v,
      data.coupons.filter((c) => shop(c) === v),
    );
  if (by === 'series')
    results(
      v,
      data.coupons.filter((c) => c.series === v),
    );
  if (by === 'q') $('result').scrollIntoView({ block: 'start' });
  else if (opened) scrollTo(0, 0);
  opened = true;
}

function notice(...kids: Node[]) {
  $('bestList').className = '';
  $('bestList').replaceChildren(h('div', { class: 'none' }, ...kids));
}

async function load() {
  try {
    const r = await fetch('/v1/site/home');
    if (!r.ok) throw new Error(String(r.status));
    data = await r.json();
  } catch {
    notice(
      h('p', {}, 'โหลดคูปองไม่สำเร็จ ตรวจอินเทอร์เน็ตแล้วลองใหม่'),
      h('button', { class: 'btn', type: 'button', click: () => void load() }, 'ลองใหม่'),
    );
    return;
  }
  front();
  if (!data.coupons.length) notice(h('p', {}, 'ตอนนี้ยังไม่มีคูปองเปิดให้รับ แวะมาใหม่เร็วๆ นี้'));
  route();
}

$('find').addEventListener('submit', (e) => {
  e.preventDefault();
  const q = $<HTMLInputElement>('q').value.trim();
  location.hash = q ? listUrl('q', q) : '';
  $('q').blur();
});
$('dlg').addEventListener('click', (e) => {
  if (e.target === e.currentTarget) $<HTMLDialogElement>('dlg').close();
});
addEventListener('hashchange', route);
void load();
