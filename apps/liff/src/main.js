// LIFF flow: LINE login -> verify phone (OTP) -> campaign -> queue -> result -> my rights.
//
// The browser is never trusted with identity: it sends LINE's ID token to the
// API, which verifies it with LINE and returns the platform's own session.
// Every screen is built with DOM nodes and textContent (no innerHTML), so
// campaign text can never inject markup.
import liff from '@line/liff';
import qrcode from 'qrcode-generator';
import JsBarcode from 'jsbarcode';
import { startHuman, withHuman } from './human.js';
import './style.css';

const LIFF_ID = import.meta.env.VITE_LIFF_ID;
const app = document.getElementById('app');

const state = {
  token: null,
  user: null, // { name, picture, phoneVerified }
  campaignId: null,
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
  app.classList.remove('staff-open');
  const seq = ++viewSeq;
  app.replaceChildren(...nodes.flat().filter((n) => n != null && n !== false));
  window.scrollTo(0, 0);
  return () => seq === viewSeq;
}
const later = (ms, fn) => timers.push(setTimeout(fn, ms));
const every = (ms, fn) => timers.push(setInterval(fn, ms));

function busy(btn, on, label) {
  if (on) {
    btn.dataset.label = btn.textContent;
    btn.textContent = label ?? 'กรุณารอสักครู่…';
  } else if (btn.dataset.label) {
    btn.textContent = btn.dataset.label;
  }
  btn.disabled = on;
}

const spinner = () => h('div', { class: 'center' }, h('div', { class: 'spinner', role: 'status' }));
const fmtDate = (s) =>
  new Intl.DateTimeFormat('th-TH', { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(s));
const fmtNum = (n) => Number(n).toLocaleString('th-TH');
const serverNow = () => Date.now() + state.clockOffset;

function fmtCountdown(ms) {
  const s = Math.max(0, Math.floor(ms / 1000));
  const d = Math.floor(s / 86400);
  const pad = (n) => String(n).padStart(2, '0');
  const hms = `${pad(Math.floor((s % 86400) / 3600))}:${pad(Math.floor((s % 3600) / 60))}:${pad(s % 60)}`;
  return d > 0 ? `${d} วัน ${hms}` : hms;
}

function safeImage(url) {
  try {
    return new URL(url).protocol === 'https:' ? url : null;
  } catch {
    return null;
  }
}

// ---------------------------------------------------------------------------
// API

class ApiError extends Error {
  constructor(status, body) {
    super(body?.message || 'ระบบขัดข้อง ลองใหม่อีกครั้ง');
    this.status = status;
    this.code = body?.error;
    this.extra = body?.extra;
  }
}

async function api(path, { method = 'GET', body, retry = true } = {}) {
  const headers = {};
  if (state.token) headers.Authorization = `Bearer ${state.token}`;
  if (body) headers['Content-Type'] = 'application/json';
  let res;
  try {
    res = await fetch(`/v1${path}`, { method, headers, body: body ? JSON.stringify(body) : undefined });
  } catch {
    throw new ApiError(0, { error: 'network', message: 'เชื่อมต่อไม่ได้ ตรวจสอบอินเทอร์เน็ตแล้วลองใหม่' });
  }
  const data = await res.json().catch(() => null);
  if (res.status === 401 && retry && path !== '/auth/line') {
    await login(); // session expired: sign in again once, then retry
    return api(path, { method, body, retry: false });
  }
  if (!res.ok) throw new ApiError(res.status, data);
  return data;
}

function setSession(s) {
  state.token = s.token;
  state.user = s.user;
  if (s.turnstileSiteKey !== undefined) state.turnstileSiteKey = s.turnstileSiteKey;
}

function devIdToken() {
  // Local testing without LINE (the API accepts this only with AUTH_DEV_BYPASS).
  const params = new URLSearchParams(location.search);
  let id = params.get('dev') || localStorage.getItem('devUser');
  if (!id) id = `U${crypto.randomUUID().replaceAll('-', '')}`;
  localStorage.setItem('devUser', id);
  return `dev:${id}`;
}

async function login() {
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
  try {
    setSession(await api('/auth/line', { method: 'POST', body: { idToken }, retry: false }));
  } catch (e) {
    // An old ID token outside LINE: sign in again to get a fresh one.
    if (e.code === 'invalid_id_token' && LIFF_ID && !liff.isInClient()) {
      liff.logout();
      liff.login({ redirectUri: location.href });
      return new Promise(() => {});
    }
    throw e;
  }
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
      pic ? h('img', { class: 'avatar', src: pic, alt: '' }) : h('div', { class: 'avatar' }),
      h('span', { class: 'name' }, u.name || ''),
    ),
    action ? h('button', { class: 'link', type: 'button', onclick: action.fn }, action.label) : null,
  );
}

const walletLink = () => ({ label: 'สิทธิ์ของฉัน', fn: walletView });
const campaignLink = () => (state.campaignId ? { label: '‹ กลับ', fn: campaignView } : null);

function errorView(e) {
  render(
    h(
      'div',
      { class: 'center' },
      h(
        'div',
        { class: 'stack' },
        h('div', { class: 'icon no' }, '!'),
        h('h2', null, 'เกิดข้อผิดพลาด'),
        h('p', { class: 'muted' }, e?.message || String(e)),
        h('button', { class: 'btn secondary', type: 'button', onclick: () => location.reload() }, 'ลองใหม่'),
      ),
    ),
  );
}

function phoneView(prefill = '') {
  const input = h('input', {
    type: 'tel',
    inputmode: 'numeric',
    autocomplete: 'tel-national',
    placeholder: '08X-XXX-XXXX',
    maxLength: 13,
    value: prefill,
    required: true,
  });
  const consent = h('input', { type: 'checkbox' });
  const err = h('p', { class: 'err' });
  const btn = h('button', { class: 'btn', type: 'submit' }, 'ขอรหัส OTP');

  async function submit(e) {
    e.preventDefault();
    err.textContent = '';
    if (!consent.checked) {
      err.textContent = 'กรุณายอมรับเงื่อนไขการใช้เบอร์โทรศัพท์ก่อน';
      return;
    }
    busy(btn, true, 'กำลังส่งรหัส…');
    try {
      const r = await withHuman(() => api('/phone/otp', { method: 'POST', body: { phone: input.value, consent: true } }));
      otpView(input.value, r);
    } catch (x) {
      busy(btn, false);
      if (x.code === 'otp_cooldown') {
        // A code was sent less than a minute ago: go enter it.
        return otpView(input.value, { resendIn: x.extra?.retryAfter ?? 60 });
      }
      err.textContent = x.message;
    }
  }

  render(
    topbar(null),
    h(
      'div',
      { class: 'card stack' },
      h('div', null, h('h1', null, 'ยืนยันเบอร์โทรศัพท์'), h('p', { class: 'muted' }, 'ยืนยันครั้งเดียว ใช้รับสิทธิ์ได้ทุกแคมเปญ และป้องกันการรับสิทธิ์ซ้ำ')),
      h(
        'form',
        { class: 'stack', onsubmit: submit, novalidate: true },
        h('label', { class: 'field' }, 'เบอร์มือถือ', input),
        h(
          'label',
          { class: 'check' },
          consent,
          h('span', null, 'ยินยอมให้เก็บและใช้เบอร์โทรศัพท์เพื่อยืนยันตัวตนและป้องกันการรับสิทธิ์ซ้ำ ตาม พ.ร.บ. คุ้มครองข้อมูลส่วนบุคคล'),
        ),
        err,
        btn,
      ),
    ),
  );
  input.focus();
}

function otpView(phoneInput, r) {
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
  const btn = h('button', { class: 'btn', type: 'submit' }, 'ยืนยัน');
  const sentText = (x, again) =>
    `ส่งรหัส${again ? 'ใหม่' : ''}ไปที่ ${x.sentTo} แล้ว` + (x.ref ? ` (Ref: ${x.ref})` : '');
  const sentTo = h('p', { class: 'muted' }, r.sentTo ? sentText(r) : 'กรอกรหัสล่าสุดที่ได้รับทาง SMS');
  const resend = h('button', { class: 'link', type: 'button', disabled: true });

  let left = r.resendIn ?? 60;
  const tick = () => {
    if (left > 0) {
      resend.disabled = true;
      resend.textContent = `ขอรหัสใหม่ได้ใน ${left} วินาที`;
      left -= 1;
    } else {
      resend.disabled = false;
      resend.textContent = 'ขอรหัสใหม่';
    }
  };

  resend.onclick = async () => {
    resend.disabled = true;
    err.textContent = '';
    try {
      const r2 = await withHuman(() => api('/phone/otp', { method: 'POST', body: { phone: phoneInput, consent: true } }));
      sentTo.textContent = sentText(r2, true);
      input.value = '';
      left = r2.resendIn;
    } catch (x) {
      err.textContent = x.message;
      if (x.extra?.retryAfter) left = x.extra.retryAfter;
    }
    tick();
  };

  async function submit(e) {
    e.preventDefault();
    const code = input.value.replace(/\D/g, '');
    if (!code) return;
    err.textContent = '';
    busy(btn, true, 'กำลังตรวจสอบ…');
    try {
      setSession(await api('/phone/verify', { method: 'POST', body: { code } }));
      route();
    } catch (x) {
      busy(btn, false);
      err.textContent =
        x.code === 'otp_wrong' && x.extra?.triesLeft != null
          ? `${x.message} (เหลือ ${x.extra.triesLeft} ครั้ง)`
          : x.message;
      input.select();
    }
  }

  render(
    topbar({ label: 'เปลี่ยนเบอร์', fn: () => phoneView(phoneInput) }),
    h(
      'form',
      { class: 'card stack', onsubmit: submit, novalidate: true },
      h('div', null, h('h1', null, 'กรอกรหัส OTP'), sentTo),
      input,
      err,
      btn,
      h('div', { class: 'center' }, resend),
    ),
  );
  tick();
  every(1000, tick);
  input.focus();
}

async function campaignView() {
  const alive = render(topbar(walletLink()), spinner());
  let c;
  try {
    c = await api(`/campaigns/${encodeURIComponent(state.campaignId)}`);
  } catch (x) {
    return alive() && errorView(x);
  }
  if (!alive()) return;
  state.clockOffset = Date.parse(c.now) - Date.now();

  if (c.me?.status === 'queued') return queueView(c, c.me);
  if (c.me?.status) return resultView(c, c.me);

  const taken = c.capacity - c.remaining;
  const pct = c.capacity ? Math.min(100, (taken / c.capacity) * 100) : 0;
  const img = safeImage(c.imageUrl);
  const btn = h('button', { class: 'btn big', type: 'button', disabled: c.phase !== 'open' });
  const err = h('p', { class: 'err' });
  const countdown = h('div', { class: 'countdown' });

  const pills = {
    upcoming: h('span', { class: 'pill warn' }, 'เร็วๆ นี้'),
    open: h('span', { class: 'pill' }, 'เปิดรับสิทธิ์'),
    full: h('span', { class: 'pill off' }, 'เต็มแล้ว'),
    closed: h('span', { class: 'pill off' }, 'ปิดแล้ว'),
  };
  btn.textContent = {
    upcoming: 'ยังไม่เปิดรับสิทธิ์',
    open: 'รับสิทธิ์',
    full: 'สิทธิ์เต็มแล้ว',
    closed: 'ปิดรับสิทธิ์แล้ว',
  }[c.phase];

  btn.onclick = async () => {
    err.textContent = '';
    busy(btn, true, 'กำลังเข้าคิว…');
    try {
      const st = await withHuman(() => api(`/campaigns/${encodeURIComponent(c.id)}/claim`, { method: 'POST' }));
      if (st.status === 'queued') queueView(c, st);
      else resultView(c, st);
    } catch (x) {
      if (x.code === 'phone_required') return phoneView();
      busy(btn, false);
      err.textContent = x.message;
    }
  };

  const opensAt = Date.parse(c.opensAt);
  const opening =
    c.phase === 'upcoming'
      ? h('div', { class: 'stack' }, h('p', { class: 'muted', style: 'text-align:center' }, 'เปิดรับสิทธิ์ใน'), countdown)
      : null;
  const tick = () => {
    const ms = opensAt - serverNow();
    if (ms > 0) return void (countdown.textContent = fmtCountdown(ms));
    opening.replaceChildren(h('p', { class: 'muted', style: 'text-align:center' }, 'เปิดรับสิทธิ์แล้ว'));
    btn.disabled = false;
    btn.textContent = 'รับสิทธิ์';
    timers.forEach((t) => clearTimeout(t));
  };

  render(
    topbar(walletLink()),
    img ? h('img', { class: 'hero', src: img, alt: '' }) : null,
    h(
      'section',
      { class: 'card stack' },
      h('div', null, pills[c.phase], h('h1', { style: 'margin-top:8px' }, c.title)),
      c.description ? h('p', { class: 'desc muted' }, c.description) : null,
      h(
        'div',
        { class: 'stack', style: 'gap:6px' },
        h('div', { class: 'row' }, h('strong', null, `เหลือ ${fmtNum(c.remaining)} สิทธิ์`), h('span', { class: 'muted small' }, `จาก ${fmtNum(c.capacity)}`)),
        h('div', { class: 'meter' }, h('span', { style: `width:${pct}%` })),
      ),
      h('p', { class: 'muted small' }, `เปิด ${fmtDate(c.opensAt)} · ปิด ${fmtDate(c.closesAt)}`),
    ),
    opening,
    btn,
    err,
    h('p', { class: 'muted small', style: 'text-align:center' }, 'ระบบจัดลำดับตามเวลาที่กด 1 บัญชี LINE รับได้ 1 สิทธิ์'),
  );
  if (opening) {
    tick();
    every(1000, tick);
  }
}

function queueView(c, st) {
  const ahead = h('p', { class: 'muted' });
  const bar = h('span', { style: 'width:0%' });
  const update = (s) => {
    const before = Math.max(s.queueNo - s.processed - 1, 0);
    ahead.textContent =
      before > 0 ? `มีคิวก่อนหน้าคุณอีก ${fmtNum(before)} คิว` : 'ถึงคิวของคุณแล้ว กำลังยืนยันสิทธิ์…';
    bar.style.width = `${Math.min(100, (s.processed / Math.max(s.queueNo, 1)) * 100)}%`;
  };

  const alive = render(
    topbar(null),
    h(
      'div',
      { class: 'center' },
      h(
        'div',
        { class: 'card stack', style: 'width:100%' },
        h('p', { class: 'muted' }, c.title),
        h('p', null, 'คิวของคุณ'),
        h('div', { class: 'big-number' }, fmtNum(st.queueNo)),
        h('div', { class: 'meter' }, bar),
        ahead,
        h('p', { class: 'small muted pulse' }, 'กรุณาอย่าปิดหน้านี้ ระบบกำลังจัดสรรสิทธิ์ตามลำดับคิว'),
      ),
    ),
  );
  update(st);

  const poll = async () => {
    try {
      const s = await api(`/campaigns/${encodeURIComponent(c.id)}/status`);
      if (!alive()) return;
      if (s.status && s.status !== 'queued') return resultView(c, s);
      if (s.queueNo) update(s);
    } catch {
      // keep polling through brief network trouble
    }
    if (alive()) later(1200 + Math.random() * 800, poll); // jitter spreads the load
  };
  later(800, poll);
}

function resultView(c, st) {
  const granted = st.status === 'granted';
  const close = LIFF_ID && liff.isInClient()
    ? h('button', { class: 'btn secondary', type: 'button', onclick: () => liff.closeWindow() }, 'ปิดหน้านี้')
    : null;
  render(
    topbar(null),
    h(
      'div',
      { class: 'center' },
      h(
        'div',
        { class: 'card stack', style: 'width:100%' },
        h('div', { class: `icon ${granted ? 'ok' : 'no'}` }, granted ? '✓' : '✕'),
        h('h1', null, granted ? 'รับสิทธิ์สำเร็จ' : st.status === 'full' ? 'สิทธิ์เต็มแล้ว' : 'ไม่สามารถรับสิทธิ์ได้'),
        h('p', { class: 'muted' }, c.title),
        granted && st.queueNo ? h('p', null, `คิวที่ ${fmtNum(st.queueNo)}`) : null,
        granted
          ? h('p', { class: 'notice' }, 'สิทธิ์ถูกเก็บไว้ใน "สิทธิ์ของฉัน" แล้ว ใช้สิทธิ์โดยเปิดหน้านั้นให้พนักงานที่ร้านกดยืนยัน')
          : h('p', { class: 'muted small' }, 'ขออภัย สิทธิ์ถูกรับครบตามจำนวนแล้ว ติดตามแคมเปญถัดไปได้เร็วๆ นี้'),
        h('button', { class: granted ? 'btn' : 'btn secondary', type: 'button', onclick: walletView }, 'ดูสิทธิ์ของฉัน'),
        close,
      ),
    ),
  );
}

const couponPill = {
  ready: () => h('span', { class: 'pill' }, 'พร้อมใช้'),
  used: () => h('span', { class: 'pill off' }, 'ใช้แล้ว'),
  expired: () => h('span', { class: 'pill off' }, 'หมดอายุ'),
};

async function walletView() {
  const alive = render(topbar(campaignLink()), spinner());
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
            ? `ใช้เมื่อ ${fmtDate(it.redeemedAt)}`
            : it.state === 'expired'
              ? `หมดอายุ ${fmtDate(it.expiresAt)}`
              : `ใช้ได้ถึง ${fmtDate(it.expiresAt)}`;
        return h(
          'button',
          { class: `ticket ${it.state}`, type: 'button', onclick: () => couponView(it) },
          img ? h('img', { src: img, alt: '' }) : h('div', { class: 'ph' }, '🎟'),
          h(
            'div',
            { class: 'body' },
            h('div', { class: 'title' }, it.title),
            h('div', { class: 'muted small' }, it.shopName),
            h('div', { class: 'muted small' }, sub),
          ),
          couponPill[it.state](),
        );
      })
    : [h('div', { class: 'empty' }, h('div', { style: 'font-size:2.5rem' }, '🎟'), h('p', null, 'ยังไม่มีสิทธิ์'), h('p', { class: 'small' }, 'สิทธิ์ที่รับได้จะแสดงที่นี่'))];

  render(topbar(campaignLink()), h('h1', null, 'สิทธิ์ของฉัน'), ...list);
}

function fmtAgo(iso) {
  const min = Math.floor((Date.now() - Date.parse(iso)) / 60000);
  if (min < 1) return 'เมื่อสักครู่';
  if (min < 60) return `${min} นาทีที่แล้ว`;
  if (min < 1440) return `${Math.floor(min / 60)} ชั่วโมงที่แล้ว`;
  return `${Math.floor(min / 1440)} วันที่แล้ว`;
}
const fmtClock = () =>
  new Intl.DateTimeFormat('th-TH', { hour: '2-digit', minute: '2-digit', second: '2-digit' }).format(new Date());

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
  const copy = h('button', { class: 'btn secondary copy', type: 'button' }, 'คัดลอก');
  copy.onclick = async () => {
    const ok = await copyText(code);
    copied.textContent = ok ? 'คัดลอกแล้ว' : 'คัดลอกไม่ได้ กดค้างที่รหัสเพื่อคัดลอก';
    later(2000, () => (copied.textContent = ''));
  };

  if (kinds.length) show(kinds.includes(codeMode) ? codeMode : kinds[0]);
  return h(
    'section',
    { class: 'card stack code-card' },
    kinds.length > 1 ? tabs : null,
    kinds.length ? visual : null,
    h('div', { class: 'muted small' }, 'รหัสคูปอง'),
    h('div', { class: 'code-row' }, h('span', { class: 'code-text' }, groupCode(code, source)), copy),
    copied,
  );
}

// One coupon. Ready: staff confirm with the shop's code. Used: a stamp with
// the time it was used and a running clock, so staff can tell it from a screenshot.
function couponView(it) {
  const img = safeImage(it.imageUrl);
  const head = [
    img ? h('img', { class: 'hero', src: img, alt: '' }) : null,
    h(
      'section',
      { class: 'card stack' },
      h('div', null, couponPill[it.state](), h('h1', { style: 'margin-top:8px' }, it.title)),
      h('p', { class: 'muted' }, it.shopName),
      h('p', { class: 'muted small' }, `คิวที่ ${fmtNum(it.queueNo)} · รับเมื่อ ${fmtDate(it.claimedAt)}`),
    ),
  ];
  const back = { label: '‹ สิทธิ์ของฉัน', fn: walletView };

  if (it.state === 'used') {
    const ago = h('p', { class: 'muted' }, fmtAgo(it.redeemedAt));
    const clock = h('p', { class: 'clock' });
    const tick = () => {
      ago.textContent = fmtAgo(it.redeemedAt);
      clock.textContent = `เวลาขณะนี้ ${fmtClock()}`;
    };
    render(
      topbar(back),
      ...head,
      h(
        'section',
        { class: 'card stack', style: 'text-align:center' },
        h('div', { class: 'stamp' }, h('span', null, 'ใช้แล้ว')),
        h('p', null, h('strong', null, `ใช้เมื่อ ${fmtDate(it.redeemedAt)}`)),
        ago,
        clock,
        it.code ? h('p', { class: 'muted small' }, `รหัสคูปอง ${groupCode(it.code, it.codeMode)}`) : null,
      ),
    );
    tick();
    every(1000, tick);
    return;
  }

  if (it.state === 'expired') {
    render(
      topbar(back),
      ...head,
      h('p', { class: 'notice' }, `สิทธิ์นี้หมดอายุเมื่อ ${fmtDate(it.expiresAt)}`),
    );
    return;
  }

  const input = h('input', {
    type: 'text',
    class: 'redeem',
    autocomplete: 'off',
    autocapitalize: 'off',
    autocorrect: 'off',
    maxLength: 32,
    placeholder: 'รหัสร้าน',
  });
  input.spellcheck = false; // h() skips false values
  const err = h('p', { class: 'err' });
  const confirm = h('button', { class: 'btn', type: 'submit' }, 'ยืนยันใช้สิทธิ์');
  const form = h(
    'form',
    { class: 'card stack staff', hidden: true, novalidate: true },
    h('h2', null, 'สำหรับพนักงาน'),
    h('p', { class: 'muted small' }, 'กรอกรหัสร้านเพื่อยืนยัน เมื่อยืนยันแล้วสิทธิ์จะถูกใช้ทันทีและย้อนกลับไม่ได้'),
    input,
    err,
    confirm,
  );
  const open = h('button', { class: 'btn big', type: 'button' }, 'ให้พนักงานกดยืนยันการใช้สิทธิ์');
  open.onclick = () => {
    open.hidden = true;
    form.hidden = false;
    // Room below the form, so it can sit mid-screen even at the end of the page.
    app.classList.add('staff-open');
    input.focus({ preventScroll: true }); // in the tap itself, so the keyboard opens on iOS
    form.scrollIntoView({ block: 'center', behavior: 'smooth' });

    // The keyboard then slides up and fires a resize every frame. Scrolling on
    // each one makes the page jerk, so wait until it has settled and correct
    // once, only if the form is not fully in the part of the screen left.
    const vv = window.visualViewport;
    const settle = () => {
      if (!form.isConnected) return;
      const top = vv ? vv.offsetTop : 0;
      const height = vv ? vv.height : innerHeight;
      const r = form.getBoundingClientRect();
      if (r.top >= top && r.bottom <= top + height) return;
      window.scrollBy({ top: (r.top + r.bottom) / 2 - (top + height / 2), behavior: 'smooth' });
    };
    if (vv) {
      let t = 0;
      const onResize = () => {
        clearTimeout(t);
        t = setTimeout(() => {
          vv.removeEventListener('resize', onResize);
          settle();
        }, 150);
      };
      vv.addEventListener('resize', onResize);
      setTimeout(() => vv.removeEventListener('resize', onResize), 3000);
    }
  };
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
      err.textContent = x.message;
      input.select();
    }
  };

  render(
    topbar(back),
    ...head,
    h('p', { class: 'muted', style: 'text-align:center' }, `ใช้ได้ถึง ${fmtDate(it.expiresAt)}`),
    it.code ? codeCard(it.code, it.codeDisplay, it.codeMode) : null,
    h('p', { class: 'notice' }, 'แสดงหน้านี้ที่ร้าน ให้พนักงานสแกนหรือกรอกรหัส แล้วให้พนักงานเป็นคนกดยืนยัน'),
    open,
    form,
  );
}

function route() {
  if (!state.user.phoneVerified) return phoneView();
  if (state.campaignId) return campaignView();
  return walletView();
}

// ---------------------------------------------------------------------------

async function boot() {
  try {
    if (LIFF_ID) {
      await liff.init({ liffId: LIFF_ID });
      if (!liff.isLoggedIn()) {
        liff.login({ redirectUri: location.href });
        return;
      }
    }
    state.campaignId = new URLSearchParams(location.search).get('c');
    await login();
    // Bot check: solved in the background while the person reads the page.
    startHuman(state.turnstileSiteKey ?? '', (token) => api('/human', { method: 'POST', body: { token } }));
    route();
  } catch (e) {
    errorView(e);
  }
}

boot();
