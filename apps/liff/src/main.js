// Flow: sign in with a phone number (OTP) -> your details (once) -> campaign
// -> queue -> result -> my rights.
//
// The verified phone number owns the wallet. Two builds of this page:
//   - the LINE app (LIFF): LINE's ID token is sent with the sign-in, so the
//     LINE account is linked to the wallet; the session is a bearer token
//     kept in this page and works only with that LINE account.
//   - app.sluxpop.com (VITE_WEB=1): no LINE at all (the LIFF SDK is not even
//     loaded); the session is a cookie the page cannot read.
// The browser is never trusted with identity: the API checks the OTP and
// LINE's ID token itself.
// Every screen is built with DOM nodes and textContent (no innerHTML), so
// campaign text can never inject markup.
import qrcode from 'qrcode-generator';
import JsBarcode from 'jsbarcode';
import { startHuman, withHuman } from './human.js';
import { openPicture } from './picture.js';
import { afterUse, doorOf, shopBody, shopButton } from './shoppage.js';
import { typeahead } from './typeahead.js';
import './style.css';
import noImage from './no-image.svg';
import defaultAvatar from './avatar-default.webp';
import { badgeOne, badgeStrip } from './badges.js';
import { icon, ICON_NAMES } from './icons.js';
import { mascot } from './mascot.js';
import { provinceColours, provinceMascot } from './province.js';
import { LANGS, lang, loadTexts, locale, setLang, showLang, t } from './i18n.js';

const WEB = import.meta.env.VITE_WEB === '1';
const LIFF_ID = WEB ? '' : import.meta.env.VITE_LIFF_ID;
let liff = null; // the LIFF SDK, loaded in the LINE app only
const inLine = () => !!(LIFF_ID && liff?.isInClient());
const app = document.getElementById('app');
const TOKEN = 'sid'; // the session token, in the LINE app

const state = {
  token: null, // LINE app only; on the web the cookie is the session
  user: null, // { name, picture, phoneVerified, province, offers, needProfile, line }; null = not signed in
  config: {}, // { turnstileSiteKey, termsUrl, privacyUrl, minAge }
  loginId: '', // names this sign-in before there is a session (X-Login)
  idToken: '', // LINE's ID token, sent with the sign-in in the LINE app
  consented: false, // this LINE account accepted the terms already: no box
  campaignId: null, // the campaign on screen
  linkCampaign: null, // the campaign the LINE link opened (?c=)
  fromHome: false, // campaign opened from the Homepage
  fromSearch: false, // campaign opened from search results
  fromList: null, // campaign opened from a list of coupons: { banner }, { series }, { place } or { near } (the near me page), and source
  again: null, // shows the screen again, in another language
  source: 'link', // where the campaign on screen was opened from: banner | shelf | search | near | link | shop (counted, no person)
  // Came by a shop's own link or QR sign: { q }, { s }, or { c } for a coupon
  // of a private shop. While it is set the app shows that shop only.
  door: null,
  doorPublic: false, // that shop is not a private one
  left: null, // that shop, while they sign in to see the others
  doorSeen: false, // the opening of that link has been counted
  linkCode: '', // the link's code: claims at that shop are counted for it
  channel: '', // where that link is: rich_menu | facebook | sign | other
  fromShop: null, // campaign opened from a shop's page: { key, back }
  start: null, // the page a link opens: { near } (?near=1), { series } (?s=), { wallet } (?wallet) or { shop } (?shop), once
  shopInvite: '', // a shop's invitation (?shop=...), until the server has answered it
  near: false, // the "near me" campaign is on (the server says so)
  position: null, // { lat, lng, accuracy, at }: stays in this phone, only while the app is open
  search: { q: '', category: '' }, // last search, kept while the app is open
  // The search a result was opened from (no person in it): a claim made
  // from that result is counted for the search. And the last search that
  // found nothing, so "searched X, nothing, then Y" can teach the admin a synonym.
  searchFrom: null, // { id, q, campaignId }
  searchMiss: null, // { q, at }

  clockOffset: 0, // server time - phone time, so countdowns match the server
};

// ---------------------------------------------------------------------------
// tiny view helpers

function h(tag, props, ...kids) {
  const el = document.createElement(tag);
  for (const [k, v] of Object.entries(props ?? {})) {
    if (v == null || v === false) continue;
    if (k === 'class') el.className = v;
    else if (k.startsWith('on')) el.addEventListener(k.slice(2), v);
    else if (k in el) el[k] = v;
    else el.setAttribute(k, v === true ? '' : v);
  }
  for (const kid of kids.flat()) {
    if (kid != null && kid !== false) el.append(kid instanceof Node ? kid : String(kid));
  }
  return el;
}

let viewSeq = 0;
let timers = [];

// render replaces the screen and stops the previous screen's timers. It
// returns a check that tells async work whether its screen is still shown.
function render(...nodes) {
  timers.forEach((t) => clearTimeout(t));
  timers = [];
  const seq = ++viewSeq;
  app.replaceChildren(...nodes.flat().filter((n) => n != null && n !== false));
  window.scrollTo(0, 0);
  return () => seq === viewSeq;
}
// longText: a text of any length. A long one shows its beginning and a button
// for the rest. brief: a shorter beginning, where something else matters more.
function longText(text, cls, brief = false) {
  const p = h('p', { class: `long-text ${cls}` }, text);
  const more = h('button', { class: 'link more', type: 'button', hidden: true, onclick: () => set(!box.classList.contains('open')) });
  const box = h('div', { class: brief ? 'long brief' : 'long' }, p, more);
  const set = (open) => {
    const top = box.getBoundingClientRect().top;
    box.classList.toggle('open', open);
    more.textContent = open ? t('ย่อรายละเอียด') : t('อ่านรายละเอียดทั้งหมด');
    more.setAttribute('aria-expanded', String(open));
    // Closed from far down: back to where the text starts, not somewhere below it.
    if (!open && top < 0) window.scrollTo(0, window.scrollY + box.getBoundingClientRect().top - 16);
  };
  set(false);
  // Only the screen knows how many lines it takes: measured once shown, and
  // again when the width changes. A few lines over are not worth a button.
  const measure = () => {
    const line = parseFloat(getComputedStyle(p).lineHeight) || 22;
    const long = p.scrollHeight > line * (brief ? 6 : 11);
    box.classList.toggle('cut', long);
    more.hidden = !long;
  };
  if (window.ResizeObserver) new ResizeObserver(measure).observe(box);
  else requestAnimationFrame(measure);
  return box;
}

// A coupon's details and conditions: two tabs when it has both, so the page
// stays short. Coupons from before conditions had their own field keep it
// all in the details: one heading, as before. heading = false: the section
// already has one.
function textTabs(details, conditions, cls, brief = false, heading = true) {
  const parts = [
    [t('รายละเอียด'), details],
    [t('เงื่อนไข'), conditions],
  ].filter(([, text]) => text);
  if (!parts.length) return null;
  if (parts.length === 1) {
    const [[name, text]] = parts;
    return h('div', { class: heading ? 'details' : '' }, heading || name !== t('รายละเอียด') ? h('h2', null, name) : null, longText(text, cls, brief));
  }
  const { bar, panels } = tabbed(parts.map(([name, text]) => [name, longText(text, cls, brief)]));
  return h('div', { class: heading ? 'details' : '' }, bar, ...panels);
}

// Tabs over panels: parts are [name, content], first one shown unless start.
// onShow(n) hears which one is shown; show(n) switches from outside.
function tabbed(parts, start = 0, onShow) {
  const panels = parts.map(([, content]) => h('div', { role: 'tabpanel' }, content));
  const tabs = parts.map(([name], i) =>
    h('button', { type: 'button', role: 'tab', class: 'text-tab', onclick: () => show(i), onkeydown: (e) => arrows(e, i) }, name),
  );
  const show = (n) => {
    tabs.forEach((tab, i) => {
      tab.setAttribute('aria-selected', String(i === n));
      tab.tabIndex = i === n ? 0 : -1;
      panels[i].hidden = i !== n;
    });
    onShow?.(n);
  };
  const arrows = (e, i) => {
    if (e.key !== 'ArrowLeft' && e.key !== 'ArrowRight') return;
    const n = (i + (e.key === 'ArrowRight' ? 1 : tabs.length - 1)) % tabs.length;
    show(n);
    tabs[n].focus();
  };
  show(start);
  return { bar: h('div', { class: 'text-tabs', role: 'tablist' }, ...tabs), panels, show };
}

const later = (ms, fn) => timers.push(setTimeout(fn, ms));
const every = (ms, fn) => timers.push(setInterval(fn, ms));

function busy(btn, on, label) {
  if (on) {
    btn.dataset.label = btn.textContent;
    btn.textContent = label ?? t('กรุณารอสักครู่…');
  } else if (btn.dataset.label) {
    btn.textContent = btn.dataset.label;
  }
  btn.disabled = on;
}

const spinner = () => h('div', { class: 'center' }, h('div', { class: 'spinner', role: 'status' }));
const fmtDate = (s) =>
  new Intl.DateTimeFormat(locale(), { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(s));
const fmtNum = (n) => Number(n).toLocaleString(locale());
const fmtMonth = (m) => new Intl.DateTimeFormat(locale(), { month: 'long', year: 'numeric' }).format(new Date(`${m}-15T12:00:00`));
const serverNow = () => Date.now() + state.clockOffset;

// How long a coupon can be used after claiming, in the unit it was set in.
const fmtWithin = (min) =>
  min % 1440 === 0 ? t('{n} วัน', { n: fmtNum(min / 1440) }) : min % 60 === 0 ? t('{n} ชั่วโมง', { n: fmtNum(min / 60) }) : t('{n} นาที', { n: fmtNum(min) });

function fmtCountdown(ms) {
  const s = Math.max(0, Math.floor(ms / 1000));
  const d = Math.floor(s / 86400);
  const pad = (n) => String(n).padStart(2, '0');
  const hms = `${pad(Math.floor((s % 86400) / 3600))}:${pad(Math.floor((s % 3600) / 60))}:${pad(s % 60)}`;
  return d > 0 ? t('{n} วัน {time}', { n: d, time: hms }) : hms;
}

function safeImage(url) {
  // On a developer's machine (no picture bucket) the showcase keeps its
  // pictures in the page itself; a built app shows https pictures only.
  if (import.meta.env.DEV && typeof url === 'string' && /^data:image\/(jpeg|png);base64,/.test(url)) return url;
  try {
    return new URL(url).protocol === 'https:' ? url : null;
  } catch {
    return null;
  }
}

// The small copy the API keeps beside each picture of ours (images.SmallKey).
const smallImage = (src) => (/\/i\/[0-9a-f]{40}\.(jpg|png)$/.test(src ?? '') ? src.replace(/(\.\w+)$/, '-640$1') : null);

// framed shows a picture whole in a fixed shape (coupon 1:1, banner 16:9):
// a picture of another shape is not cut, it sits on a blurred copy of
// itself, so the words merchants put in their pictures stay readable.
function framed(url, cls, props = {}) {
  const src = safeImage(url);
  const small = props.small && smallImage(src);
  const bg = h('img', { class: 'bg', alt: '', 'aria-hidden': 'true', src: small || src || noImage, loading: props.loading });
  bg.addEventListener('error', () => {
    if (small && bg.src === small) bg.src = src;
    else bg.remove();
  });
  return h('div', { class: `frame ${cls}` }, bg, pic(url, { ...props, class: 'fg' }));
}

// pic shows a picture, or the "no picture" image when there is no link or
// the link does not load (deleted file, broken host, blocked by CSP).
// With small (cards, lists): the 640 px copy, or the picture itself when it
// has none yet (api -images-small).
function pic(url, { small, ...props } = {}) {
  const src = safeImage(url);
  const copy = small && smallImage(src);
  const el = h('img', { alt: '', ...props, src: copy || src || noImage });
  el.addEventListener('error', () => {
    if (copy && el.src === copy) el.src = src;
    else if (el.src !== noImage && !el.src.endsWith('no-image.svg')) el.src = noImage;
  });
  return el;
}

// ---------------------------------------------------------------------------
// API

const isThai = (text) => /[\u0e00-\u0e7f]/.test(text);

// A fault on our side shows the request's reference code, so Support can
// find exactly what happened from a screenshot.
function withRef(text, status, ref) {
  if (status < 500 || !ref) return text;
  const label = t('รหัสอ้างอิง');
  return `${text} (${lang() !== 'th' && isThai(label) ? 'Ref' : label} ${ref})`;
}

class ApiError extends Error {
  constructor(status, body) {
    const thai = body?.message || 'ระบบขัดข้อง ลองใหม่อีกครั้ง';
    const said = t(thai);
    // One we have no translation for: better something they can read.
    super(withRef(lang() !== 'th' && isThai(said) ? t('ระบบขัดข้อง ลองใหม่อีกครั้ง') : said, status, body?.ref));
    this.thai = withRef(thai, status, body?.ref); // for staff
    this.ref = body?.ref;
    this.status = status;
    this.code = body?.error;
    this.extra = body?.extra;
  }
}

async function api(path, { method = 'GET', body, retry = true } = {}) {
  const headers = { 'X-Lang': lang() };
  if (state.token) headers.Authorization = `Bearer ${state.token}`;
  if (!state.user && state.loginId) headers['X-Login'] = state.loginId;
  if (body) headers['Content-Type'] = 'application/json';
  let res;
  try {
    res = await fetch(`/v1${path}`, { method, headers, body: body ? JSON.stringify(body) : undefined });
  } catch {
    throw new ApiError(0, { error: 'network', message: 'เชื่อมต่อไม่ได้ ตรวจสอบอินเทอร์เน็ตแล้วลองใหม่' });
  }
  const data = await res.json().catch(() => null);
  if (res.status === 401 && retry && !path.startsWith('/auth/')) {
    // Session ended: in the LINE app it may go on (another token); else sign in again.
    if (!state.user) state.next = state.again; // looking at a coupon without signing in: what they opened comes after
    state.user = null;
    if (await login()) return api(path, { method, body, retry: false });
    return new Promise(() => {}); // the sign-in page is showing
  }
  if (!res.ok) throw new ApiError(res.status, data);
  return data;
}

function setSession(s) {
  if (s.token) {
    state.token = s.token;
    localStorage.setItem(TOKEN, s.token);
  }
  state.user = s.user;
}

function endSession() {
  state.token = null;
  state.user = null;
  localStorage.removeItem(TOKEN);
  sessionStorage.removeItem('shopDraft'); // a shop's form (shop.js)
  newLoginId();
}

function newLoginId() {
  state.loginId = crypto.randomUUID().replaceAll('-', '');
  sessionStorage.setItem('login', state.loginId);
}

function devIdToken() {
  // Local testing without LINE (the API accepts this only with AUTH_DEV_BYPASS).
  const params = new URLSearchParams(location.search);
  let id = params.get('dev') || localStorage.getItem('devUser');
  if (!id) id = `U${crypto.randomUUID().replaceAll('-', '')}`;
  localStorage.setItem('devUser', id);
  return `dev:${id}`;
}

// A friend's link, a shop's link or a sign: what it leads to first, the
// sign-in when they want it.
function lookFirst() {
  state.guest = false;
  if (state.campaignId) campaignView();
  else shopPage(state.door);
}

// login: true = signed in; false = the sign-in page is showing.
async function login() {
  if (WEB) {
    try {
      state.user = await api('/me', { retry: false });
      return true;
    } catch (e) {
      if (e.status !== 401) throw e;
      if (state.guest) {
        lookFirst();
        return false;
      }
      return signIn();
    }
  }
  let idToken;
  if (LIFF_ID) {
    idToken = liff.getIDToken();
    if (!idToken) {
      liff.login({ redirectUri: location.href });
      return new Promise(() => {}); // page is navigating away
    }
  } else {
    idToken = devIdToken();
  }
  state.idToken = idToken;
  state.token ??= localStorage.getItem(TOKEN);
  let r;
  try {
    r = await api('/auth/line', { method: 'POST', body: { idToken, friend: await friendship() }, retry: false });
  } catch (e) {
    // An old ID token outside LINE: sign in again to get a fresh one.
    if (e.code === 'invalid_id_token' && LIFF_ID && !liff.isInClient()) {
      liff.logout();
      liff.login({ redirectUri: location.href });
      return new Promise(() => {});
    }
    throw e;
  }
  if (r.needLogin) {
    state.consented = !!r.consented;
    endSession();
    if (state.guest) {
      lookFirst();
      return false;
    }
    return signIn();
  }
  setSession(r);
  return true;
}

// Whether the LINE account is a friend of our Official Account (for
// messages later); null when LINE can't say.
async function friendship() {
  if (!LIFF_ID) return null;
  try {
    return (await liff.getFriendship()).friendFlag;
  } catch {
    return null;
  }
}

function signIn() {
  state.user = null;
  phoneView();
  return false;
}

// Signed in: count the visit and show the page.
function started() {
  state.guest = false;
  state.left = null;
  state.checkHuman();
  newLoginId(); // the next sign-in gets its own
  api('/app/open', { method: 'POST' })
    .then((r) => setNear(r.near))
    .catch(() => {});
  route();
}

// ---------------------------------------------------------------------------
// screens

function topbar(action) {
  const u = state.user ?? {};
  const pic = safeImage(u.picture);
  return h(
    'header',
    { class: 'topbar' },
    h(
      'div',
      { class: 'who' },
      avatarImg(pic),
      h('span', { class: 'name' }, u.name || ''),
    ),
    h(
      'div',
      { class: 'top-actions' },
      action ? h('button', { class: 'link', type: 'button', onclick: action.fn }, action.label) : null,
      u.phoneVerified
        ? h('button', { class: 'gear', type: 'button', 'aria-label': t('ตั้งค่า'), onclick: settingsMenu }, icon('gear'))
        : h('button', { class: 'link', type: 'button', 'aria-label': t('ภาษา'), onclick: langSheet }, LANGS.find(([id]) => id === lang())[1]),
    ),
  );
}

// The texts in another language: the screen is shown again, and what comes from
// the server is asked for again.
function langSheet() {
  sheet((close) => [
    h('h2', null, t('ภาษา')),
    ...LANGS.map(([id, name]) =>
      h(
        'button',
        {
          class: 'menu-row',
          type: 'button',
          lang: id,
          'aria-pressed': String(id === lang()),
          onclick: async () => {
            close();
            if (id === lang()) return;
            setLang(id);
            await loadTexts();
            (state.again ?? (() => location.reload()))();
          },
        },
        name,
        id === lang() ? icon('check', 'plain') : null,
      ),
    ),
    h('button', { class: 'btn secondary', type: 'button', onclick: close }, t('ปิด')),
  ]);
}

// A sheet over the screen; render() of the next screen takes it away too.
function sheet(build) {
  const close = () => {
    bg.remove();
    document.removeEventListener('keydown', onKey);
  };
  const onKey = (e) => e.key === 'Escape' && close();
  const box = h('div', { class: 'sheet', role: 'dialog', 'aria-modal': 'true' }, ...build(close));
  const bg = h('div', { class: 'sheet-bg', onclick: (e) => e.target === bg && close() }, box);
  document.addEventListener('keydown', onKey);
  app.append(bg);
  return close;
}

// A coupon to be used within a time after claiming says so before it is
// claimed, as not using it in time loses it. go: claims it. c: a coupon of the
// campaign page or a card.
function agreeTime(c, go) {
  if (!c.useMinutes) return go();
  const now = Date.now() + (state.clockOffset || 0);
  const closes = Date.parse(c.closesAt);
  const full = now + c.useMinutes * 60e3 <= closes; // else the closing time comes first
  const date = fmtDate(full ? now + c.useMinutes * 60e3 : closes);
  sheet((close) => [
    h('h2', null, full ? t('ต้องใช้ภายใน {time}', { time: fmtWithin(c.useMinutes) }) : t('ต้องใช้ก่อน {date}', { date })),
    full ? h('p', null, t('ถ้ากดรับตอนนี้ ต้องใช้คูปองก่อน {date}', { date })) : null,
    h('p', { class: 'notice' }, t('ใช้ไม่ทันเวลา สิทธิ์จะหมดทันที และรับคูปองนี้ซ้ำไม่ได้')),
    h(
      'button',
      {
        class: 'btn',
        type: 'button',
        onclick: () => {
          close();
          go();
        },
      },
      t('ตกลง รับสิทธิ์'),
    ),
    h('button', { class: 'btn secondary', type: 'button', onclick: close }, t('ยังไม่รับ')),
  ].filter(Boolean));
}

// A province <select>; the list comes from the server once.
let regionList = null;
function provinceSelect(first, value = '') {
  const el = h('select', null, h('option', { value: '' }, first));
  const add = (box, names) => names.forEach((p) => box.append(h('option', { value: p }, t(p))));
  if (value) add(el, [value]); // shown until the list is here
  el.value = value;
  regionList ??= api('/provinces').catch((x) => {
    regionList = null; // try again next time
    throw x;
  });
  regionList
    .then((regions) => {
      const now = el.value;
      el.replaceChildren(el.options[0]);
      for (const r of regions) {
        const g = h('optgroup', { label: t(r.name) });
        add(g, lang() === 'th' ? r.provinces : r.provinces.toSorted?.((a, b) => t(a).localeCompare(t(b), locale())) ?? r.provinces);
        el.append(g);
      }
      el.value = now;
    })
    .catch(() => {});
  return el;
}

// The same, to type in and search.
const provinceBox = (select) => typeahead(select, { blank: true, none: t('ไม่พบ ลองพิมพ์คำอื่น') });

// Which province the person lives in, and whether they want offers over LINE
// for it and for the places they claim or use coupons at: two separate answers, both optional, both can be changed or taken back.
function provinceSheet(done = () => {}) {
  const select = provinceSelect(t('ไม่ระบุ'), state.user.province);
  const offers = h('input', { type: 'checkbox' });
  offers.checked = !!state.user.offers;
  const err = h('p', { class: 'err' });
  const save = h('button', { class: 'btn', type: 'button' }, t('บันทึก'));
  sheet((close) => {
    save.onclick = async () => {
      err.textContent = '';
      busy(save, true, t('กำลังบันทึก…'));
      try {
        const r = await api('/me/province', { method: 'PUT', body: { province: select.value, offers: offers.checked } });
        Object.assign(state.user, r);
        close();
        done();
      } catch (x) {
        busy(save, false);
        err.textContent = x.message;
      }
    };
    return [
      h('h2', null, t('จังหวัดของคุณ')),
      h('p', { class: 'muted small' }, t('เราใช้ดูว่าลูกค้าอยู่จังหวัดไหน เพื่อหาคูปองใกล้บ้านมาให้ ไม่เก็บตำแหน่ง GPS เปลี่ยนหรือลบได้ที่ปุ่มตั้งค่า')),
      h('label', { class: 'field' }, t('จังหวัดที่อยู่'), provinceBox(select)),
      h('label', { class: 'check' }, offers, h('span', null, t('ยินยอมรับข่าวโปรโมชั่นทาง LINE โดยดูจากจังหวัดที่อยู่ และสาขาหรือสถานที่ที่รับหรือใช้คูปอง (ไม่บังคับ)'))),
      err,
      save,
      h('button', { class: 'btn secondary', type: 'button', onclick: close }, t('ยกเลิก')),
    ];
  });
}

// The gear: the language, the verified number, My details (with the
// province), Near me, offers over LINE and logging out (verify a number
// again, as when changing it).
// highlightNear: opened from the Near me menu while it is off.
function settingsMenu({ highlightNear = false } = {}) {
  const phone = h('span', { class: 'value' }, t('กำลังโหลด…'));
  sheet((close) => [
    h('h2', null, t('ตั้งค่า')),
    h(
      'button',
      {
        class: 'menu-row',
        type: 'button',
        onclick: () => {
          close();
          langSheet();
        },
      },
      // Also in English: for someone who cannot read the language it is in.
      h('span', { class: 'muted' }, lang() === 'en' ? 'Language' : `${t('ภาษา')} / Language`),
      h('span', { class: 'value' }, `${LANGS.find(([id]) => id === lang())[1]} ›`),
    ),
    h('div', { class: 'menu-row' }, h('span', { class: 'muted' }, t('เบอร์ที่ยืนยัน')), phone),
    h(
      'button',
      {
        class: 'menu-row',
        type: 'button',
        onclick: () => {
          close();
          profileView();
        },
      },
      h('span', { class: 'muted' }, t('ข้อมูลของฉัน')),
      h('span', { class: 'value' }, `${t('รูป ชื่อ และจังหวัด')} ›`),
    ),
    state.near && navigator.geolocation && !state.door ? nearSwitch(close, highlightNear) : null,
    offersSwitch(),
    h(
      'button',
      {
        class: 'menu-row danger',
        type: 'button',
        onclick: () => {
          close();
          confirmLogout();
        },
      },
      t('ออกจากระบบ'),
    ),
    h('button', { class: 'btn secondary', type: 'button', onclick: close }, t('ปิด')),
  ]);
  api('/me')
    .then((me) => (phone.textContent = me.phone || '-'))
    .catch(() => (phone.textContent = '-'));
}

// Near me on / off. On asks the phone for the position (the phone may ask
// them first), then shows the coupons near them.
function nearSwitch(close, highlight) {
  const on = () => nearAnswer() === '1';
  const sw = h('button', { class: 'switch', type: 'button', role: 'switch', 'aria-label': t('คูปองใกล้ฉัน') });
  const note = h('span', { class: 'small muted' });
  const show = (msg) => {
    sw.setAttribute('aria-checked', String(on()));
    note.textContent = msg || (on() ? t('ใช้ตำแหน่งของคุณอยู่') : t('เปิดเพื่อดูคูปองในที่ที่คุณอยู่'));
    note.classList.toggle('err', !!msg);
  };
  sw.onclick = async () => {
    if (on()) {
      storeNear(false);
      show();
      if (document.querySelector('.nav-near.on')) {
        close();
        homeView();
      }
      return;
    }
    sw.disabled = true;
    sw.setAttribute('aria-busy', 'true');
    note.textContent = t('กำลังหาตำแหน่ง…');
    const x = await locate().then(() => null, (e) => e);
    sw.disabled = false;
    sw.removeAttribute('aria-busy');
    if (!x) {
      close();
      return nearView();
    }
    show(x.code === 1 ? t('มือถือไม่อนุญาตให้ใช้ตำแหน่ง เปิดสิทธิ์ตำแหน่งของแอป LINE ในการตั้งค่ามือถือ แล้วลองอีกครั้ง') : t('หาตำแหน่งไม่สำเร็จ ลองอีกครั้ง'));
  };
  show();
  const row = h(
    'div',
    { class: `menu-row near-row${highlight ? ' hl' : ''}` },
    h(
      'span',
      { class: 'near-text' },
      h('span', { class: highlight ? '' : 'muted' }, t('คูปองใกล้ฉัน')),
      note,
      h('span', { class: 'small muted' }, t('มือถือของคุณเป็นผู้เทียบระยะ เราไม่ได้รับและไม่เก็บพิกัดของคุณ')),
    ),
    sw,
  );
  if (highlight) requestAnimationFrame(() => sw.focus());
  return row;
}

// Offers over LINE on / off: the consent the province sheet asks for, here
// to change or take back at any time. The province stays as it is.
function offersSwitch() {
  const sw = h('button', { class: 'switch', type: 'button', role: 'switch', 'aria-label': t('รับข่าวโปรโมชั่นทาง LINE') });
  const note = h('span', { class: 'small muted' });
  const show = (msg) => {
    sw.setAttribute('aria-checked', String(!!state.user.offers));
    note.textContent = msg || t('ดูจากจังหวัดที่อยู่ และสาขาหรือสถานที่ที่รับหรือใช้คูปอง ปิดได้ทุกเมื่อ');
    note.classList.toggle('err', !!msg);
  };
  sw.onclick = async () => {
    const offers = !state.user.offers;
    sw.disabled = true;
    sw.setAttribute('aria-busy', 'true');
    try {
      const r = await api('/me/province', { method: 'PUT', body: { province: state.user.province || '', offers } });
      Object.assign(state.user, r);
      show();
    } catch (x) {
      show(x.message);
    }
    sw.disabled = false;
    sw.removeAttribute('aria-busy');
  };
  show();
  return h(
    'div',
    { class: 'menu-row near-row' },
    h('span', { class: 'near-text' }, h('span', { class: 'muted' }, t('รับข่าวโปรโมชั่นทาง LINE')), note),
    sw,
  );
}

// The Near me menu, banners and links: the coupons when it is on, otherwise
// the switch in the settings, highlighted.
const openNear = () => (nearAnswer() === '1' ? nearView() : settingsMenu({ highlightNear: true }));

function confirmLogout() {
  sheet((close) => [
    h('h2', null, t('ออกจากระบบ?')),
    h('p', { class: 'muted' }, t('ต้องยืนยันเบอร์โทรศัพท์ด้วยรหัส OTP อีกครั้งจึงจะใช้งานต่อได้ สิทธิ์ที่รับไว้แล้วยังอยู่ครบ')),
    h('p', { class: 'small muted' }, t('คูปองเป็นของแต่ละเบอร์ ถ้าจะใช้เบอร์อื่น ให้ออกจากระบบแล้วเข้าด้วยเบอร์นั้น')),
    h('button', { class: 'btn', type: 'button', onclick: close }, t('ยกเลิก')),
    h(
      'button',
      {
        class: 'btn secondary danger',
        type: 'button',
        onclick: () => {
          close();
          logout();
        },
      },
      t('ออกจากระบบ'),
    ),
  ]);
}

const walletLink = () => ({ label: t('สิทธิ์ของฉัน'), fn: walletView });
// Back to the campaign the LINE link opened (?c=), from the wallet.
const campaignLink = () =>
  state.linkCampaign
    ? {
        label: t('‹ กลับ'),
        fn: () => {
          state.campaignId = state.linkCampaign;
          state.source = 'link';
          state.fromHome = false;
          state.fromList = null;
          state.fromShop = null;
          campaignView();
        },
      }
    : null;
// From the campaign page: back where the person came from.
const campaignBack = () => {
  if (state.fromShop) return { label: t('‹ กลับ'), fn: () => shopPage(state.fromShop.key, state.fromShop.back) };
  if (!state.user) return { label: t('เข้าสู่ระบบ'), fn: signIn };
  if (state.fromSearch) return { label: t('‹ ผลการค้นหา'), fn: searchView };
  if (state.fromList?.near) return { label: t('‹ ใกล้ฉัน'), fn: nearBack };
  if (state.fromList) return { label: t('‹ คูปองทั้งหมด'), fn: () => listView(state.fromList) };
  return state.fromHome ? { label: t('‹ หน้าแรก'), fn: homeView } : walletLink();
};

function errorView(e) {
  render(
    h(
      'div',
      { class: 'center' },
      h(
        'div',
        { class: 'stack' },
        e?.status === 0 ? mascot('offline') : h('div', { class: 'icon no' }, icon('alert')),
        h('h2', null, t('เกิดข้อผิดพลาด')),
        h('p', { class: 'muted' }, e?.message || String(e)),
        h('button', { class: 'btn secondary', type: 'button', onclick: () => location.reload() }, t('ลองใหม่')),
      ),
    ),
  );
}

// A link to a coupon that is not there.
function goneView(e) {
  render(
    topbar(campaignBack()),
    h(
      'div',
      { class: 'center' },
      h(
        'div',
        { class: 'stack' },
        mascot('search'),
        h('h2', null, e.message),
        h('button', { class: 'btn', type: 'button', onclick: () => homeView() }, t('ดูคูปองที่ยังรับได้')),
      ),
    ),
    bottomNav(null),
  );
}

// A link next to the consent box, when the console has one.
function docLink(url, label) {
  const u = safeLink(url);
  return u ? h('a', { href: u, target: '_blank', rel: 'noopener' }, label) : null;
}

const safeLink = (url) => {
  try {
    const u = new URL(url);
    return u.protocol === 'https:' ? u.href : '';
  } catch {
    return '';
  }
};

// Sign in: the number, the consent boxes and (on the web) "remember this device".
function phoneView(prefill = '', said = {}) {
  state.checkHuman();
  state.again = () => phoneView(input.value, { error: err.textContent });
  const input = h('input', {
    type: 'tel',
    inputmode: 'numeric',
    autocomplete: 'tel-national',
    placeholder: '08X-XXX-XXXX',
    maxLength: 13,
    value: prefill,
    required: true,
  });
  const terms = h('input', { type: 'checkbox', checked: !!said.terms });
  const offers = h('input', { type: 'checkbox', checked: !!said.offers });
  const remember = h('input', { type: 'checkbox', checked: said.remember ?? true });
  const err = h('p', { class: 'err' }, said.error || '');
  const btn = h('button', { class: 'btn', type: 'submit' }, t('ขอรหัส OTP'));
  const askTerms = !state.consented;

  async function submit(e) {
    e.preventDefault();
    err.textContent = '';
    if (askTerms && !terms.checked) {
      err.textContent = t('กรุณายอมรับข้อกำหนดการใช้งานและนโยบายความเป็นส่วนตัว');
      return;
    }
    const choice = { terms: askTerms && terms.checked, offers: offers.checked, remember: WEB && remember.checked };
    busy(btn, true, t('กำลังส่งรหัส…'));
    try {
      const r = await withHuman(() => api('/auth/otp', { method: 'POST', body: { phone: input.value, terms: choice.terms, offers: choice.offers } }));
      otpView(input.value, r, choice);
    } catch (x) {
      busy(btn, false);
      if (x.code === 'otp_cooldown') {
        // A code was sent less than a minute ago: go enter it.
        return otpView(input.value, { resendIn: x.extra?.retryAfter ?? 60 }, choice);
      }
      err.textContent = x.message;
    }
  }

  // What can be looked at without signing in: the coupon, or the shop whose link they came by.
  const shop = state.door ?? state.left;
  const back = state.campaignId && (WEB || state.door) ? campaignView : shop ? () => shopPage((state.door = shop)) : null;
  const links = [docLink(state.config.termsUrl, t('อ่านข้อกำหนดการใช้งาน')), docLink(state.config.privacyUrl, t('อ่านนโยบายความเป็นส่วนตัว'))].filter(Boolean);
  render(
    topbar(back ? { label: t('‹ กลับ'), fn: back } : null),
    h(
      'div',
      { class: 'card stack' },
      h(
        'div',
        null,
        // An invited shop lands here first (shop.js).
        h('h1', null, state.shopInvite ? t('กรอกข้อมูลต่อ') : t('เข้าสู่ระบบด้วยเบอร์โทรศัพท์')),
        h(
          'p',
          { class: 'muted' },
          state.shopInvite
            ? t('ใช้เบอร์ที่กรอกในใบสมัคร ยืนยันด้วยรหัส OTP ก่อน เบอร์นี้จะใช้เข้าจัดการร้านต่อไป')
            : t('เราจะส่งรหัส OTP ไปที่เบอร์นี้ คูปองของคุณผูกกับเบอร์ ใช้ได้ทั้งใน LINE และบนเว็บ'),
        ),
      ),
      h(
        'form',
        { class: 'stack', onsubmit: submit, novalidate: true },
        h('label', { class: 'field' }, t('เบอร์มือถือ'), input),
        askTerms ? h('label', { class: 'check' }, terms, h('span', null, t('ฉันยอมรับข้อกำหนดการใช้งานและนโยบายความเป็นส่วนตัว'))) : null,
        askTerms && links.length ? h('p', { class: 'small doc-links' }, ...links.flatMap((l, i) => (i ? [' · ', l] : [l]))) : null,
        h('label', { class: 'check' }, offers, h('span', null, t('ยินยอมรับข่าวสารและโปรโมชัน (ไม่บังคับ)'))),
        WEB
          ? h(
              'label',
              { class: 'check' },
              remember,
              h('span', null, t('จดจำเครื่องนี้'), h('span', { class: 'small muted block' }, t('ไม่ต้องติ๊ก ถ้าใช้เครื่องร่วมกับผู้อื่น'))),
            )
          : null,
        err,
        btn,
      ),
    ),
  );
  input.focus();
}

function otpView(phoneInput, r, choice) {
  const input = h('input', {
    type: 'text',
    class: 'code',
    inputmode: 'numeric',
    autocomplete: 'one-time-code',
    pattern: '[0-9]*',
    maxLength: 8,
    required: true,
  });
  const err = h('p', { class: 'err' });
  const btn = h('button', { class: 'btn', type: 'submit' }, t('ยืนยัน'));
  const sentText = (x, again) =>
    t(again ? 'ส่งรหัสใหม่ไปที่ {to} แล้ว' : 'ส่งรหัสไปที่ {to} แล้ว', { to: x.sentTo }) + (x.ref ? ` (Ref: ${x.ref})` : '');
  const sentTo = h('p', { class: 'muted' }, r.sentTo ? sentText(r) : t('กรอกรหัสล่าสุดที่ได้รับทาง SMS'));
  const resend = h('button', { class: 'link', type: 'button', disabled: true });

  let left = r.resendIn ?? 60;
  state.again = () => otpView(phoneInput, { ...r, resendIn: left }, choice);
  const tick = () => {
    if (left > 0) {
      resend.disabled = true;
      resend.textContent = t('ขอรหัสใหม่ได้ใน {n} วินาที', { n: left });
      left -= 1;
    } else {
      resend.disabled = false;
      resend.textContent = t('ขอรหัสใหม่');
    }
  };

  resend.onclick = async () => {
    resend.disabled = true;
    err.textContent = '';
    try {
      const r2 = await withHuman(() => api('/auth/otp', { method: 'POST', body: { phone: phoneInput, terms: choice.terms, offers: choice.offers } }));
      sentTo.textContent = sentText(r2, true);
      input.value = '';
      left = r2.resendIn;
    } catch (x) {
      err.textContent = x.message;
      if (x.extra?.retryAfter) left = x.extra.retryAfter;
    }
    tick();
  };

  // The code from the SMS, offered above the keyboard (iPhone) or by the
  // keyboard (Android), comes in one go: sent at once. The field itself is
  // left as iOS expects it (the code suggestion depends on its attributes).
  let before = 0;
  input.oninput = (e) => {
    const n = input.value.replace(/\D/g, '').length;
    const filled = e.inputType === 'insertReplacementText' || e.inputType === 'insertFromPaste' || n - before >= 4;
    before = n;
    if (filled && n >= 4 && !btn.disabled) btn.click();
  };

  async function submit(e) {
    e.preventDefault();
    const code = input.value.replace(/\D/g, '');
    if (!code) return;
    err.textContent = '';
    busy(btn, true, t('กำลังตรวจสอบ…'));
    try {
      const body = { code, remember: choice.remember };
      if (!WEB) Object.assign(body, { idToken: state.idToken, friend: await friendship() });
      setSession(await api('/auth/verify', { method: 'POST', body }));
      started();
    } catch (x) {
      busy(btn, false);
      if (x.code === 'consent_required') {
        // This number's wallet has not accepted the terms yet: ask.
        state.consented = false;
        return phoneView(phoneInput, { ...choice, error: x.message });
      }
      err.textContent =
        x.code === 'otp_wrong' && x.extra?.triesLeft != null
          ? `${x.message} (${t('เหลือ {n} ครั้ง', { n: x.extra.triesLeft })})`
          : x.message;
      input.select();
    }
  }

  render(
    topbar({ label: t('เปลี่ยนเบอร์'), fn: () => phoneView(phoneInput, choice) }),
    h(
      'form',
      { class: 'card stack', onsubmit: submit, novalidate: true },
      h('div', null, h('h1', null, t('กรอกรหัส OTP')), sentTo),
      input,
      err,
      btn,
      h('div', { class: 'center' }, resend),
    ),
  );
  tick();
  every(1000, tick);
  // Phones: no focus from code. iOS offers the code from the SMS only once the
  // person taps the field; a field focused for them gets the keyboard but no code.
  if (!matchMedia('(pointer: coarse)').matches) input.focus();
}

// Your details, from the settings menu. Nothing here is needed to get a coupon.
async function profileView() {
  render(topbar(), spinner());
  let me;
  try {
    me = await api('/me');
  } catch (e) {
    return errorView(e);
  }
  // Not saved yet: the name from LINE to start with.
  const first = h('input', { type: 'text', autocomplete: 'given-name', enterkeyhint: 'next', maxLength: 60, value: me.firstName || (me.line ? me.name || '' : ''), required: true });
  const last = h('input', { type: 'text', autocomplete: 'family-name', enterkeyhint: 'next', maxLength: 60, value: me.lastName || '' });
  const minAge = Number(state.config.minAge) || 0;
  const locked = !!me.birthDate && !me.birthEdit;
  const dob = birthPicker(me.birthDate, minAge, () => (err.textContent = ''));
  const province = provinceSelect(t('เลือกจังหวัด'), me.province || '');
  const err = h('p', { class: 'err', role: 'alert' });
  const btn = h('button', { class: 'btn', type: 'submit' }, t('บันทึก'));
  state.again = profileView;
  const back = homeView;
  first.oninput = () => first.removeAttribute('aria-invalid');

  async function submit(e) {
    e.preventDefault();
    err.textContent = '';
    if (!first.value.trim()) {
      first.setAttribute('aria-invalid', 'true');
      err.textContent = t('กรุณากรอกชื่อ');
      return first.focus();
    }
    const birthDate = locked ? me.birthDate : dob.value();
    if (!locked && !dob.empty()) {
      const why = dob.check();
      if (why) {
        err.textContent = why;
        return dob.focus();
      }
    }
    busy(btn, true, t('กำลังบันทึก…'));
    try {
      const u = await api('/me/profile', {
        method: 'PUT',
        body: { firstName: first.value, lastName: last.value, birthDate, province: province.value },
      });
      Object.assign(state.user, { province: u.province, needProfile: false, name: state.user.line && state.user.name ? state.user.name : u.firstName });
      back();
    } catch (x) {
      busy(btn, false);
      err.textContent = x.code === 'too_young' ? t('ต้องมีอายุ {n} ปีขึ้นไปจึงจะใช้งานได้', { n: x.extra?.minAge }) : x.message;
    }
  }

  // Enter moves on rather than sending a half-filled form.
  first.onkeydown = (e) => e.key === 'Enter' && (e.preventDefault(), last.focus());
  last.onkeydown = (e) => e.key === 'Enter' && !locked && (e.preventDefault(), dob.focus());

  const birthNote = locked
    ? t('วันเกิดแก้ไขเองไม่ได้ หากไม่ถูกต้อง กรุณาติดต่อเจ้าหน้าที่')
    : t('ใช้รับสิทธิพิเศษวันเกิด บันทึกแล้วจะแก้ไขเองไม่ได้');

  render(
    topbar({ label: t('‹ หน้าแรก'), fn: back }),
    h(
      'form',
      { class: 'card stack profile', onsubmit: submit, novalidate: true },
      h(
        'div',
        null,
        h('h1', null, t('ข้อมูลของคุณ')),
        h('p', { class: 'muted' }, t('ใช้ยืนยันตัวตนเวลาติดต่อเจ้าหน้าที่ และรับสิทธิพิเศษวันเกิด')),
      ),
      pictureEditor(me),
      h('label', { class: 'field' }, t('ชื่อ'), first),
      h('label', { class: 'field' }, t('นามสกุล (ไม่บังคับ)'), last),
      h(
        'fieldset',
        { class: 'field dob-field' },
        h('legend', null, locked ? t('วันเกิด') : t('วันเกิด (ไม่บังคับ)')),
        locked ? h('p', { class: 'dob-locked' }, fmtBirth(me.birthDate)) : dob.el,
        locked ? null : dob.summary,
        h('p', { class: 'small muted' }, birthNote),
      ),
      h(
        'label',
        { class: 'field' },
        t('จังหวัดที่อยู่ (ไม่บังคับ)'),
        provinceBox(province),
        h('span', { class: 'small muted hint' }, t('ใช้หาคูปองใกล้บ้านให้คุณ ไม่เก็บตำแหน่ง GPS')),
      ),
      err,
      btn,
    ),
  );
}

// A customer's picture; the logo when there is none or it does not load.
function avatarImg(src, size = '') {
  const img = h('img', { class: `avatar ${size}`, src: src || defaultAvatar, alt: '' });
  img.onerror = () => {
    if (img.dataset.fallback) return; // the logo itself did not load
    img.dataset.fallback = '1';
    img.src = defaultAvatar;
  };
  return img;
}

// Their picture on My details: the one they chose, LINE's, or the logo.
// Changing it saves at once (it is not part of the form).
function pictureEditor(me) {
  const img = avatarImg(safeImage(me.picture), 'big');
  const msg = h('p', { class: 'small err', role: 'alert' });
  const file = h('input', { type: 'file', accept: 'image/*', hidden: true });
  const change = h('button', { class: 'btn secondary small-btn', type: 'button', onclick: () => file.click() }, t('เปลี่ยนรูป'));
  const remove = h('button', { class: 'link', type: 'button' }, me.line ? t('ใช้รูปจาก LINE') : t('ใช้รูปเริ่มต้น'));
  remove.hidden = !me.ownPicture;

  function done(u) {
    Object.assign(state.user, { picture: u.picture, ownPicture: u.ownPicture });
    Object.assign(me, { picture: u.picture, ownPicture: u.ownPicture });
    for (const a of [img, ...document.querySelectorAll('.topbar .avatar')]) {
      delete a.dataset.fallback;
      a.src = safeImage(u.picture) || defaultAvatar;
    }
    remove.hidden = !u.ownPicture;
  }
  file.onchange = async () => {
    const f = file.files?.[0];
    file.value = '';
    if (!f) return;
    msg.textContent = '';
    busy(change, true, t('กำลังอัปโหลด…'));
    try {
      done(await api('/me/picture', { method: 'POST', body: { data: await squareJPEG(f, 512) } }));
    } catch (x) {
      msg.textContent = x.message || t('อัปโหลดรูปไม่สำเร็จ ลองใหม่อีกครั้ง');
    }
    busy(change, false);
  };
  remove.onclick = async () => {
    msg.textContent = '';
    try {
      done(await api('/me/picture', { method: 'DELETE' }));
    } catch (x) {
      msg.textContent = x.message;
    }
  };
  return h(
    'div',
    { class: 'pic-edit' },
    img,
    h('div', { class: 'pic-actions' }, state.config.pictureUpload ? change : null, remove, msg),
    file,
  );
}

// A picture from the phone, cut to the middle square and made small before
// it is sent (the server decodes and re-encodes it again). Base64 JPEG.
async function squareJPEG(file, side) {
  try {
    const im = await openPicture(file);
    const s = Math.min(im.naturalWidth, im.naturalHeight);
    const out = Math.min(side, s);
    const c = document.createElement('canvas');
    c.width = c.height = out;
    const g = c.getContext('2d');
    g.fillStyle = '#fff'; // a transparent PNG stays readable as JPEG
    g.fillRect(0, 0, out, out);
    g.drawImage(im, (im.naturalWidth - s) / 2, (im.naturalHeight - s) / 2, s, s, 0, 0, out, out);
    return c.toDataURL('image/jpeg', 0.9).split(',')[1];
  } catch {
    throw Object.assign(new Error(t('รองรับเฉพาะไฟล์รูปภาพ')), { code: 'not_image' });
  }
}

// 1990-05-01 as people read it: "1 พฤษภาคม 2533" in Thai (Buddhist year),
// "1 May 1990" in English. Noon UTC keeps the day the same in every zone.
const fmtBirth = (iso) => new Intl.DateTimeFormat(locale(), { dateStyle: 'long', timeZone: 'UTC' }).format(new Date(`${iso}T12:00:00Z`));

// Years old today, by the calendar (the server checks it again).
function ageOn(y, m, d) {
  const now = new Date();
  let a = now.getFullYear() - y;
  if (now.getMonth() + 1 < m || (now.getMonth() + 1 === m && now.getDate() < d)) a--;
  return a;
}

// Date of birth as three lists (day, month by name, year) rather than the
// phone's date picker, which opens on today and makes people scroll back
// decades. Years are shown in the Buddhist era in Thai; the value is ISO.
function birthPicker(initial, minAge, onChange) {
  const [iy, im, id] = (initial || '').split('-').map(Number);
  const now = new Date();
  const top = now.getFullYear() - Math.max(minAge, 0);
  const thai = lang() === 'th';
  const sel = (name, label, auto) => h('select', { name, autocomplete: auto, 'aria-label': label }, h('option', { value: '' }, label));
  const day = sel('day', t('วัน'), 'bday-day');
  const month = sel('month', t('เดือน'), 'bday-month');
  const year = sel('year', t('ปี'), 'bday-year');
  const monthName = new Intl.DateTimeFormat(locale(), { month: 'long', timeZone: 'UTC' });
  for (let m = 1; m <= 12; m++) month.append(h('option', { value: String(m) }, monthName.format(Date.UTC(2000, m - 1, 15))));
  for (let y = top; y >= now.getFullYear() - 100; y--) year.append(h('option', { value: String(y) }, String(thai ? y + 543 : y)));
  const summary = h('p', { class: 'dob-summary', 'aria-live': 'polite' });

  // Only the days that month has (29 Feb only in a leap year).
  function fillDays() {
    const keep = Number(day.value);
    const n = new Date(Date.UTC(Number(year.value) || 2000, Number(month.value) || 1, 0)).getUTCDate();
    day.replaceChildren(h('option', { value: '' }, t('วัน')));
    for (let d = 1; d <= n; d++) day.append(h('option', { value: String(d) }, String(d)));
    if (keep && keep <= n) day.value = String(keep);
  }
  fillDays();
  if (iy) {
    if (![...year.options].some((o) => o.value === String(iy))) year.append(h('option', { value: String(iy) }, String(thai ? iy + 543 : iy)));
    year.value = String(iy);
    month.value = String(im);
    fillDays();
    day.value = String(id);
  }

  const parts = () => [Number(year.value), Number(month.value), Number(day.value)];
  const empty = () => !year.value && !month.value && !day.value;
  const value = () => {
    const [y, m, d] = parts();
    return y && m && d ? `${y}-${String(m).padStart(2, '0')}-${String(d).padStart(2, '0')}` : '';
  };
  function check() {
    const [y, m, d] = parts();
    for (const s of [day, month, year]) s.toggleAttribute('aria-invalid', !s.value);
    if (!y || !m || !d) return t('กรุณาเลือกวันเกิดให้ครบ วัน เดือน ปี');
    if (minAge && ageOn(y, m, d) < minAge) return t('ต้องมีอายุ {n} ปีขึ้นไปจึงจะใช้งานได้', { n: minAge });
    return '';
  }
  // Read back what was chosen, with the age, so a slip is caught before saving.
  function show() {
    const v = value();
    summary.className = 'dob-summary';
    summary.textContent = '';
    if (!v) return;
    const [y, m, d] = parts();
    const a = ageOn(y, m, d);
    const young = minAge && a < minAge;
    summary.classList.add(young ? 'bad' : 'ok');
    summary.textContent = young ? t('ต้องมีอายุ {n} ปีขึ้นไปจึงจะใช้งานได้', { n: minAge }) : `${fmtBirth(v)} (${t('อายุ {n} ปี', { n: a })})`;
  }
  for (const s of [day, month, year]) {
    s.onchange = () => {
      if (s !== day) fillDays();
      s.removeAttribute('aria-invalid');
      show();
      onChange?.();
    };
  }
  show();
  // Day first in Thai and English; Chinese writes the year first.
  const order = lang() === 'zh' ? [year, month, day] : [day, month, year];
  const el = h('div', { class: `dob ${lang() === 'zh' ? 'ymd' : ''}` }, ...order);
  return { el, summary, value, empty, check, focus: () => (order.find((s) => !s.value) ?? order[0]).focus() };
}

async function logout() {
  try {
    await api('/auth/logout', { method: 'POST', retry: false });
  } catch {
    // Ended already, or offline: either way this device forgets it.
  }
  endSession();
  phoneView();
}

// Nothing for a coupon that works everywhere.
const usableIn = (places) => (places?.length ? h('p', { class: 'small' }, t('ใช้ได้ที่ {places}', { places: places.map((p) => t(p)).join(t(', ')) })) : null);

// Seats left, with a meter.
const seatsLeft = (remaining, capacity) => [
  h('div', { class: 'row' }, h('strong', null, t('เหลือ {n} สิทธิ์', { n: fmtNum(remaining) })), h('span', { class: 'muted small' }, t('จาก {n}', { n: fmtNum(capacity) }))),
  h('div', { class: 'meter' }, h('span', { style: `width:${capacity ? Math.min(100, ((capacity - remaining) / capacity) * 100) : 0}%` })),
];

const branchName = (c, st) => c.branches?.find((b) => b.id === st.branch)?.name;

// The chosen branch ran out while others still have seats: back to the
// coupon, with the seats as they are now, to choose another.
function branchFull(c, name) {
  state.branch = '';
  state.branchNote = { campaignId: c.id, text: t('สาขา{name}เต็มแล้ว เลือกสาขาอื่นได้', { name: name || t('ที่เลือก') }) };
  campaignView();
}

// Send the coupon's page to friends, who claim their own: in the LINE app as a
// card to the chats they pick, elsewhere as a link. say shows how it went.
async function shareCoupon(c, say) {
  say('');
  try {
    if (inLine() && liff.isApiAvailable('shareTargetPicker')) {
      const sent = await liff.shareTargetPicker([await couponCard(c)]);
      if (sent) say(t('ส่งคูปองให้เพื่อนแล้ว'));
      return;
    }
  } catch {
    // not switched on for this channel, or LINE said no: the link still works
  }
  if (navigator.share) {
    try {
      return await navigator.share({ title: c.title, url: c.shareUrl });
    } catch (x) {
      if (x?.name === 'AbortError') return; // they closed it
    }
  }
  say((await copyText(c.shareUrl)) ? t('คัดลอกลิงก์แล้ว วางส่งให้เพื่อนได้เลย') : t('แชร์ไม่ได้ ลองใหม่อีกครั้ง'));
}

// The layout is LINE's own for messages shared from a MINI App; only the texts,
// the picture and the button's colour are ours to choose:
// https://developers.line.biz/en/docs/line-mini-app/develop/share-messages/
async function couponCard(c) {
  const app = `https://miniapp.line.me/${LIFF_ID}`;
  const src = safeImage(c.imageUrl);
  const picture = smallImage(src) ?? src;
  const box = (contents, more = {}) => ({ type: 'box', layout: 'vertical', contents, spacing: 'none', ...more });
  const text = (s, more) => ({ type: 'text', text: s, ...more });
  const row = (label, value) =>
    box([text(label, { size: 'sm', color: '#555555', wrap: false, flex: 20 }), text(value, { size: 'sm', color: '#111111', wrap: false, flex: 55 })], {
      layout: 'horizontal',
      spacing: 'sm',
      flex: 1,
    });
  const when = c.phase === 'upcoming' ? [t('เปิดให้รับ'), c.opensAt] : [t('รับได้ถึง'), c.closesAt];
  const rows = [c.shopName ? row(t('ร้าน'), c.shopName) : null, row(when[0], fmtDate(when[1]))].filter(Boolean);
  return {
    type: 'flex',
    altText: c.title,
    contents: {
      type: 'bubble',
      ...(picture && { hero: { type: 'image', url: picture, size: 'full', aspectRatio: await ratioOf(picture), aspectMode: 'cover' } }),
      body: box(
        [
          box([text(c.title, { size: 'lg', color: '#000000', weight: 'bold', wrap: true, maxLines: 2 })]),
          box(rows, { spacing: 'sm', margin: 'lg', flex: 1 }),
          box(
            [
              {
                type: 'button',
                action: { type: 'uri', label: t('ดูคูปอง'), uri: `${app}?c=${encodeURIComponent(c.id)}` },
                style: 'primary',
                height: 'md',
                color: '#e11d48',
              },
            ],
            { spacing: 'xs', margin: 'lg' },
          ),
        ],
        { spacing: 'md' },
      ),
      footer: {
        type: 'box',
        layout: 'vertical',
        contents: [
          { type: 'separator', color: '#f0f0f0' },
          box(
            [
              { type: 'image', url: new URL('/icon.png', c.shareUrl).href, flex: 1, gravity: 'center' },
              text('SLUXPOP', { flex: 19, size: 'xs', color: '#999999', weight: 'bold', gravity: 'center', wrap: false }),
              {
                type: 'image',
                url: 'https://vos.line-scdn.net/service-notifier/footer_go_btn.png',
                flex: 1,
                gravity: 'center',
                size: 'xxs',
                action: { type: 'uri', label: 'SLUXPOP', uri: app },
              },
            ],
            { layout: 'horizontal', flex: 1, spacing: 'md', margin: 'md' },
          ),
        ],
      },
    },
  };
}

// The picture's own shape, so the card cuts nothing off it, up to a square:
// a taller one would make the card longer than the screen.
async function ratioOf(src) {
  const img = new Image();
  img.src = src;
  await Promise.race([img.decode().catch(() => {}), new Promise((ok) => setTimeout(ok, 1500))]);
  const { naturalWidth: w, naturalHeight: h } = img;
  return w > h && h ? `${w}:${h}` : '1:1';
}

async function campaignView() {
  state.again = campaignView; // also from the queue and the result: it leads back to them
  state.next = null;
  const alive = render(topbar(campaignBack()), spinner(), bottomNav(null));
  let c;
  try {
    c = await api(`/campaigns/${encodeURIComponent(state.campaignId)}?from=${state.source}`);
  } catch (x) {
    return alive() && (x.code === 'not_found' ? goneView(x) : errorView(x));
  }
  if (!alive()) return;
  state.clockOffset = Date.parse(c.now) - Date.now();
  if (c.shopPrivate && state.source === 'link') state.door ??= { c: c.id };

  // branch_full is not a result: they may still choose another branch.
  if (c.me?.status && c.me.status !== 'branch_full') return resultView(c, c.me);

  const img = safeImage(c.imageUrl);
  const btn = h('button', { class: 'btn big', type: 'button', disabled: true });
  const err = h('p', { class: 'err', role: 'alert' });
  const countdown = h('div', { class: 'countdown' });

  const pills = {
    upcoming: h('span', { class: 'pill warn' }, t('เร็วๆ นี้')),
    open: h('span', { class: 'pill' }, t('เปิดรับสิทธิ์')),
    full: h('span', { class: 'pill off' }, t('เต็มแล้ว')),
    closed: h('span', { class: 'pill off' }, t('ปิดแล้ว')),
  };
  btn.textContent = {
    upcoming: t('ยังไม่เปิดรับสิทธิ์'),
    open: t('รับสิทธิ์'),
  }[c.phase];
  // Nothing to claim here any more, as a friend's link may well find it: on to those there are.
  const over = c.phase === 'full' || c.phase === 'closed';
  const said = h('p', { class: 'muted small said', role: 'status' });
  const share = h(
    'button',
    { class: 'share-btn', type: 'button', onclick: () => shareCoupon(c, (s) => (said.textContent = s)) },
    icon('share'),
    t('แชร์'),
  );
  // Every coupon is paused: what has not ended yet says so.
  const paused = c.paused && (c.phase === 'open' || c.phase === 'upcoming');

  // Seats per branch: choose one first; only that branch's seats are shown.
  let branch = null;
  let opened = c.phase === 'open';
  const seats = h('div', { class: 'stack seats' });
  const ready = () => {
    btn.disabled = paused || !opened;
    if (paused) btn.textContent = t('หยุดรับชั่วคราว');
    else if (opened) btn.textContent = c.byBranch && !branch ? t('เลือกสาขาเพื่อรับสิทธิ์') : t('รับสิทธิ์');
  };
  const choose = (b) => {
    branch = b;
    state.branch = b.id;
    seats.replaceChildren(...seatsLeft(b.remaining, b.quota));
    err.textContent = '';
    ready();
  };
  let picker = null;
  if (c.byBranch) {
    const free = c.branches.filter((b) => b.remaining > 0);
    const first = free.find((b) => b.id === state.branch) ?? (c.branches.length === 1 ? free[0] : null);
    picker = h(
      'fieldset',
      { class: 'branches' },
      h('legend', null, t('เลือกสาขาที่จะใช้คูปอง')),
      c.branches.map((b) => {
        const radio = h('input', { type: 'radio', name: 'branch', value: b.id, disabled: b.remaining <= 0, onchange: () => choose(b) });
        radio.checked = b === first;
        return h(
          'label',
          { class: b.remaining > 0 ? 'branch' : 'branch off' },
          radio,
          h('span', { class: 'where' }, h('strong', null, t('สาขา{name}', { name: b.name })), b.place !== b.name ? h('span', { class: 'muted small' }, b.place) : null),
          h('span', { class: 'left' }, b.remaining > 0 ? t('เหลือ {n}', { n: fmtNum(b.remaining) }) : t('เต็มแล้ว')),
        );
      }),
      h('p', { class: 'muted small' }, t('คูปองใช้ได้เฉพาะสาขาที่เลือก เปลี่ยนสาขาภายหลังไม่ได้')),
    );
    if (first) choose(first);
  } else seats.append(...seatsLeft(c.remaining, c.capacity));
  ready();
  const note = state.branchNote?.campaignId === c.id && c.phase === 'open' ? h('p', { class: 'notice', role: 'status' }, state.branchNote.text) : null;
  state.branchNote = null;

  btn.onclick = async () => {
    err.textContent = '';
    const picked = branch;
    if (c.byBranch && !picked) {
      // The button is always in reach, the branches may be scrolled away.
      picker.scrollIntoView({ block: 'center' });
      picker.querySelector('input:enabled')?.focus({ preventScroll: true });
      return;
    }
    if (!state.user) return signIn(); // and back here
    agreeTime(c, () => claim(picked));
  };
  const claim = async (picked) => {
    busy(btn, true, t('กำลังรับสิทธิ์…'));
    try {
      const st = await withHuman(() => api(`/campaigns/${encodeURIComponent(c.id)}/claim?from=${state.source}${picked ? `&branch=${encodeURIComponent(picked.id)}` : ''}${state.linkCode ? `&link=${state.linkCode}` : ''}`, { method: 'POST' }));
      if (st.status === 'branch_full') return branchFull(c, picked?.name);
      if (picked) st.branch ||= picked.id;
      claimedFromSearch(c, st);
      resultView(c, st, true);
    } catch (x) {
      if (x.code === 'phone_required') return signIn();
      busy(btn, false);
      err.textContent = x.message;
    }
  };

  const opensAt = Date.parse(c.opensAt);
  const opening =
    c.phase === 'upcoming'
      ? h('div', { class: 'stack' }, h('p', { class: 'muted', style: 'text-align:center' }, t('เปิดรับสิทธิ์ใน')), countdown)
      : null;
  const tick = () => {
    const ms = opensAt - serverNow();
    if (ms > 0) return void (countdown.textContent = fmtCountdown(ms));
    opening.replaceChildren(h('p', { class: 'muted', style: 'text-align:center' }, t('เปิดรับสิทธิ์แล้ว')));
    opened = true;
    ready();
    timers.forEach((t) => clearTimeout(t));
  };

  render(
    topbar(campaignBack()),
    h('div', { class: over ? 'over' : '' }, framed(img, 'hero', { alt: c.title })),
    h(
      'section',
      { class: 'card stack' },
      // What people look for, in order: seats left, what it is, the rest. The
      // picture has told most of the story; the text comes last.
      h('div', null, paused ? h('span', { class: 'pill warn' }, t('หยุดรับชั่วคราว')) : pills[c.phase]),
      c.byBranch || c.phase === 'closed' ? null : seats,
      opening,
      h(
        'div',
        null,
        h('h1', { style: 'margin:0' }, c.title),
        h(
          'div',
          { class: 'shop-line' },
          c.shopName ? h('button', { class: 'link shop-link', type: 'button', onclick: () => campaignShop(c.id) }, c.shopName, '\u00a0›') : null,
          badgeStrip(badgeKit, c.badges),
        ),
      ),
      c.phase === 'closed' ? h('p', { class: 'muted' }, t('คูปองใบนี้ปิดรับเมื่อ {date}', { date: fmtDate(c.closesAt) })) : null,
      paused ? h('p', { class: 'notice', role: 'status' }, t('หยุดรับคูปองชั่วคราว กรุณาลองใหม่ภายหลัง คูปองที่รับไว้แล้วยังใช้ได้ตามปกติ')) : null,
      note,
      c.phase === 'closed' ? null : picker,
      c.byBranch && c.phase !== 'closed' ? seats : null,
      c.byBranch ? null : usableIn(c.branches?.length ? c.branches.map((b) => t('สาขา{name}', { name: b.name })) : c.provinces),
      c.phase === 'closed' ? null : h('p', { class: 'muted small' }, `${t('เปิด {date}', { date: fmtDate(c.opensAt) })} · ${t('ปิด {date}', { date: fmtDate(c.closesAt) })}`),
      c.useMinutes ? h('p', { class: 'use-within' }, icon('alert'), t('กดรับแล้วต้องใช้ภายใน {time}', { time: fmtWithin(c.useMinutes) })) : null,
      c.timerMinutes ? h('p', { class: 'muted small' }, timerRule(c)) : null,
      textTabs(c.description, c.conditions, 'muted'),
    ),
    over ? null : h('p', { class: 'muted small', style: 'text-align:center' }, t('ระบบจัดลำดับตามเวลาที่กด 1 บัญชี LINE รับได้ 1 สิทธิ์')),
    bottomNav(
      null,
      over
        ? h('div', { class: 'claim-bar' }, h('button', { class: 'btn big', type: 'button', onclick: () => homeView() }, t('ดูคูปองที่ยังรับได้')))
        : h('div', { class: 'claim-bar' }, err, said, h('div', { class: 'row' }, share, btn)),
    ),
  );
  if (opening) {
    tick();
    every(1000, tick);
  }
}

// A claim granted for a campaign opened from search results: counted for
// that search (search -> opened -> claimed), once.
function claimedFromSearch(c, st) {
  const f = state.searchFrom;
  if (st.status !== 'granted' || !f || f.campaignId !== c.id) return;
  state.searchFrom = null;
  api('/search/click', { method: 'POST', body: { q: f.q, campaignId: c.id, searchId: f.id, kind: 'claim' } }).catch(() => {});
}

// The answer, straight away. In the queue = a seat (the server lets in only as
// many as there are seats), so "queued" is already a win: the worker puts the
// coupon into the wallet within seconds, watched quietly here.
// fresh: claimed just now, so the time to use it starts here.
function resultView(c, st, fresh = false) {
  if (st.status === 'timeout') return timedOutView(c);
  const pending = st.status === 'queued';
  const granted = pending || st.status === 'granted';
  let done = !pending;
  let onDone = null;
  // Back where they came from, for the next coupon. There is no button that closes
  // the app: people took it for closing this message, and LINE has its own ✕.
  const from = state.fromShop || state.fromList || state.fromSearch || state.fromHome ? campaignBack() : null;
  const others = h('button', { class: 'btn secondary', type: 'button', onclick: from?.fn ?? homeView }, state.fromShop || state.door ? t('กลับไปหน้าร้าน') : t('ดูคูปองอื่น'));
  const ask =
    granted && !state.user.province
      ? h('button', { class: 'btn secondary', type: 'button', onclick: () => provinceSheet(() => ask.remove()) }, t('บอกจังหวัดของคุณ (ไม่บังคับ)'))
      : null;
  const note = h(
    'p',
    null,
    pending ? t('คูปองกำลังเข้ากระเป๋า ภายในไม่กี่นาที ไปดูคูปองอื่นต่อได้เลย') : t('เปิดใช้ตอนนี้ได้เลย หรือเปิดทีหลังได้ที่ "สิทธิ์ของฉัน"'),
  );
  // Straight to this coupon and its code, not to all of them; looking at it
  // uses nothing and starts no time. Tapped before the coupon is in: wait here.
  const openIt = () => couponAgain({ campaignId: c.id });
  const show = h('button', { class: 'btn', type: 'button' }, t('เปิดคูปอง'));
  show.onclick = () => {
    if (done) return openIt();
    busy(show, true, t('กำลังโหลด…'));
    onDone = openIt;
  };
  const said = h('p', { class: 'muted small said', role: 'status' });
  const invite =
    granted && c.phase === 'open'
      ? h('button', { class: 'btn secondary', type: 'button', onclick: () => shareCoupon(c, (s) => (said.textContent = s)) }, icon('share'), t('ชวนเพื่อน'))
      : null;
  const until = fresh && c.useMinutes ? Math.min(Date.now() + (state.clockOffset || 0) + c.useMinutes * 60e3, Date.parse(c.closesAt)) : 0;
  const within = !c.useMinutes ? null : until ? t('ต้องใช้ก่อน {date}', { date: fmtDate(until) }) : t('ต้องใช้ภายใน {time} หลังกดรับ', { time: fmtWithin(c.useMinutes) });
  const where = branchName(c, st) ? t('ใช้ได้ที่ {places}', { places: t('สาขา{name}', { name: branchName(c, st) }) }) : '';
  const alive = render(
    topbar(from),
    granted
      ? h(
          'div',
          { class: 'won' },
          h('div', { class: 'won-top', role: 'status' }, mascot('cheer'), h('h1', null, t('ยินดีด้วย! ได้คูปองแล้ว')), note),
          h(
            'div',
            { class: 'won-ticket' },
            h(
              'div',
              { class: 'won-what' },
              pic(c.imageUrl, { small: true, decoding: 'async' }),
              h('div', null, h('p', { class: 'won-title' }, c.title), c.shopName ? h('p', { class: 'muted' }, c.shopName) : null, where ? h('p', { class: 'muted' }, where) : null),
            ),
            within ? h('p', { class: 'won-time' }, icon('alert'), h('span', null, within)) : null,
          ),
          h('div', { class: 'won-next' }, show, h('div', { class: 'row' }, others, invite), said, ask),
        )
      : h(
          'div',
          { class: 'center' },
          h(
            'div',
            { class: 'card stack result' },
            h('div', { class: 'icon no' }, icon('cross')),
            h('h1', null, st.status === 'full' ? t('สิทธิ์เต็มแล้ว') : t('ไม่สามารถรับสิทธิ์ได้')),
            h('p', { class: 'result-title' }, c.title),
            h('p', { class: 'muted small' }, t('ขออภัย สิทธิ์ถูกรับครบตามจำนวนแล้ว ลองดูคูปองอื่นที่ยังรับได้')),
            h('button', { class: 'btn', type: 'button', onclick: () => homeView() }, t('ดูคูปองอื่น')),
          ),
        ),
  );
  if (!pending) return;
  const poll = async () => {
    try {
      const s = await api(`/campaigns/${encodeURIComponent(c.id)}/status`);
      if (!alive()) return;
      if (s.status === 'granted') {
        done = true;
        claimedFromSearch(c, s);
        note.textContent = t('เปิดใช้ตอนนี้ได้เลย หรือเปิดทีหลังได้ที่ "สิทธิ์ของฉัน"');
        return onDone?.();
      }
      if (s.status && s.status !== 'queued') return resultView(c, s); // cannot happen while seats match the queue
    } catch {
      // keep watching through brief network trouble
    }
    if (alive()) later(1500 + Math.random() * 1000, poll);
  };
  later(1000, poll);
}

// Claimed before, and not used in time: the seat went back to the coupon.
function timedOutView(c) {
  render(
    topbar(state.fromShop || state.fromList || state.fromSearch || state.fromHome ? campaignBack() : null),
    h(
      'div',
      { class: 'center' },
      h(
        'div',
        { class: 'card stack result' },
        lateStamp(t('หมดเวลา')),
        h('h1', null, t('หมดเวลาใช้สิทธิ์')),
        h('p', { class: 'result-title' }, c.title),
        h('p', { class: 'muted small' }, t('คุณเคยรับคูปองนี้แล้วแต่ไม่ได้ใช้ในเวลาที่กำหนด จึงรับซ้ำไม่ได้')),
        h('button', { class: 'btn', type: 'button', onclick: () => homeView() }, t('ดูคูปองอื่น')),
      ),
    ),
  );
}
const lateStamp = (text) => h('div', { class: 'stamp-row' }, mascot('late'), h('div', { class: 'stamp late' }, h('span', null, text)));

// A coupon with a time that starts at "ใช้คูปองนี้" (set per coupon in the
// console). Until then its code is not here; when the time ends it is used by
// itself (autoUsedAt) or has run out (expiresAt).
const notStarted = (it) => it.state === 'ready' && it.timerMinutes > 0 && !it.startedAt;
const endOf = (it) => it.autoUsedAt || it.expiresAt;
const timerRule = (x) =>
  x.timerEnd === 'used'
    ? t('กดใช้แล้วมีเวลา {time} หมดเวลาแล้วนับเป็นใช้แล้ว', { time: fmtWithin(x.timerMinutes) })
    : t('กดใช้แล้วมีเวลา {time} หมดเวลาแล้วคูปองใช้ไม่ได้', { time: fmtWithin(x.timerMinutes) });

const pillOf = (it) => (it.timedOut ? h('span', { class: 'pill off' }, t('หมดเวลา')) : couponPill[it.state]());
const couponPill = {
  ready: () => h('span', { class: 'pill' }, t('พร้อมใช้')),
  used: () => h('span', { class: 'pill off' }, t('ใช้แล้ว')),
  expired: () => h('span', { class: 'pill off' }, t('หมดอายุ')),
};

async function walletView() {
  state.again = walletView;
  const alive = render(topbar(campaignLink()), spinner(), bottomNav('wallet'));
  let items;
  try {
    items = await api('/me/claims');
  } catch (x) {
    return alive() && errorView(x);
  }
  if (!alive()) return;

  // Usable coupons first, then used, then expired (newest first within each).
  const order = { ready: 0, used: 1, expired: 2 };
  items.sort((a, b) => order[a.state] - order[b.state]);

  const list = items.length
    ? items.map((it) => {
        const img = safeImage(it.imageUrl);
        const sub =
          it.state === 'used'
            ? t('ใช้เมื่อ {date}', { date: fmtDate(it.redeemedAt) })
            : it.state === 'expired'
              ? it.timedOut
                ? t('หมดเวลาเมื่อ {date}', { date: fmtDate(it.expiresAt) })
                : t('หมดอายุ {date}', { date: fmtDate(it.expiresAt) })
              : t('ใช้ได้ถึง {date}', { date: fmtDate(endOf(it)) });
        return h(
          'button',
          { class: `ticket ${it.state}`, type: 'button', onclick: () => couponView(it) },
          pic(img, { small: true }),
          h(
            'div',
            { class: 'body' },
            h('div', { class: 'title' }, it.title),
            h('div', { class: 'muted small' }, it.shopName),
            h('div', { class: 'muted small' }, sub),
          ),
          pillOf(it),
        );
      })
    : [
        h(
          'div',
          { class: 'empty' },
          mascot('chase'),
          h('p', null, t('ยังไม่มีสิทธิ์')),
          h('p', { class: 'small' }, t('สิทธิ์ที่รับได้จะแสดงที่นี่')),
          h('button', { class: 'btn secondary', type: 'button', onclick: homeView }, t('ดูคูปองทั้งหมด')),
        ),
      ];

  render(topbar(campaignLink()), h('h1', null, t('สิทธิ์ของฉัน')), ...list, bottomNav('wallet'));
}

function fmtAgo(iso) {
  const min = Math.floor((Date.now() - Date.parse(iso)) / 60000);
  if (min < 1) return t('เมื่อสักครู่');
  if (min < 60) return t('{n} นาทีที่แล้ว', { n: min });
  if (min < 1440) return t('{n} ชั่วโมงที่แล้ว', { n: Math.floor(min / 60) });
  return t('{n} วันที่แล้ว', { n: Math.floor(min / 1440) });
}
const fmtClock = () =>
  new Intl.DateTimeFormat(locale(), { hour: '2-digit', minute: '2-digit', second: '2-digit' }).format(new Date());

// ---------------------------------------------------------------------------
// Coupon code: QR, barcode (Code 128) and text the customer can copy. All
// drawn as SVG through the DOM, bundled locally (the CSP allows no CDN).

const SVG = 'http://www.w3.org/2000/svg';

function qrSvg(text) {
  const qr = qrcode(0, 'M');
  qr.addData(text);
  qr.make();
  const n = qr.getModuleCount();
  const pad = 4; // quiet zone required by scanners
  let d = '';
  for (let r = 0; r < n; r++) {
    for (let c = 0; c < n; c++) if (qr.isDark(r, c)) d += `M${c + pad} ${r + pad}h1v1h-1z`;
  }
  const svg = document.createElementNS(SVG, 'svg');
  svg.setAttribute('viewBox', `0 0 ${n + pad * 2} ${n + pad * 2}`);
  svg.setAttribute('shape-rendering', 'crispEdges');
  svg.setAttribute('role', 'img');
  svg.setAttribute('aria-label', `QR code ${text}`);
  const path = document.createElementNS(SVG, 'path');
  path.setAttribute('d', d);
  svg.append(path);
  return svg;
}

function barcodeSvg(text) {
  const svg = document.createElementNS(SVG, 'svg');
  JsBarcode(svg, text, { format: 'CODE128', width: 2, height: 80, margin: 12, displayValue: false, background: '#fff' });
  svg.setAttribute('role', 'img');
  svg.setAttribute('aria-label', `Barcode ${text}`);
  svg.removeAttribute('width'); // scale with CSS
  svg.removeAttribute('height');
  return svg;
}

async function copyText(text) {
  try {
    await navigator.clipboard.writeText(text);
    return true;
  } catch {
    // Older in-app browsers: copy through a selected, off-screen textarea.
    const ta = h('textarea', { readOnly: true, style: 'position:fixed;top:-100px;opacity:0' }, text);
    document.body.append(ta);
    ta.select();
    let ok = false;
    try {
      ok = document.execCommand('copy');
    } catch {}
    ta.remove();
    return ok;
  }
}

// "ABCDE FGHJK": easier to read aloud or type; copy and codes use the plain
// value. Only our own random codes without a prefix: a shop's imported or
// shared code is shown exactly as the shop wrote it.
const groupCode = (c, mode) => (mode === 'random' && /^[A-Z0-9]{8,}$/.test(c) ? c.replace(/(.{5})(?=.)/g, '$1 ') : c);

let codeMode = 'qr'; // remembered while the app is open

// display: all | qr | barcode | text (set per campaign by the shop).
function codeCard(code, display = 'all', source = 'random') {
  const visual = h('div', { class: 'code-visual' });
  const tabs = h('div', { class: 'seg', role: 'tablist' });
  const kinds = display === 'all' ? ['qr', 'barcode'] : display === 'text' ? [] : [display];
  const show = (mode) => {
    if (kinds.length > 1) codeMode = mode;
    visual.className = `code-visual ${mode}`;
    visual.replaceChildren(mode === 'qr' ? qrSvg(code) : barcodeSvg(code));
    for (const b of tabs.children) b.setAttribute('aria-selected', String(b.dataset.mode === mode));
  };
  for (const [mode, label] of [['qr', 'QR Code'], ['barcode', 'Barcode']].filter(([m]) => kinds.length > 1 && kinds.includes(m))) {
    const b = h('button', { type: 'button', role: 'tab', onclick: () => show(mode) }, label);
    b.dataset.mode = mode;
    tabs.append(b);
  }

  const copied = h('span', { class: 'copied', 'aria-live': 'polite' });
  const copy = h('button', { class: 'btn secondary copy', type: 'button' }, t('คัดลอก'));
  copy.onclick = async () => {
    const ok = await copyText(code);
    copied.textContent = ok ? t('คัดลอกแล้ว') : t('คัดลอกไม่ได้ กดค้างที่รหัสเพื่อคัดลอก');
    later(2000, () => (copied.textContent = ''));
  };

  if (kinds.length) show(kinds.includes(codeMode) ? codeMode : kinds[0]);
  return h(
    'section',
    { class: 'card stack code-card' },
    kinds.length > 1 ? tabs : null,
    kinds.length ? visual : null,
    h('div', { class: 'muted small' }, t('รหัสคูปอง')),
    h('div', { class: 'code-row' }, h('span', { class: 'code-text' }, groupCode(code, source)), copy),
    copied,
  );
}

// The customer's coupon as it is now; the wallet when it is not there.
async function couponAgain(it) {
  state.again = () => couponAgain(it);
  const alive = render(topbar(null), spinner());
  try {
    const now = (await api('/me/claims')).find((x) => x.campaignId === it.campaignId);
    if (alive()) now ? couponView(now) : walletView();
  } catch (x) {
    if (alive()) errorView(x);
  }
}

// The coupon's name, and in Thai for the staff when it is a translation.
const couponTitle = (it, style) => [
  h('h1', { style }, it.title),
  it.titleThai ? h('p', { class: 'muted small', lang: 'th' }, it.titleThai) : null,
];

// One coupon. Ready: staff confirm with the shop's code. Used: a stamp with
// the time it was used and a running clock, so staff can tell it from a screenshot.
async function couponView(it) {
  state.again = () => couponAgain(it);
  const left = () => Date.parse(endOf(it)) - Date.now() - (state.clockOffset || 0);
  if (it.state === 'ready' && (it.limited || it.autoUsedAt) && left() <= 0)
    Object.assign(it, it.autoUsedAt ? { state: 'used', redeemedAt: it.autoUsedAt } : { state: 'expired', timedOut: true });
  const img = safeImage(it.imageUrl);
  const claimed = h('p', { class: 'muted small' }, t('รับเมื่อ {date}', { date: fmtDate(it.claimedAt) }));
  // The picture stays 1:1 beside the name, small enough that the code, or the
  // stamp, is on the first screen. The same in every state.
  const brief = h(
    'section',
    { class: 'card coupon-brief' },
    framed(img, 'square', { small: true }),
    h('div', null, couponTitle(it, 'margin:0'), h('p', { class: 'muted' }, it.shopName)),
  );
  const details = h(
    'section',
    { class: 'card stack' },
    h('h2', null, t('รายละเอียด')),
    usableIn(it.places),
    claimed,
  );
  const back = { label: t('‹ สิทธิ์ของฉัน'), fn: walletView };

  // Used, timed out, expired: one layout, a stamp with when, how long ago and
  // a line under it.
  if (it.state !== 'ready') {
    const used = it.state === 'used';
    const at = used ? it.redeemedAt : it.expiresAt;
    const date = { date: fmtDate(at) };
    const ago = h('p', { class: 'muted' });
    const clock = used ? h('p', { class: 'clock' }) : null;
    const tick = () => {
      ago.textContent = fmtAgo(at);
      if (clock) clock.textContent = t('เวลาขณะนี้ {time}', { time: fmtClock() });
    };
    const alive = render(
      topbar(back),
      brief,
      h(
        'section',
        { class: 'card stack', style: 'text-align:center' },
        used ? h('div', { class: 'stamp-row' }, mascot('used'), h('div', { class: 'stamp' }, h('span', null, t('ใช้แล้ว')))) : lateStamp(it.timedOut ? t('หมดเวลา') : t('หมดอายุ')),
        used && lang() !== 'th' ? h('p', { lang: 'th' }, h('strong', null, STAFF.used)) : null,
        h('p', null, h('strong', null, used ? t('ใช้เมื่อ {date}', date) : it.timedOut ? t('หมดเวลาเมื่อ {date}', date) : t('สิทธิ์นี้หมดอายุเมื่อ {date}', date))),
        ago,
        clock,
        it.timedOut ? h('p', { class: 'muted small' }, t('ไม่ได้ใช้คูปองในเวลาที่กำหนด สิทธิ์นี้ใช้ไม่ได้แล้ว')) : null,
        used && it.code ? h('p', { class: 'muted small' }, t('รหัสคูปอง {code}', { code: groupCode(it.code, it.codeMode) })) : null,
      ),
      details,
      used && state.door ? bottomNav(null) : null,
    );
    tick();
    every(1000, tick);
    // What comes after is extra: without it the coupon's page is still whole.
    if (used)
      api(`/shop-page?c=${encodeURIComponent(it.campaignId)}`)
        .then((r) => alive() && details.after(...afterUse(shopKit(() => shopPage(state.door ?? { c: it.campaignId }, state.door ? null : back)), r, (c) => openOther(c, { c: it.campaignId }))))
        .catch(() => {});
    return;
  }

  // At the shop the code comes first, on the first screen; the text to read
  // is under it. Website and app coupons: a button there, and the customer
  // stamps it used themselves.
  const online = it.useMode !== 'qr' && !!it.useUrl;
  const waiting = notStarted(it);
  const open = waiting
    ? h('button', { class: 'btn big', type: 'button', onclick: () => startView(it) }, t('ใช้คูปองนี้'))
    : online
    ? [h('button', { class: 'btn big', type: 'button', onclick: () => openUse(it) }, useLabel(it)), selfUsedButton(it)]
    : it.noCode
      ? h('button', { class: 'btn big', type: 'button', onclick: () => useNowView(it) }, t('ใช้คูปองนี้'))
      : h('button', { class: 'btn big', type: 'button', onclick: () => staffView(it) }, t('ให้พนักงานกดยืนยันการใช้สิทธิ์'));
  // Online, the code is typed or pasted, never scanned: text only, and the
  // buttons straight under it.
  const card = it.code ? codeCard(it.code, online ? 'text' : it.codeDisplay, it.codeMode) : h('section', { class: 'card stack code-card' });
  card.prepend(h('div', { class: 'ready' }, couponPill.ready(), h('strong', null, t('ใช้ได้ถึง {date}', { date: fmtDate(endOf(it)) }))));
  if (waiting) card.append(h('p', { class: 'muted' }, timerRule(it)));
  // To be used within a time: it runs on the page, and at zero the coupon is out.
  const clock = it.limited || it.autoUsedAt ? h('strong', { class: 'use-left' }) : null;
  if (clock) card.prepend(h('p', { class: 'use-within' }, icon('alert'), t('เหลือเวลาใช้'), clock));
  if (it.autoUsedAt) card.append(h('p', { class: 'muted small' }, t('หมดเวลาแล้ว คูปองจะนับเป็นใช้แล้ว')));
  const alive = waiting
    ? render(topbar(back), brief, card, open, details)
    : online
    ? render(
        topbar(back),
        brief,
        card,
        h('p', { class: 'notice' }, t('ใช้รหัสนี้ที่เว็บไซต์หรือแอปของร้าน ใช้เสร็จแล้วกด “ฉันใช้แล้ว”')),
        ...open,
        details,
      )
    : render(
        topbar(back),
        brief,
        card,
        details,
        h('p', { class: 'notice' }, it.noCode ? t('แสดงหน้านี้ที่ร้าน แล้วกด “ใช้คูปองนี้” ตอนชำระเงิน') : t('แสดงหน้านี้ที่ร้าน ให้พนักงานสแกนหรือกรอกรหัส แล้วให้พนักงานเป็นคนกดยืนยัน')),
        open,
      );
  if (clock) {
    const tick = () => {
      const ms = left();
      if (ms <= 0) return void couponView(it);
      clock.textContent = fmtCountdown(ms);
      clock.classList.toggle('soon', ms < 10 * 60e3);
    };
    tick();
    every(1000, tick);
  }
  // Not in the list of coupons (it can be long). Kept for coming back here;
  // without it the coupon still works.
  if (it.description == null) {
    try {
      const d = await api(`/me/claims/${encodeURIComponent(it.campaignId)}/details`);
      it.description = d.description;
      it.conditions = d.conditions ?? '';
    } catch {
      return;
    }
  }
  const text = textTabs(it.description, it.conditions, 'muted', true, false);
  if (alive() && text) details.append(text);
}

// What the coupon's button does: at the shop (QR), on the shop's website, or
// in its app. Set per coupon in the console.
const useLabel = (it) =>
  it.useMode === 'link' && it.useUrl ? t('เปิดเว็บไซต์ร้าน') : it.useMode === 'app' && it.useUrl ? t('เปิดแอปของร้าน') : t('แสดงที่ร้าน');

// Opens the shop's website or app. The code is copied first, to paste there.
// An app link is an https Universal Link / App Link: LINE opens the app with
// external: true (LINE 15.20+), else the page in the browser.
function openUse(it) {
  if (it.code) copyText(it.code);
  if (inLine()) liff.openWindow({ url: it.useUrl, external: it.useMode === 'app' });
  else window.open(it.useUrl, '_blank', 'noopener');
}

// The coupon's button in the wallet: its page, and the shop's website or app.
function useCoupon(it) {
  if (notStarted(it)) return startView(it);
  couponView(it);
  if (it.useMode !== 'qr' && it.useUrl) openUse(it);
}

// "ฉันใช้แล้ว": tapped twice (the second to confirm), since it cannot be undone.
function selfUsedButton(it) {
  const b = h('button', { class: 'btn secondary', type: 'button' }, t('ฉันใช้แล้ว'));
  const err = h('p', { class: 'err', 'aria-live': 'polite' });
  let armed = false;
  b.onclick = async () => {
    if (!armed) {
      armed = true;
      b.textContent = t('แตะอีกครั้งเพื่อยืนยันว่าใช้แล้ว');
      later(4000, () => {
        armed = false;
        b.textContent = t('ฉันใช้แล้ว');
      });
      return;
    }
    b.disabled = true;
    try {
      couponView(await api(`/me/claims/${encodeURIComponent(it.campaignId)}/used`, { method: 'POST' }));
    } catch (x) {
      b.disabled = false;
      err.textContent = x.thai ?? x.message;
    }
  };
  return h('div', { class: 'stack' }, b, err);
}

// "ใช้คูปองนี้" on a coupon with a time: says what happens, then starts it.
function startView(it) {
  state.again = () => couponAgain(it);
  const err = h('p', { class: 'err', 'aria-live': 'polite' });
  const go = h('button', { class: 'btn big', type: 'button' }, t('เริ่มใช้คูปอง'));
  go.onclick = async () => {
    err.textContent = '';
    busy(go, true, t('กำลังยืนยัน…'));
    try {
      couponView(await api(`/me/claims/${encodeURIComponent(it.campaignId)}/start`, { method: 'POST' }));
    } catch (x) {
      busy(go, false);
      err.textContent = x.message;
    }
  };
  render(
    topbar({ label: t('‹ กลับไปที่คูปอง'), fn: () => couponView(it) }),
    h(
      'section',
      { class: 'card stack' },
      h('h2', null, t('ใช้คูปองนี้ตอนนี้?')),
      h('div', { class: 'staff-coupon' }, h('strong', null, it.title), h('span', { class: 'muted small' }, it.shopName), usableIn(it.places)),
      h('p', { class: 'notice' }, timerRule(it)),
      h('p', { class: 'muted small' }, t('กดเมื่อพร้อมใช้ เวลาเริ่มนับทันทีและหยุดไม่ได้ แม้ปิดหน้านี้')),
      err,
      go,
      h('button', { class: 'btn secondary', type: 'button', onclick: () => couponView(it) }, t('ยังไม่ใช้')),
    ),
  );
}

// A shop that set no confirm code: one tap at the counter uses the coupon.
function useNowView(it) {
  state.again = () => couponAgain(it);
  const err = h('p', { class: 'err', 'aria-live': 'polite' });
  const go = h('button', { class: 'btn big', type: 'button' }, t('ยืนยันใช้คูปอง'));
  go.onclick = async () => {
    err.textContent = '';
    busy(go, true, t('กำลังยืนยัน…'));
    try {
      couponView(await api(`/me/claims/${encodeURIComponent(it.campaignId)}/redeem`, { method: 'POST', body: { code: '' } }));
    } catch (x) {
      busy(go, false);
      err.textContent = x.message;
    }
  };
  render(
    topbar({ label: t('‹ กลับไปที่คูปอง'), fn: () => couponView(it) }),
    h(
      'section',
      { class: 'card stack' },
      h('h2', null, t('ใช้คูปองนี้ตอนนี้?')),
      h('div', { class: 'staff-coupon' }, h('strong', null, it.title), h('span', { class: 'muted small' }, it.shopName), usableIn(it.places)),
      h('p', { class: 'muted small' }, t('กดเมื่ออยู่ที่ร้าน คูปองจะถูกใช้ทันทีและย้อนกลับไม่ได้')),
      err,
      go,
      h('button', { class: 'btn secondary', type: 'button', onclick: () => couponView(it) }, t('ยังไม่ใช้')),
    ),
  );
}

// Staff confirm on its own screen: one code, which also says where (the server
// knows whose it is). Only that form, at the top, so
// the keyboard never covers it and nothing has to scroll. Staff use it, so it
// is in Thai whatever language the customer reads.
const STAFF = { used: 'ใช้แล้ว' };
function staffView(it) {
  state.again = () => couponAgain(it);
  const input = h('input', {
    type: 'text',
    class: 'redeem',
    autocomplete: 'off',
    autocapitalize: 'off',
    autocorrect: 'off',
    maxLength: 32,
    placeholder: 'รหัสยืนยัน',
  });
  input.spellcheck = false; // h() skips false values
  const err = h('p', { class: 'err' });
  const confirm = h('button', { class: 'btn', type: 'submit' }, 'ยืนยันใช้สิทธิ์');
  const form = h(
    'form',
    { class: 'card stack staff', novalidate: true },
    lang() === 'th' ? null : h('p', { class: 'notice', lang: lang() }, t('ยื่นโทรศัพท์ให้พนักงานกรอกรหัสยืนยัน')),
    h('h2', null, 'สำหรับพนักงาน'),
    h(
      'div',
      { class: 'staff-coupon' },
      h('strong', null, it.titleThai || it.title),
      h('span', { class: 'muted small' }, it.shopThai || it.shopName),
      usableIn(it.places),
      it.code ? h('span', { class: 'muted small' }, `รหัสคูปอง ${groupCode(it.code, it.codeMode)}`) : null,
    ),
    it.scan ? scanBox(it) : null,
    it.scan ? h('p', { class: 'or-line' }, 'หรือกรอกรหัสยืนยัน') : null,
    h('p', { class: 'muted small' }, 'กรอกรหัสยืนยันของสาขาหรือของร้าน เมื่อยืนยันแล้วสิทธิ์จะถูกใช้ทันทีและย้อนกลับไม่ได้'),
    input,
    err,
    confirm,
  );
  form.onsubmit = async (e) => {
    e.preventDefault();
    if (!input.value.trim()) return;
    err.textContent = '';
    busy(confirm, true, 'กำลังยืนยัน…');
    try {
      const done = await api(`/me/claims/${encodeURIComponent(it.campaignId)}/redeem`, {
        method: 'POST',
        body: { code: input.value },
      });
      couponView(done);
    } catch (x) {
      busy(confirm, false);
      err.textContent = x.thai ?? x.message;
      input.select();
    }
  };

  const alive = render(topbar({ label: t('‹ กลับไปที่คูปอง'), fn: () => couponView(it) }), form);
  if (it.scan) startScanCode(it, alive);
  else input.focus(); // still inside the tap, so the keyboard opens on iOS too
}

// A QR for staff to scan in the shop's back office. It changes every 30
// seconds and works once, so a screenshot is no use later. While it is on
// screen the phone asks every few seconds whether it was scanned.
function scanBox(it) {
  return h(
    'div',
    { class: 'scan-box', id: 'scan-box' },
    h('p', { class: 'scan-title' }, 'ให้พนักงานสแกน QR นี้'),
    h('div', { class: 'code-visual qr scan-qr', id: 'scan-qr' }, h('span', { class: 'muted small' }, 'กำลังสร้าง QR…')),
    h('p', { class: 'muted small', id: 'scan-note' }, 'QR เปลี่ยนใหม่ทุก 30 วินาที ใช้ได้ครั้งเดียว'),
  );
}

function startScanCode(it, alive) {
  const path = `/me/claims/${encodeURIComponent(it.campaignId)}/scan-code`;
  const box = () => document.getElementById('scan-qr');
  const note = () => document.getElementById('scan-note');
  const used = () => couponAgain(it); // reload: the coupon shows its "used" stamp
  const fresh = async () => {
    if (!alive()) return;
    try {
      const r = await api(path, { method: 'POST' });
      if (!alive()) return;
      if (r.state === 'used') return used();
      box()?.replaceChildren(qrSvg(r.code));
      later((r.refreshIn || 30) * 1000, fresh);
    } catch (x) {
      if (!alive()) return;
      if (x.code === 'no_scan') return document.getElementById('scan-box')?.remove();
      if (x.code === 'expired') return couponAgain(it);
      const n = note();
      if (n) n.textContent = x.thai ?? x.message;
      later(10000, fresh);
    }
  };
  const poll = async () => {
    if (!alive()) return;
    try {
      const r = await api(path);
      if (alive() && r.state === 'used') return used();
    } catch {
      // the next try will tell
    }
    later(3000, poll);
  };
  fresh();
  later(3000, poll);
}

// ---------------------------------------------------------------------------
// Homepage: banners and shelves of campaigns (after the phone check)

// Reach statistics: each banner / shelf seen is reported once per app open;
// the server counts each person once a day.
const homeSeen = new Set();
const homePending = [];
let homeFlush = null;
function homeSaw(kind, id) {
  const k = `${kind}:${id}`;
  if (homeSeen.has(k)) return;
  homeSeen.add(k);
  homePending.push({ kind, id });
  clearTimeout(homeFlush);
  homeFlush = setTimeout(() => {
    const views = homePending.splice(0, 50);
    if (views.length) api('/home/events', { method: 'POST', body: { views } }).catch(() => {});
  }, 1500);
}
const homeTap = (kind, id) => api('/home/events', { method: 'POST', body: { click: { kind, id } } }).catch(() => {});

// Default shelves (shown before the admin adds any) are not counted.
const isDefaultShelf = (id) => id.startsWith('00000000-0000-0000-0000-');

function watchSeen(el, kind, id) {
  if (isDefaultShelf(id) || !('IntersectionObserver' in window)) return;
  const io = new IntersectionObserver(
    (entries) => {
      if (entries.some((e) => e.isIntersecting)) {
        homeSaw(kind, id);
        io.disconnect();
      }
    },
    { threshold: 0.5 },
  );
  io.observe(el);
}

// list: the list of coupons it was opened from, to go back to.
function openCampaign(id, source, list = null) {
  state.campaignId = id;
  state.source = source;
  state.fromHome = source !== 'search';
  state.fromSearch = source === 'search';
  state.fromList = list;
  state.fromShop = null;
  campaignView();
}

// above: something to keep in reach right over the menu, on every scroll.
function bottomNav(active, above) {
  const item = (key, icon, label, fn) =>
    h(
      'button',
      {
        class: `nav-item${active === key ? ' on' : ''}`,
        type: 'button',
        'aria-current': active === key ? 'page' : null,
        onclick: active === key ? null : fn,
      },
      h('span', { class: 'nav-icon', 'aria-hidden': 'true' }, icon),
      h('span', null, label),
    );
  const wallet = item('wallet', icon('ticket'), t('สิทธิ์ของฉัน'), walletView);
  let nav;
  if (state.door) {
    // Out to every shop, in our own colours; a private shop does not have it.
    const out = state.doorPublic ? item('out', h('img', { src: defaultAvatar, alt: '' }), t('สำรวจร้านอื่น'), leaveShop) : null;
    nav = h('nav', { class: 'bottomnav' }, item('shop', icon('home'), t('ร้านนี้'), () => shopPage(state.door)), wallet, out);
  }
  else {
    const near = item('near', icon('pin'), t('ใกล้ฉัน'), openNear);
    near.classList.add('nav-near');
    near.hidden = !nearShown();
    nav = h('nav', { class: 'bottomnav' }, item('home', icon('home'), t('หน้าแรก'), homeView), item('search', icon('search'), t('ค้นหา'), searchView), near, wallet);
  }
  app.classList.toggle('has-dock', !!above);
  return [h('div', { class: 'nav-space' }), above ? h('div', { class: 'dock' }, above, nav) : nav];
}

function bannerCarousel(banners) {
  const track = h('div', { class: 'banners' });
  const dots = h('div', { class: 'dots', 'aria-hidden': 'true' });
  banners.forEach((b, i) => {
    const img = safeImage(b.imageUrl);
    const go = {
      coupon: () => openCampaign(b.campaignId, 'banner'),
      coupons: () => listView({ banner: b.id, source: 'banner' }),
      series: () => (b.series === NEAR ? openNear() : listView({ series: b.series, source: 'banner' })),
    }[b.target];
    const slide = h(
      go ? 'button' : 'div',
      {
        class: 'banner',
        type: go ? 'button' : null,
        'aria-label': b.title,
        onclick: go
          ? () => {
              homeTap('banner', b.id);
              go();
            }
          : null,
      },
      framed(img, 'wide', { alt: b.title, loading: i === 0 ? 'eager' : 'lazy', decoding: 'async' }),
    );
    track.append(slide);
    watchSeen(slide, 'banner', b.id);
    if (banners.length > 1) dots.append(h('span', { class: i === 0 ? 'on' : null }));
  });
  if (banners.length < 2) return track;

  const current = () => Math.round(track.scrollLeft / Math.max(track.clientWidth, 1));
  track.addEventListener(
    'scroll',
    () => [...dots.children].forEach((d, i) => d.classList.toggle('on', i === current())),
    { passive: true },
  );
  // Turns every 5 s until the person touches it.
  let touched = false;
  track.addEventListener('pointerdown', () => (touched = true), { passive: true });
  every(5000, () => {
    if (touched || document.hidden) return;
    const next = (current() + 1) % banners.length;
    track.scrollTo({ left: next * track.clientWidth, behavior: 'smooth' });
  });
  return h('div', { class: 'stack', style: 'gap:8px' }, track, dots);
}

// What badges.js draws with.
const badgeKit = { h, sheet, fmtNum, fmtMonth, categoryName: (id) => searchCategories.find(([x]) => x && x === id)?.[1] };

// Seats per branch: the total would mislead, so the card gives no number.
// Nor one above 999, which leaves its line to the badge.
const cardSeats = (c) => (c.byBranch ? t('เลือกสาขา') : t('เหลือ {n}', { n: c.remaining > 999 ? '999+' : fmtNum(c.remaining) }));

const shelfTap = (shelf) => !isDefaultShelf(shelf.id) && homeTap('shelf', shelf.id);

// homeCard: rank (1…) only on the most popular shelf, where (place and
// distance) only in "near me".
function homeCard(c, open, rank = 0, where = '') {
  const img = safeImage(c.imageUrl);
  const badge = c.claimed
    ? h('span', { class: 'pill' }, icon('check', 'plain'), ' ', t('รับแล้ว'))
    : {
        upcoming: h('span', { class: 'pill warn' }, t('เร็วๆ นี้')),
        open: h('span', { class: 'pill' }, cardSeats(c)),
        full: h('span', { class: 'pill off' }, t('เต็มแล้ว')),
        closed: h('span', { class: 'pill off' }, t('ปิดแล้ว')),
      }[c.phase];
  const when = c.phase === 'upcoming' ? t('เปิด {date}', { date: fmtDate(c.opensAt) }) : t('ถึง {date}', { date: fmtDate(c.closesAt) });
  return h(
    'button',
    {
      class: 'shelf-card',
      type: 'button',
      onclick: open,
    },
    framed(img, 'square', { small: true, loading: 'lazy', decoding: 'async' }),
    rank ? h('span', { class: `rank${rank <= 3 ? ' top' : ''}` }, `#${rank}`) : null,
    h(
      'div',
      { class: 'body' },
      h('div', { class: 'state' }, badge, badgeOne(badgeKit, c.badges)),
      h('div', { class: 'title' }, c.title),
      h('div', { class: 'muted small one' }, c.shopName),
      c.usedHere ? h('div', { class: 'small used-here' }, t('ใช้แล้ว {n} คนใน 7 วัน', { n: fmtNum(c.usedHere) })) : null,
      where ? h('div', { class: 'small at' }, icon('pin', 'plain'), h('span', null, where)) : null,
      h('div', { class: 'muted small' }, when),
    ),
  );
}

// A campaign: opens the list of its coupons.
const seriesCard = (g, shelf) =>
  h(
    'button',
    {
      class: 'shelf-card series-card',
      type: 'button',
      onclick: () => {
        shelfTap(shelf);
        if (g.near) openNear();
        else listView({ series: g.name, source: 'shelf' });
      },
    },
    framed(g.imageUrl, 'wide', { small: true, loading: 'lazy', decoding: 'async' }),
    h(
      'div',
      { class: 'body' },
      h('div', { class: 'title' }, t(g.title)),
      h('div', { class: 'muted small' }, t('{n} คูปอง', { n: fmtNum(g.coupons) })),
    ),
  );

// A category: opens the search page with it chosen.
const categoryCard = (c, shelf) => shelfButton({ icon: c.id, target: 'category', value: c.id, label: '' }, shelf);

// A button of the "choose a category" shelf, as set in the console: a
// category, a campaign, a coupon or a search.
function shelfButton(b, shelf) {
  const go = {
    category: () => {
      state.search = { q: '', category: b.value };
      searchView();
    },
    series: () => (b.value === NEAR ? openNear() : listView({ series: b.value, source: 'shelf' })),
    coupon: () => openCampaign(b.value, 'shelf'),
    search: () => {
      state.search = { q: b.value, category: '' };
      searchView();
    },
  }[b.target];
  if (!go) return null; // from a newer console than this app
  const cat = b.target === 'category' && searchCategories.find(([id]) => id === b.value);
  const label = b.label || (cat ? t(cat[1]) : '');
  const img = b.image && safeImage(b.image);
  const known = b.icon && ICON_NAMES.includes(b.icon);
  return h(
    'button',
    {
      class: 'category',
      type: 'button',
      onclick: () => {
        shelfTap(shelf);
        go();
      },
    },
    h('span', { class: `category-icon${img ? ' has-image' : ''}` }, img ? h('img', { src: img, alt: '', loading: 'lazy', decoding: 'async' }) : icon(known ? b.icon : 'other')),
    h('span', null, label),
  );
}

// Days left, as people say it, by the Thai calendar day.
function daysLeft(iso) {
  const day = (ms) => Math.floor((ms + 7 * 3600e3) / 86400e3);
  const n = day(Date.parse(iso)) - day(Date.now() + (state.clockOffset || 0));
  return n <= 0 ? t('หมดวันนี้') : n === 1 ? t('หมดพรุ่งนี้') : t('เหลือ {n} วัน', { n });
}

// The same for a coupon to be used within a time: hours and minutes on its last day.
function timeLeft(iso) {
  const min = Math.ceil((Date.parse(iso) - Date.now() - (state.clockOffset || 0)) / 60e3);
  if (min >= 1440) return daysLeft(iso);
  return t('เหลือ {time}', { time: min >= 60 ? t('{n} ชั่วโมง', { n: Math.floor(min / 60) }) : t('{n} นาที', { n: Math.max(min, 1) }) });
}

// The person's coupons that can still be used, as cards in a wallet: all the
// same size, the one ending soonest in front, the others stacked under it
// with only their top showing. Tapping one brings it to the front. Each
// card: when it ends on top, the picture left, what it is right, its button
// below (QR at the shop, the shop's website or app).
const WALLET = { card: 200, gap: 10, strip: 48 }; // px, as in style.css
const WALLET_TONES = ['#be123c', '#3730a3', '#0f766e', '#b45309', '#6d28d9']; // white text on each

function walletShelf(s) {
  const tap = (fn) => () => {
    shelfTap(s);
    fn();
  };
  const n = s.wallet.length;
  let order = s.wallet.map((_, i) => i); // first = in front
  const cards = s.wallet.map((it, i) => {
    const soon = Date.parse(endOf(it)) - Date.now() - (state.clockOffset || 0) < 2 * 86400e3;
    const top = h(
      'button',
      { class: 'wcard-top', type: 'button', onclick: () => front(i) },
      h('span', { class: `wcard-days${soon ? ' soon' : ''}` }, it.limited || it.autoUsedAt ? timeLeft(endOf(it)) : daysLeft(it.expiresAt)),
      h('span', { class: 'wcard-shop' }, it.shopName, h('span', { class: 'wcard-peek' }, ` · ${it.title}`)),
    );
    return h(
      'article',
      { class: 'wcard', style: `--tone:${WALLET_TONES[i % WALLET_TONES.length]}`, 'aria-label': `${i + 1}/${n} ${it.title}` },
      top,
      h(
        'button',
        { class: 'wcard-body', type: 'button', onclick: tap(() => couponView(it)) },
        pic(it.imageUrl, { class: 'wcard-img', loading: 'lazy', decoding: 'async' }),
        h(
          'span',
          { class: 'wcard-text' },
          h('span', { class: 'wcard-title' }, it.title),
          h('span', { class: 'wcard-until' }, t('ใช้ได้ถึง {date}', { date: fmtDate(endOf(it)) })),
        ),
      ),
      h('button', { class: 'btn wcard-cta', type: 'button', onclick: tap(() => useCoupon(it)) }, notStarted(it) ? t('ใช้คูปองนี้') : useLabel(it)),
    );
  });
  let place = () =>
    order.forEach((i, pos) => {
      const c = cards[i];
      const y = pos === 0 ? 0 : WALLET.card + WALLET.gap + (pos - 1) * WALLET.strip;
      c.style.transform = `translateY(${y}px)`;
      c.style.zIndex = String(pos);
      c.classList.toggle('front', pos === 0);
      const top = c.firstChild; // only the cards under it open by their top
      top.tabIndex = pos === 0 ? -1 : 0;
      if (pos === 0) top.removeAttribute('aria-label');
      else top.setAttribute('aria-label', `${t('ดูคูปองนี้')}: ${s.wallet[i].title}`);
      for (const b of c.querySelectorAll('.wcard-body, .wcard-cta')) b.tabIndex = pos === 0 ? 0 : -1;
    });
  function front(i) {
    if (order[0] === i) return;
    order = [i, ...order.filter((x) => x !== i)];
    place();
    cards[i].querySelector('.wcard-cta').focus({ preventScroll: true });
  }
  const height = WALLET.card + (n > 1 ? WALLET.gap + (n - 1) * WALLET.strip : 0);
  const wallet = h('div', { class: 'wallet', style: `height:${height}px` }, cards);
  const dots = n > 1 ? h('div', { class: 'wallet-dots', 'aria-hidden': 'true' }, cards.map(() => h('span'))) : null;
  const mark = () => dots && [...dots.children].forEach((d, i) => d.classList.toggle('on', i === order[0]));
  const placed = place;
  place = () => {
    placed();
    mark();
  };

  // Swipe the front card: left for the next coupon, right for the one before.
  // It follows the finger; a short or mostly up-and-down move leaves it, so
  // the page still scrolls (touch-action: pan-y in style.css).
  let x0 = null;
  let y0 = 0;
  let dx = 0;
  let dragging = false;
  let moved = false;
  wallet.addEventListener('pointerdown', (e) => {
    if (n < 2 || (e.pointerType === 'mouse' && e.button !== 0)) return;
    [x0, y0, dx, dragging, moved] = [e.clientX, e.clientY, 0, false, false];
  });
  wallet.addEventListener('pointermove', (e) => {
    if (x0 == null) return;
    const mx = e.clientX - x0;
    const my = e.clientY - y0;
    if (!dragging) {
      if (Math.abs(my) > 10 && Math.abs(my) > Math.abs(mx)) x0 = null; // scrolling the page
      if (x0 == null || Math.abs(mx) < 10) return;
      dragging = moved = true;
      wallet.setPointerCapture(e.pointerId);
      cards[order[0]].style.transition = 'none';
    }
    dx = mx;
    cards[order[0]].style.transform = `translateX(${dx}px) rotate(${dx / 40}deg)`;
  });
  const release = () => {
    if (x0 == null) return;
    x0 = null;
    if (!dragging) return;
    dragging = false;
    cards[order[0]].style.transition = '';
    if (dx < -60) order = [...order.slice(1), order[0]];
    else if (dx > 60) order = [order[n - 1], ...order.slice(0, n - 1)];
    place();
  };
  wallet.addEventListener('pointerup', release);
  wallet.addEventListener('pointercancel', release);
  // A swipe is not a tap on what it started on.
  wallet.addEventListener(
    'click',
    (e) => {
      if (!moved) return;
      moved = false;
      e.stopPropagation();
      e.preventDefault();
    },
    true,
  );
  place();
  return h('div', { class: 'wallet-wrap' }, wallet, dots);
}

function shelfBody(s) {
  if (s.kind === 'wallet') return walletShelf(s);
  if (s.kind === 'category_cards')
    return h('div', { class: 'categories' }, s.buttons ? s.buttons.map((b) => shelfButton(b, s)) : s.categories.map((c) => categoryCard(c, s)));
  if (s.kind === 'shops') return h('div', { class: `shop-row${s.shops?.length > 4 ? ' two' : ''}` }, shopButtons(s.shops ?? [], s, homeLink()));
  if (s.kind === 'series_cards') return h('div', { class: 'shelf-track' }, s.series.map((g) => seriesCard(g, s)));
  return h(
    'div',
    { class: 'shelf-track' },
    s.items.map((c, i) =>
      homeCard(
        c,
        () => {
          shelfTap(s);
          openCampaign(c.id, 'shelf');
        },
        s.kind === 'popular' && i < 10 ? i + 1 : 0,
      ),
    ),
  );
}

const homeLink = () => ({ label: t('‹ หน้าแรก'), fn: homeView });
const shopButtons = (shops, shelf, back) =>
  shops.map((s) =>
    shopButton(shopKit(), s, () => {
      shelfTap(shelf);
      shopPage({ id: s.id }, back);
    }),
  );

const openLink = (url) => (inLine() ? liff.openWindow({ url, external: false }) : window.open(url, '_blank', 'noopener'));
// What shoppage.js builds its screens with. toShop: back to the page of the
// shop a coupon was used at.
const shopKit = (toShop) => ({ h, pic, framed, homeCard, fmtNum, openLink, state, leaveShop, toShop, badgeKit });

// Out of a shop's own page, to every shop.
function leaveShop() {
  if (!state.user) state.left = state.door; // the sign-in that comes first leads back to it
  state.door = null;
  state.campaignId = null;
  homeView();
}

// Another shop's coupon, from a shop's page: the whole app is open from here.
function openOther(c, key, back = null) {
  state.door = null;
  openCampaign(c.id, 'shop');
  state.fromShop = { key, back };
}

// The shop of the coupon on screen, and back to that coupon.
function campaignShop(id) {
  if (state.door) return shopPage(state.door);
  const { campaignId, source, fromHome, fromSearch, fromList, fromShop } = state;
  const was = { campaignId, source, fromHome, fromSearch, fromList, fromShop };
  shopPage({ c: id }, {
    label: t('‹ กลับ'),
    fn: () => {
      Object.assign(state, was);
      campaignView();
    },
  });
}

// A shop's page. key: how the API finds it: { q }, { s }, { c } or { id }.
// back: where it was opened from; none when it is the way in.
async function shopPage(key, back = null) {
  state.again = () => shopPage(key, back);
  state.next = null;
  state.campaignId = null;
  const door = key === state.door;
  const link = door ? (state.user ? null : { label: t('เข้าสู่ระบบ'), fn: signIn }) : back ?? homeLink();
  const nav = () => bottomNav(door ? 'shop' : null);
  const alive = render(topbar(link), spinner(), nav());
  const count = door && !state.doorSeen;
  let r;
  try {
    r = await api(`/shop-page?${new URLSearchParams({ ...key, ...(count ? { open: 1 } : {}) })}`);
  } catch (x) {
    if (!alive()) return;
    if (x.status !== 404 && x.status !== 410) return errorView(x);
    if (door) state.door = null; // nothing behind that link: the whole app instead
    return goneView(x);
  }
  if (!alive()) return;
  state.clockOffset = Date.parse(r.now) - Date.now();
  if (door) state.doorPublic = !r.shop.private;
  if (count) {
    state.doorSeen = true;
    state.channel = r.channel;
    if (r.channel) state.linkCode = key.q.toUpperCase();
    if (r.branch) state.branch = r.branch;
  }
  // The branch stays chosen on the way back from a coupon.
  let branch = r.shop.branches.some((b) => b.id === state.branch && !b.paused) ? state.branch : '';
  const show = () => {
    const chips = app.querySelector('.chips')?.scrollLeft ?? 0;
    const y = window.scrollY;
    render(
      topbar(link),
      ...shopBody({ ...shopKit(), category: searchCategories.find(([id]) => id && id === r.shop.category)?.[1] }, r, branch, {
        choose: (id) => {
          branch = id;
          state.branch = id;
          show();
          app.querySelector('.chip.on')?.focus({ preventScroll: true });
        },
        open: (c) => {
          openCampaign(c.id, 'shop');
          state.fromShop = { key, back };
        },
        openOther: (c) => openOther(c, key, back),
      }),
      nav(),
    );
    if (app.querySelector('.chips')) app.querySelector('.chips').scrollLeft = chips;
    window.scrollTo(0, y);
  };
  show();
}

// A coupon in the list of a place: the branch there is chosen for them (they
// still see it, and can choose another).
function openFrom(c, list) {
  if (c.branchId) state.branch = c.branchId;
  openCampaign(c.id, list.source, list);
}

// ---------------------------------------------------------------------------
// Near me: the places the customer is in, and their coupons. The phone compares
// its own position with the places; the position is not sent anywhere.
// Admins see it as a campaign: banners and campaign cards lead here too. All of
// that is gone for someone who said no to their location.

// How exact the phone's position is comes with it. Up to SURE_KM it only makes
// each place's own radius wider. Beyond, every place it may be within SLACK_KM is
// possible, and they say which one.
const SURE_KM = 0.3;
const SLACK_KM = 5;
const HERE_MAX = 5; // places shown with their coupons
const HERE_CARDS = 5; // coupons of each; a button leads to the rest
const POSITION_MS = 3 * 60 * 1000; // people walk: ask the phone again after this
const NEAR_ON = 'nearOn'; // their answer, in this phone: '1' yes (not asked again), '0' no, none yet
const NEAR = '@near'; // a banner's campaign
let nearTab = 0; // near me: 0 near you, 1 other places; kept while the page updates
let nearScroll = [0, 0]; // how far down each tab was, for the way back from a coupon

function distanceKm(a, b) {
  const rad = Math.PI / 180;
  const x = Math.sin(((b.lat - a.lat) * rad) / 2) ** 2 + Math.cos(a.lat * rad) * Math.cos(b.lat * rad) * Math.sin(((b.lng - a.lng) * rad) / 2) ** 2;
  return 12742 * Math.asin(Math.sqrt(x));
}
const kmNumber = (km) => (km < 9.95 ? Math.max(0.1, Math.round(km * 10) / 10).toLocaleString(locale(), { minimumFractionDigits: 1 }) : fmtNum(Math.round(km)));
const fmtKm = (km) => t('{n} กม.', { n: kmNumber(km) });

const whereOf = (p) => (p.km < Infinity ? `${p.name} · ${fmtKm(p.km)}` : p.name);

// The phone's own timeout does not run while it asks for permission, and some
// in-app browsers never answer at all: giveUp ends the wait in any case.
const askPosition = (precise, giveUp) =>
  new Promise((done, fail) => {
    setTimeout(() => fail({ code: 3 }), giveUp);
    navigator.geolocation.getCurrentPosition(
      (p) => done({ lat: p.coords.latitude, lng: p.coords.longitude, accuracy: p.coords.accuracy, at: Date.now() }),
      fail,
      { enableHighAccuracy: precise, timeout: 6000, maximumAge: 0 },
    );
  });

// Throws { code: 1 } when they or their phone said no.
async function locate() {
  try {
    // Indoors GPS may never answer; Wi-Fi and cell towers are near enough.
    state.position = await askPosition(true, 20000).catch((x) => (x.code === 1 ? Promise.reject(x) : askPosition(false, 7000)));
    storeNear(true);
  } catch (x) {
    if (x.code === 1) storeNear(false);
    throw x;
  }
}
let nearSaid = null; // where the phone keeps nothing (private mode)
function storeNear(on) {
  nearSaid = on ? '1' : '0';
  if (!on) state.position = null;
  try {
    localStorage.setItem(NEAR_ON, nearSaid);
  } catch {
    // asked again next time
  }
  showNear();
}
function nearAnswer() {
  try {
    return localStorage.getItem(NEAR_ON) ?? nearSaid;
  } catch {
    return nearSaid;
  }
}
const nearShown = () => state.near && !!navigator.geolocation && nearAnswer() !== '0';
// The menu on screen may be older than the answer (theirs or the server's).
const showNear = () => document.querySelectorAll('.nav-near').forEach((el) => (el.hidden = !nearShown()));
function setNear(on) {
  state.near = !!on;
  showNear();
}
function refuseNear() {
  storeNear(false);
  homeView();
}

// The head of near me. It stays on screen: the tabs, and how far the place being
// looked at is. The number counts as they scroll from one place to the next, the
// dot walks along the line, and the colour is that of the province's ticket. The row with the
// profile scrolls away. stops are [{ p, el, says }]: says stands for the distance
// where there is none to show. Without stops, title says what is the matter.
function nearHead(tabs, search, stops, title, alive) {
  const num = h('span');
  const km = h('div', { class: 'near-km', 'aria-hidden': 'true' }, num, h('small', null, t('{n} กม.', { n: '' }).trim()));
  const says = h('div', { class: 'near-says' }, title);
  const name = h('strong');
  const count = h('span');
  const me = h('span', { class: 'me' });
  const dots = stops.map((s, i) =>
    h('button', { type: 'button', 'aria-label': `${s.p.name} ${s.says || fmtKm(s.p.km)}`, onclick: () => goTo(i) }, h('i')),
  );
  const rail = stops.length > 1 ? h('nav', { class: 'near-rail', 'aria-label': t('สถานที่ใกล้คุณ') }, dots, me) : null;
  const faces = stops.map((s) => provinceMascot(s.p.province));
  const province = h('span', { class: 'near-province' });
  const lead = h('div', { class: 'near-lead' }, km, says, province);
  const now = h('div', { class: faces.some(Boolean) ? 'near-now has-face' : 'near-now' }, faces, lead, stops.length ? h('div', { class: 'near-at' }, name, count) : null);
  const here = h('div', null, now, rail);
  const find = h('div', { class: 'near-find' }, search);
  const el = h('div', { class: 'near-head' }, topbar(null), tabs, here, find);
  // Without a province: the colour of the app, and white on it.
  const tint = (name) => {
    const colours = provinceColours(name);
    el.classList.toggle('bright', !!colours);
    el.style.setProperty('--tone', colours?.face ?? '');
    el.style.setProperty('--on', colours?.ink ?? '');
  };
  const calm = window.matchMedia('(prefers-reduced-motion: reduce)').matches;
  const top = () => el.offsetHeight - 50; // what is left of it once the profile is gone: style.css
  const goTo = (i) => window.scrollTo({ top: i ? stops[i].el.offsetTop - top() + 2 : 0, behavior: calm ? 'auto' : 'smooth' });
  let on = -1;
  const paint = () => {
    if (!stops.length || here.hidden) return;
    const y = window.scrollY + top();
    let i = 0;
    stops.forEach((s, n) => s.el.offsetTop <= y + 4 && (i = n));
    const next = stops[i + 1];
    const part = next && !calm ? Math.min(1, Math.max(0, 1 - (next.el.offsetTop - y) / 170)) : 0; // of the way to the next
    const at = part > 0.5 ? i + 1 : i;
    const words = stops[at].says && (!part || !next || (stops[i].says && next.says)) ? stops[at].says : '';
    km.hidden = !!words || stops[at].p.km === Infinity;
    says.hidden = !km.hidden;
    says.textContent = words;
    if (!km.hidden) num.textContent = kmNumber(stops[i].p.km + (next ? (next.p.km - stops[i].p.km) * part : 0));
    me.style.transform = `translateX(${((i + part) * (rail?.clientWidth ?? 0)) / stops.length}px)`;
    if (at === on) return;
    on = at;
    tint(stops[at].p.province);
    name.textContent = stops[at].p.name;
    name.hidden = stops[at].says === stops[at].p.name; // said large already
    count.textContent = t('{n} คูปอง', { n: fmtNum(stops[at].p.items.length) });
    faces.forEach((f, n) => f && (f.hidden = n !== at));
    province.textContent = faces[at] ? t(stops[at].p.province) : '';
    dots.forEach((d, n) => (n === at ? d.setAttribute('aria-current', 'true') : d.removeAttribute('aria-current')));
  };
  rail?.style.setProperty('--n', stops.length);
  km.hidden = true;
  let frame = 0;
  const onMove = () => {
    if (!alive()) {
      window.removeEventListener('scroll', onMove);
      window.removeEventListener('resize', onMove);
      return;
    }
    nearScroll[nearTab] = window.scrollY;
    frame ||= requestAnimationFrame(() => {
      frame = 0;
      if (alive()) paint();
    });
  };
  window.addEventListener('scroll', onMove, { passive: true });
  window.addEventListener('resize', onMove);
  return {
    el,
    tint,
    show(n, picked) {
      here.hidden = n === 1;
      find.hidden = n === 0;
      tint(n === 1 ? picked : '');
      on = -1;
      paint();
    },
  };
}

// The first coupon of a place: a large picture, which leads to its details, and a
// button that claims it there and then. Where that takes more than one tap (a
// branch to agree to, not open yet) the button leads to the details too.
function leadCard(c, open) {
  const quick = c.phase === 'open' && !c.claimed && !c.byBranch && !c.branchId && c.remaining > 0;
  const err = h('p', { class: 'err', role: 'alert' });
  const btn = h('button', { class: 'btn', type: 'button' }, c.claimed ? t('เปิดคูปอง') : quick ? t('รับคูปอง') : t('ดูคูปอง'));
  if (c.claimed) btn.classList.add('secondary');
  btn.onclick = async () => {
    if (c.claimed) return couponAgain({ campaignId: c.id });
    if (!quick) return open();
    err.textContent = '';
    agreeTime(c, claim);
  };
  const claim = async () => {
    busy(btn, true, t('กำลังรับสิทธิ์…'));
    const seq = viewSeq;
    try {
      const st = await withHuman(() => api(`/campaigns/${encodeURIComponent(c.id)}/claim?from=near`, { method: 'POST' }));
      if (seq !== viewSeq) return;
      Object.assign(state, { campaignId: c.id, source: 'near', fromHome: true, fromSearch: false, fromList: { near: true, source: 'near' }, again: campaignView });
      if (st.status === 'branch_full') return campaignView(); // its seats were split since
      resultView(c, st, true);
    } catch (x) {
      if (seq !== viewSeq) return;
      if (x.code === 'phone_required') return signIn();
      busy(btn, false);
      err.textContent = x.message;
    }
  };
  const few = c.phase === 'open' && !c.byBranch && c.remaining < 10;
  return h(
    'article',
    { class: 'lead' },
    framed(c.imageUrl, 'square', { decoding: 'async' }),
    h(
      'div',
      { class: 'lead-text' },
      h('h3', null, h('button', { class: 'lead-open', type: 'button', onclick: open }, c.title)),
      h('p', { class: 'lead-shop' }, h('span', null, c.shopName), badgeOne(badgeKit, c.badges?.toSorted?.((a, b) => (b.kind === 'area') - (a.kind === 'area')) ?? c.badges), h('b', { 'aria-hidden': 'true' }, t('รายละเอียด'), ' ›')),
      h(
        'div',
        { class: 'lead-foot' },
        h('strong', { class: few ? 'few' : '' }, c.claimed ? t('รับแล้ว') : c.phase === 'upcoming' ? t('เร็วๆ นี้') : c.byBranch ? t('เลือกสาขา') : t('เหลือ {n} สิทธิ์', { n: fmtNum(c.remaining) })),
        btn,
      ),
      err,
    ),
  );
}

// Back from a coupon or a place: where they were on the page.
const nearBack = () => nearView(null, true);

// failed: what locate() just threw.
async function nearView(failed = null, back = false) {
  state.again = () => nearView(failed);
  if (!back) nearScroll = [0, 0];
  state.fromHome = false;
  state.fromSearch = false;
  state.fromList = null;
  let alive = render(topbar(null), spinner(), bottomNav('near'));
  let places;
  let near;
  try {
    ({ near, places } = await api('/places'));
    setNear(near);
    if (!alive()) return;
    if (state.position && Date.now() - state.position.at > POSITION_MS) state.position = null;
    if (near && navigator.geolocation && !failed && !state.position && nearAnswer() === '1') {
      alive = render(topbar(null), h('div', { class: 'center' }, h('div', { class: 'stack' }, h('div', { class: 'spinner', style: 'margin:0 auto' }), h('p', { class: 'muted', role: 'status' }, t('กำลังหาตำแหน่งของคุณ…')))), bottomNav('near'));
      await locate().catch((x) => (failed = x));
    }
  } catch (x) {
    return alive() && errorView(x);
  }
  if (!alive()) return;

  const pos = state.position;
  const far = (p) => (pos && p.lat != null ? distanceKm(pos, p) : Infinity);
  const sorted = places.map((p) => ({ ...p, km: far(p) })).sort((a, b) => (a.km === b.km ? b.coupons - a.coupons : a.km - b.km));
  const off = (pos?.accuracy || 0) / 1000;
  const rough = off > SURE_KM;
  const possible = sorted.filter((p) => p.km <= p.radius / 1000 + Math.min(off, SLACK_KM));
  const chosen = possible.find((p) => p.id === pos?.place);
  const ask = rough && possible.length > 1 && !chosen;
  const choices = ask ? possible.slice(0, 3) : [];
  let here = chosen ? [chosen] : ask ? [] : possible.slice(0, HERE_MAX);
  // And the places around, within the admin's "near you" distance, nearest first.
  const nearbyKm = near?.nearbyKm || 0;
  if (pos && !ask && !chosen) {
    const around = sorted.filter((p) => !here.includes(p) && p.km <= nearbyKm + Math.min(off, SLACK_KM));
    here = [...here, ...around].slice(0, HERE_MAX).sort((a, b) => a.km - b.km);
  }
  const inside = new Set(possible.map((p) => p.id));
  try {
    here = await Promise.all(
      here.map(async (p) => {
        try {
          const r = await api(`/home/list?${new URLSearchParams({ place: p.id })}`);
          state.clockOffset = Date.parse(r.now) - Date.now();
          return { ...p, items: r.items };
        } catch (x) {
          if (x.status === 404) return null; // the last one was just taken
          throw x;
        }
      }),
    );
  } catch (x) {
    return alive() && errorView(x);
  }
  if (!alive()) return;
  here = here.filter(Boolean);

  const find = (label, cls) => {
    const b = h('button', {
      class: cls,
      type: 'button',
      onclick: async () => {
        busy(b, true, t('กำลังหาตำแหน่ง…'));
        const x = await locate().then(() => null, (e) => e);
        if (alive()) nearView(x);
      },
    }, label);
    return b;
  };
  const lost = failed && failed.code !== 1; // allowed, but the phone found nothing
  const rest = pos || lost ? sorted.filter((p) => ![...here, ...choices].some((x) => x.id === p.id)) : [];
  const choose = (id) => {
    pos.place = id; // until the next position
    nearView();
  };
  const placeRow = (p, go) =>
    h(
      'button',
      { class: 'place', type: 'button', onclick: go },
      pic(p.imageUrl, { class: 'place-img', loading: 'lazy', decoding: 'async' }),
      h('span', { class: 'where' }, h('strong', null, p.name), h('span', { class: 'muted small' }, `${t(p.province)} · ${t('{n} คูปอง', { n: fmtNum(p.coupons) })}`)),
      h('span', { class: 'far' }, p.km < Infinity ? (rough ? t('ราว {distance}', { distance: fmtKm(p.km) }) : fmtKm(p.km)) : '›'),
    );
  // hot: chosen among the other places, what people use most there leads.
  const openPlace = (p, hot = false) => () => listView({ place: p.id, hot, source: 'near', km: rough ? Infinity : p.km });
  const home = (label) => h('button', { class: 'btn secondary', type: 'button', onclick: homeView }, label);
  const list = h('div', { class: 'places' });
  // Or by province, the nearest first: one tap shows its places, another shows all again.
  let only = '';
  let head = null;
  const provinces = [...new Set(sorted.map((p) => p.province))].map((name) => ({ name, face: provinceMascot(name) })).filter((p) => p.face);
  const picks = provinces.map(({ name, face }) =>
    h('button', { type: 'button', 'aria-pressed': 'false', onclick: () => pick(only === name ? '' : name) }, face, t(name)),
  );
  const pick = (name) => {
    only = name;
    search.value = '';
    show();
    window.scrollTo(0, 0);
  };
  const show = (q = '') => {
    const words = q.toLowerCase().split(/\s+/).filter(Boolean);
    // Looked for by name: any place, also the ones on the first tab.
    const found = (words.length || only ? sorted : rest).filter((p) => (!only || p.province === only) && words.every((w) => `${p.name} ${p.province} ${t(p.province)}`.toLowerCase().includes(w)));
    list.replaceChildren(...found.slice(0, 30).map((p) => placeRow(p, openPlace(p, true))));
    if (!found.length) list.append(h('p', { class: 'muted' }, t('ไม่พบสถานที่นี้')));
    head?.tint(only);
    provinces.forEach((p, i) => picks[i].setAttribute('aria-pressed', String(p.name === only)));
  };
  show();

  // Where they are said so; a distance from a rough position would say more than we know.
  const stops = here.map((p) => {
    const says = rough ? p.name : inside.has(p.id) ? t('คุณอยู่ที่นี่') : '';
    const items = [...p.items];
    const first = items.findIndex((c) => c.phase === 'open' && !c.claimed); // one they can still claim leads
    if (first > 0) items.unshift(...items.splice(first, 1));
    const open = (c) => () => openFrom(c, { near: true, source: 'near' });
    const more = items.slice(1, HERE_CARDS);
    const el = h(
      'section',
      { class: 'near-place' },
      h('div', { class: 'near-name' }, h('h2', null, p.name), h('p', { class: 'muted small' }, says && !rough ? says : rough ? t(p.province) : t('ห่างจากคุณ {distance}', { distance: fmtKm(p.km) }))),
      leadCard(items[0], open(items[0])),
      more.length ? h('div', { class: 'result-grid' }, more.map((c) => homeCard(c, open(c)))) : null,
      items.length > HERE_CARDS ? h('button', { class: 'btn secondary', type: 'button', onclick: openPlace(p) }, t('ดูทั้งหมด {n} คูปอง', { n: fmtNum(items.length) })) : null,
    );
    return { p, el, says };
  });

  let main;
  let title = '';
  if (!near || !navigator.geolocation)
    main = h(
      'div',
      { class: 'empty' },
      mascot('search'),
      h('p', null, near ? t('เครื่องนี้หาตำแหน่งไม่ได้') : t('ยังไม่มีคูปองใกล้ฉันตอนนี้')),
      home(t('ดูคูปองทั้งหมด')),
    );
  else if (pos) {
    if (ask) title = t('ตอนนี้คุณอยู่ที่ไหน');
    else if (!stops.length) title = t('ยังไม่มีคูปองใกล้ฉันตอนนี้');
    main = [
      ...stops.map((s) => s.el),
      ask
        ? h('section', { class: 'stack' }, h('p', { class: 'muted' }, t('มือถือให้ตำแหน่งมาไม่ละเอียด แตะเลือกสถานที่ที่คุณอยู่')), h('div', { class: 'places' }, choices.map((p) => placeRow(p, () => choose(p.id)))))
        : null,
      !ask && !stops.length
        ? h(
            'section',
            { class: 'card stack' },
            h('p', null, t('ตอนนี้คุณยังไม่ได้อยู่ใกล้สถานที่ที่มีคูปอง')),
            rest.length ? h('button', { class: 'btn', type: 'button', onclick: () => tabs.show(1) }, t('ดูสถานที่อื่น')) : home(t('ดูคูปองทั้งหมด')),
          )
        : null,
      chosen && rough && possible.length > 1 ? h('div', null, h('button', { class: 'link', type: 'button', onclick: () => choose(null) }, t('ไม่ได้อยู่ที่นี่ เลือกใหม่'))) : null,
      failed ? h('p', { class: 'err', role: 'alert' }, t('อัปเดตตำแหน่งไม่สำเร็จ ยังใช้ตำแหน่งเดิมอยู่')) : null,
      h('div', null, find(t('อัปเดตตำแหน่ง'), 'link')),
    ];
  }
  else if (lost) {
    title = t('หาตำแหน่งไม่สำเร็จ');
    main = h(
      'section',
      { class: 'card stack' },
      h('p', { role: 'alert' }, t('ลองอีกครั้ง หรือเลือกสถานที่ที่คุณจะไป')),
      find(t('ลองอีกครั้ง'), 'btn'),
      rest.length ? h('button', { class: 'btn secondary', type: 'button', onclick: () => tabs.show(1) }, t('เลือกสถานที่')) : null,
    );
  }
  else if (failed)
    main = h(
      'section',
      { class: 'card stack' },
      h('p', { role: 'alert' }, t('ยังไม่ได้อนุญาตให้ใช้ตำแหน่ง เราจึงซ่อนเมนูใกล้ฉันไว้')),
      h('p', { class: 'muted small' }, t('ถ้าอยากใช้ เปิดสิทธิ์ตำแหน่งของแอป LINE ในการตั้งค่ามือถือ แล้วกดลองอีกครั้ง หรือเปิดภายหลังได้ที่ปุ่มตั้งค่ามุมขวาบน')),
      home(t('ไปหน้าแรก')),
      find(t('ลองอีกครั้ง'), 'link'),
    );
  else
    main = h(
      'section',
      { class: 'card stack' },
      h('p', null, t('ดูคูปองที่ใช้ได้ในห้าง ย่าน หรือร้านที่คุณอยู่ตอนนี้')),
      find(t('ใช้ตำแหน่งของฉัน'), 'btn'),
      h('button', { class: 'btn secondary', type: 'button', onclick: refuseNear }, t('ไม่ใช้ตำแหน่ง')),
      h('p', { class: 'muted small' }, t('มือถือของคุณเป็นผู้เทียบระยะ เราไม่ได้รับและไม่เก็บพิกัดของคุณ ถ้าไม่ใช้ตำแหน่ง เมนูนี้จะถูกซ่อน เปิดใหม่ได้ที่ปุ่มตั้งค่า')),
    );

  const name = t(near?.name ?? 'คูปองใกล้ฉัน');
  const about = near?.description ? longText(near.description, 'muted') : null;
  if (!near || !navigator.geolocation || !(pos || lost)) {
    render(topbar(null), h('h1', { style: 'margin:0' }, name), about, main, bottomNav('near'));
    return;
  }

  const search = h('input', { type: 'text', 'aria-label': t('ค้นหาสถานที่'), placeholder: t('จะไปที่ไหน พิมพ์ชื่อสถานที่หรือจังหวัด') });
  search.oninput = () => {
    only = ''; // a name is looked for everywhere
    show(search.value);
    window.scrollTo(0, 0);
  };
  const tabs = tabbed(
    [
      [t('ใกล้คุณ'), h('div', { class: 'near-main' }, ...[main].flat(), about)],
      [t('ไปที่อื่น'), h('div', { class: 'near-main' }, picks.length > 1 ? h('div', { class: 'province-row', role: 'group', 'aria-label': t('เลือกจังหวัด') }, picks) : null, list)],
    ],
    nearTab,
    (n) => {
      if (!head) return; // not on screen yet
      nearTab = n;
      head.show(n, only);
      window.scrollTo(0, nearScroll[n]);
    },
  );
  let shown = () => true;
  head = nearHead(tabs.bar, search, stops, title, () => shown());
  shown = render(head.el, h('h1', { class: 'sr-only' }, name), ...tabs.panels, bottomNav('near'));
  head.show(nearTab, only);
  window.scrollTo(0, nearScroll[nearTab]);
}

// The coupons behind a banner, of a campaign or of a place: { banner: id },
// { series: name } or { place: id }, and the source the claims are counted for.
async function listView(list) {
  state.again = () => listView(list);
  const back = list.place ? { label: t('‹ ใกล้ฉัน'), fn: nearBack } : { label: t('‹ หน้าแรก'), fn: homeView };
  const alive = render(topbar(back), spinner(), bottomNav(null));
  const params = new URLSearchParams(
    list.banner ? { banner: list.banner } : list.place ? { place: list.place, ...(list.hot ? { order: 'hot' } : {}) } : list.shelf ? { shelf: list.shelf } : { series: list.series },
  );
  let r;
  try {
    r = await api(`/home/list?${params}`);
  } catch (x) {
    if (!alive()) return;
    if (x.status !== 404) return errorView(x);
    // Closed while the Homepage was open.
    render(
      topbar(back),
      h(
        'div',
        { class: 'empty' },
        mascot('late'),
        h('p', null, t('คูปองชุดนี้ปิดรับแล้ว')),
        h('button', { class: 'btn secondary', type: 'button', onclick: homeView }, t('ดูคูปองอื่น')),
      ),
      bottomNav(null),
    );
    return;
  }
  if (!alive()) return;
  state.clockOffset = Date.parse(r.now) - Date.now();
  if (r.shops) {
    render(
      topbar(back),
      h('div', null, h('h1', null, t(r.title)), h('p', { class: 'muted small' }, t('{n} ร้าน', { n: fmtNum(r.shops.length) }))),
      h('div', { class: 'shop-grid' }, shopButtons(r.shops, { id: list.shelf }, { label: t('‹ กลับ'), fn: () => listView(list) })),
      bottomNav(null),
    );
    return;
  }
  if (r.series) {
    const groups = nearShown() ? r.series : r.series.filter((g) => !g.near);
    const shelf = { id: list.shelf };
    render(
      topbar(back),
      h('div', null, h('h1', null, t(r.title)), h('p', { class: 'muted small' }, t('{n} แคมเปญ', { n: fmtNum(groups.length) }))),
      h('div', { class: 'series-grid' }, groups.map((g) => seriesCard(g, shelf))),
      bottomNav(null),
    );
    return;
  }
  render(
    topbar(back),
    safeImage(r.imageUrl) ? h('div', { class: 'list-cover' }, framed(r.imageUrl, 'wide', { alt: r.title, decoding: 'async' })) : null,
    h(
      'div',
      null,
      h('h1', null, list.shelf ? t(r.title) : r.title),
      h('p', { class: 'muted small' }, t('{n} คูปอง', { n: fmtNum(r.items.length) })),
    ),
    r.description ? longText(r.description, '') : null,
    h(
      'div',
      { class: 'result-grid' },
      r.items.map((c, i) => homeCard(c, () => openFrom(c, list), r.ranked && i < 10 ? i + 1 : 0, list.place ? whereOf({ name: r.title, km: list.km }) : '')),
    ),
    bottomNav(null),
  );
}

async function homeView() {
  if (state.door) return shopPage(state.door); // came by a shop's link: its page is the home
  state.again = homeView;
  state.fromHome = false;
  state.fromList = null;
  const alive = render(topbar(null), spinner(), bottomNav('home'));
  let feed;
  try {
    feed = await api('/home');
  } catch (x) {
    return alive() && errorView(x);
  }
  if (!alive()) return;
  state.clockOffset = Date.parse(feed.now) - Date.now();
  setNear(feed.near);
  if (!nearShown()) {
    feed.banners = feed.banners.filter((b) => b.target !== 'series' || b.series !== NEAR);
    for (const s of feed.shelves) if (s.kind === 'series_cards') s.series = s.series.filter((g) => !g.near);
    for (const s of feed.shelves) if (s.buttons) s.buttons = s.buttons.filter((b) => b.target !== 'series' || b.value !== NEAR);
    feed.shelves = feed.shelves.filter((s) => (s.kind !== 'series_cards' || s.series.length) && (!s.buttons || s.buttons.length));
  }

  const shelves = feed.shelves.map((s) => {
    const el = h(
      'section',
      { class: 'shelf' },
      h(
        'div',
        { class: 'shelf-head' },
        h('h2', null, t(s.title)), // the usual titles are in our own texts too
        s.kind !== 'category_cards' // every shelf of coupons or campaigns: their own page
          ? h(
              'button',
              {
                class: 'link see-all',
                type: 'button',
                onclick: () => {
                  shelfTap(s);
                  if (s.kind === 'wallet') walletView();
                  else listView({ shelf: s.id, source: 'shelf' });
                },
              },
              t('ดูทั้งหมด'),
            )
          : null,
      ),
      shelfBody(s),
    );
    watchSeen(el, 'shelf', s.id);
    return el;
  });
  const empty =
    !feed.banners.length && !shelves.length
      ? h(
          'div',
          { class: 'empty' },
          mascot('chase'),
          h('p', null, t('ยังไม่มีคูปองตอนนี้')),
          h('p', { class: 'small' }, t('แวะมาดูใหม่เร็วๆ นี้')),
        )
      : null;

  // render() first: it stops the old screen's timers, and the carousel's
  // timer belongs to this one.
  const searchBar = h(
    'button',
    { class: 'searchbar', type: 'button', onclick: () => searchView() },
    icon('search'),
    h('span', null, t('ค้นหาคูปอง ร้าน หรือสิ่งที่อยากได้')),
  );
  render(topbar(null), h('h1', { class: 'sr-only' }, t('คูปองส่วนลดร้านอาหาร คาเฟ่ และร้านค้า')), searchBar, empty, ...shelves, bottomNav('home'));
  if (feed.banners.length) searchBar.after(bannerCarousel(feed.banners));
}

// ---------------------------------------------------------------------------
// search

const searchCategories = [
  ['', 'ทั้งหมด'],
  ['food', 'อาหาร'],
  ['drink', 'เครื่องดื่ม'],
  ['dessert', 'ขนม'],
  ['beauty', 'ความงาม / สปา'],
  ['fashion', 'แฟชั่น'],
  ['travel', 'ท่องเที่ยว'],
  ['lifestyle', 'ไลฟ์สไตล์'],
  ['other', 'อื่นๆ'],
];

// Recent searches stay on this phone only.
const RECENT = 'recentSearches';
function recentSearches() {
  try {
    const v = JSON.parse(localStorage.getItem(RECENT) ?? '[]');
    return Array.isArray(v) ? v.filter((x) => typeof x === 'string').slice(0, 8) : [];
  } catch {
    return [];
  }
}
function rememberSearch(q) {
  try {
    localStorage.setItem(RECENT, JSON.stringify([q, ...recentSearches().filter((x) => x !== q)].slice(0, 8)));
  } catch {
    /* private mode: no history */
  }
}

// Most people search in Thai: those words are no help to someone who reads another language.
const readable = (word) => lang() === 'th' || !isThai(word);

function resultCard(c, q, searchId = '') {
  const img = safeImage(c.imageUrl);
  const badge = c.claimed
    ? h('span', { class: 'pill' }, icon('check', 'plain'), ' ', t('รับแล้ว'))
    : c.phase === 'upcoming'
      ? h('span', { class: 'pill warn' }, t('เร็วๆ นี้'))
      : h('span', { class: 'pill' }, cardSeats(c));
  const when = c.phase === 'upcoming' ? t('เปิด {date}', { date: fmtDate(c.opensAt) }) : t('ถึง {date}', { date: fmtDate(c.closesAt) });
  return h(
    'button',
    {
      class: 'shelf-card',
      type: 'button',
      onclick: () => {
        if (q) {
          api('/search/click', { method: 'POST', body: { q, campaignId: c.id, searchId } }).catch(() => {});
          state.searchFrom = searchId ? { id: searchId, q, campaignId: c.id } : null;
        }
        openCampaign(c.id, 'search');
      },
    },
    framed(img, 'square', { small: true, loading: 'lazy', decoding: 'async' }),
    h(
      'div',
      { class: 'body' },
      h('div', { class: 'state' }, badge, badgeOne(badgeKit, c.badges)),
      h('div', { class: 'title' }, c.title),
      h('div', { class: 'muted small one' }, c.shopName),
      h('div', { class: 'muted small' }, when),
    ),
  );
}

function searchView() {
  state.again = searchView;
  state.fromHome = false;
  state.fromSearch = false;
  state.fromList = null;
  const input = h('input', {
    type: 'search',
    class: 'search-input',
    placeholder: t('เช่น นวด, กาแฟ, อยากผ่อนคลายหลังเลิกงาน'),
    value: state.search.q,
    maxLength: 100,
    autocomplete: 'off',
    enterKeyHint: 'search',
    'aria-label': t('ค้นหา'),
  });
  const body = h('div', { class: 'stack' });
  let seq = 0; // only the newest answer is shown
  let typing = null;

  const chip = (label, onclick, cls = 'chip') => h('button', { class: cls, type: 'button', onclick }, label);
  const chipRow = h('div', { class: 'chips' });
  function drawChips() {
    chipRow.replaceChildren(
      ...searchCategories.map(([id, label]) =>
        chip(
          t(label),
          () => {
            state.search.category = id;
            drawChips();
            if (input.value.trim() || id) run(input.value);
            else idle();
          },
          `chip${state.search.category === id ? ' on' : ''}`,
        ),
      ),
    );
    // Chosen on the Homepage it may be past the edge of the screen.
    chipRow.querySelector('.on').scrollIntoView({ block: 'nearest', inline: 'center' });
  }

  async function idle() {
    const my = ++seq;
    const recent = recentSearches();
    const parts = [];
    if (recent.length) {
      parts.push(
        h(
          'div',
          { class: 'row-between' },
          h('h2', null, t('ค้นหาล่าสุด')),
          h(
            'button',
            {
              class: 'link small',
              type: 'button',
              onclick: () => {
                localStorage.removeItem(RECENT);
                idle();
              },
            },
            t('ล้าง'),
          ),
        ),
        h('div', { class: 'chips wrap' }, recent.map((q) => chip(q, () => run(q)))),
      );
    }
    body.replaceChildren(...parts);
    try {
      const s = await api('/search/suggest?q=');
      s.queries = s.queries.filter(readable);
      if (my !== seq || !s.queries.length) return;
      body.append(h('h2', null, t('คนค้นหาบ่อย')), h('div', { class: 'chips wrap' }, s.queries.map((q) => chip(q, () => run(q)))));
    } catch {
      /* suggestions are optional */
    }
  }

  async function suggest(v) {
    const my = ++seq;
    let s;
    try {
      s = await api(`/search/suggest?q=${encodeURIComponent(v)}`);
    } catch {
      return;
    }
    if (my !== seq) return;
    const rows = [
      ...s.queries.map((q) =>
        h('button', { class: 'suggest', type: 'button', onclick: () => run(q) }, icon('search'), h('span', null, q)),
      ),
      ...s.campaigns.map((c) =>
        h(
          'button',
          {
            class: 'suggest',
            type: 'button',
            onclick: () => {
              rememberSearch(v.trim());
              api('/search/click', { method: 'POST', body: { q: v, campaignId: c.id } }).catch(() => {});
              state.search.q = v.trim();
              openCampaign(c.id, 'search');
            },
          },
          icon('gift'),
          h('span', null, c.title, h('span', { class: 'muted small' }, ` · ${c.shop}`)),
        ),
      ),
    ];
    body.replaceChildren(
      rows.length ? h('div', { class: 'card flat suggest-list' }, rows) : h('p', { class: 'muted small' }, t('กดค้นหาเพื่อดูผลทั้งหมด')),
    );
  }

  async function run(raw) {
    clearTimeout(typing);
    const q = raw.trim();
    input.value = q;
    input.blur(); // close the keyboard to show the results
    state.search.q = q;
    if (!q && !state.search.category) return idle();
    if (q) rememberSearch(q);
    const my = ++seq;
    body.replaceChildren(spinner());
    let r;
    try {
      const params = new URLSearchParams({ q, category: state.search.category });
      // The last search found nothing a moment ago: this one may be what was meant.
      const miss = state.searchMiss;
      if (q && miss && miss.q !== q && Date.now() - miss.at < 120_000) params.set('prev', miss.q);
      r = await api(`/search?${params}`);
    } catch (x) {
      if (my === seq) body.replaceChildren(h('p', { class: 'err' }, x.message));
      return;
    }
    if (my !== seq) return;
    state.searchMiss = q && !r.items.length ? { q, at: Date.now() } : null;
    const notes = [];
    if (r.keyboard) notes.push(h('p', { class: 'muted small' }, t('ค้นหาเป็น “{q}”', { q: r.keyboard })));
    const words = r.words.filter(readable);
    if (words.length && !r.fallback)
      notes.push(h('p', { class: 'muted small' }, t('รวมคำที่เกี่ยวข้อง: {words}', { words: words.slice(0, 6).join(' · ') })));
    if (r.excluded?.length) notes.push(h('p', { class: 'muted small' }, t('ไม่รวม: {words}', { words: r.excluded.join(' · ') })));
    if (r.soft?.includes('cheap')) notes.push(h('p', { class: 'muted small' }, t('เรียงคูปองส่วนลดขึ้นก่อน')));
    // "แมค": McDonald's or a Mac? One tap searches what was meant.
    for (const a of r.ambiguous ?? [])
      notes.push(
        h(
          'div',
          { class: 'stack' },
          h('p', { class: 'muted small' }, t('“{q}” หมายถึง', { q: a.text })),
          h('div', { class: 'chips wrap' }, a.options.map((o) => chip(o, () => run(o)))),
        ),
      );
    const missing = r.missing ?? [];
    if (missing.length && !r.fallback)
      notes.push(h('p', { class: 'notice' }, `${t('ยังไม่มีคูปองของ “{q}” ตอนนี้', { q: missing.join('”, “') })} · ${t('แสดงร้านแนวเดียวกันแทน')}`));
    if (r.ignored?.length)
      notes.push(h('p', { class: 'notice' }, t('ยังค้นตามราคาไม่ได้ (“{q}”) จึงแสดงทุกราคา', { q: r.ignored.join('”, “') })));
    const grid = (list) => h('div', { class: 'result-grid' }, list.map((c) => resultCard(c, r.fallback ? '' : q, r.searchId)));
    const related = r.related ?? [];
    if (r.fallback) {
      body.replaceChildren(
        ...notes,
        h(
          'div',
          { class: 'empty' },
          mascot('search'),
          h(
            'p',
            null,
            // A brand we know, with no campaign: say it by its name.
            missing.length
              ? t('ยังไม่มีคูปองของ “{q}” ตอนนี้', { q: missing.join('”, “') })
              : q
                ? t('ไม่พบคูปองสำหรับ “{q}”', { q })
                : t('ไม่พบคูปองในหมวดนี้'),
          ),
          r.items.length ? h('p', { class: 'small' }, t('ลองคำอื่น หรือดูคูปองยอดนิยมด้านล่าง')) : null,
        ),
        ...(r.items.length ? [h('h2', null, t('คูปองยอดนิยม')), grid(r.items)] : []),
      );
      return;
    }
    const parts = [...notes];
    if (r.browse) {
      const label = searchCategories.find(([id]) => id === r.browse)?.[1] ?? '';
      parts.push(h('h2', null, label ? t('แนะนำ {category} ยอดนิยม', { category: t(label) }) : t('คูปองยอดนิยม')));
    }
    if (r.items.length) parts.push(grid(r.items));
    else if (related.length && !missing.length)
      parts.push(h('div', { class: 'empty compact' }, h('p', null, q ? t('ไม่พบคูปองที่ตรงกับ “{q}”', { q }) : t('ไม่พบคูปองในหมวดนี้'))));
    else if (!related.length) parts.push(h('div', { class: 'empty' }, mascot('search'), h('p', null, t('ยังไม่มีคูปองในหมวดนี้'))));
    if (related.length)
      parts.push(h('h2', { class: 'related-head' }, missing.length ? t('ร้านแนวเดียวกัน') : t('ที่ใกล้เคียง')), grid(related));
    body.replaceChildren(...parts);
  }

  input.addEventListener('input', () => {
    clearTimeout(typing);
    const v = input.value;
    typing = setTimeout(() => (v.trim() ? suggest(v) : idle()), 250);
  });
  const form = h(
    'form',
    {
      class: 'searchbox',
      role: 'search',
      onsubmit: (e) => {
        e.preventDefault();
        run(input.value);
      },
    },
    icon('search'),
    input,
  );

  render(topbar({ label: t('‹ หน้าแรก'), fn: homeView }), h('h1', { class: 'sr-only' }, t('ค้นหา')), form, chipRow, body, bottomNav('search'));
  drawChips();
  if (state.search.q || state.search.category) run(state.search.q);
  else {
    idle();
    input.focus();
  }
}

// A shop joining (?shop=invitation): its own file, loaded when opened.
function openShop() {
  state.again = openShop;
  const switchPhone = () => ((state.start = { shop: true }), logout()); // back here once signed in
  const kit = { h, render, sheet, spinner, api, errorView, topbar, icon, busy, framed, state, homeView, switchPhone };
  return import('./shop.js').then((m) => m.shopView(kit)).catch(errorView);
}

function route() {
  if (!state.user) return phoneView();
  const next = state.next;
  state.next = null;
  if (next) return next();
  if (state.campaignId) return campaignView();
  const to = state.start;
  state.start = null;
  if (state.door) return shopPage(state.door);
  if (to?.shop) return openShop();
  if (to?.wallet) return walletView();
  if (to?.near) return nearAnswer() === '1' ? nearView() : (homeView(), settingsMenu({ highlightNear: true }));
  if (to?.series) return listView({ series: to.series, source: 'link' });
  return homeView();
}

// ---------------------------------------------------------------------------

async function boot() {
  showLang();
  const texts = loadTexts(); // while signing in
  // LINE opens the page with the address in liff.state first; liff.init() puts it in place.
  const door = () => doorOf(location.pathname) ?? doorOf(new URLSearchParams(location.search).get('liff.state'));
  state.door = door();
  try {
    if (LIFF_ID) {
      liff = (await import('@line/liff')).default;
      await liff.init({ liffId: LIFF_ID });
      if (!liff.isLoggedIn()) {
        liff.login({ redirectUri: location.href });
        return;
      }
    }
    const link = new URLSearchParams(location.search);
    state.door = door() ?? state.door;
    state.campaignId = link.get('c');
    state.start = { near: link.has('near'), series: link.get('s'), wallet: link.has('wallet'), shop: link.has('shop') };
    state.shopInvite = link.get('shop') || '';
    state.linkCampaign = state.campaignId;
    state.guest = (WEB && !!state.campaignId) || !!state.door;
    state.loginId = sessionStorage.getItem('login') || '';
    if (!state.loginId) newLoginId();
    state.config = await api('/auth/config', { retry: false }).catch(() => ({}));
    await texts;
    // Bot check: solved in the background while the person reads the page. It
    // may cover the screen, so not over a coupon someone is only looking at:
    // for them it starts with the sign-in (phoneView).
    state.checkHuman = () => startHuman(state.config.turnstileSiteKey ?? '', (token) => api('/human', { method: 'POST', body: { token } }));
    if (!state.guest) state.checkHuman();
    if (await login()) started();
  } catch (e) {
    errorView(e);
  }
}

boot();
