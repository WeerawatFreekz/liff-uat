// Bot check (Cloudflare Turnstile) for sending an OTP and claiming a seat.
//
// The widget lives outside #app, so it survives screen changes and keeps
// renewing its token while the page is open (tokens last 5 minutes). Each new
// token is exchanged at POST /v1/human for a 30-minute "human pass", so when a
// campaign opens, pressing the button needs no challenge at that moment.
// Mode "interaction-only": nothing is shown unless Cloudflare needs a tap.

const SCRIPT = 'https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit';
const WAIT_MS = 25_000;

let siteKey = '';
let exchange = null; // (token) => Promise<{validFor}>
let box = null;
let slot = null;
let widgetId = null;
let mounting = null; // Promise while the script loads / the widget renders
let passUntil = 0;
let fatal = ''; // set when the check can never work (script blocked, device unsupported)
let lastError = '';
let waiters = [];

function settle() {
  const ok = Date.now() < passUntil;
  if (!ok && !fatal) return;
  for (const w of waiters) ok ? w.resolve() : w.reject(new Error(fatal));
  waiters = [];
}

function loadScript() {
  if (window.turnstile) return Promise.resolve();
  return new Promise((resolve, reject) => {
    const s = document.createElement('script');
    s.src = SCRIPT;
    s.async = true;
    s.onload = () => resolve();
    s.onerror = () => {
      s.remove();
      reject(new Error('โหลดระบบตรวจสอบไม่ได้ ตรวจสอบอินเทอร์เน็ตแล้วลองใหม่'));
    };
    document.head.append(s);
  });
}

async function onToken(token) {
  try {
    const r = await exchange(token);
    passUntil = Date.now() + Math.max(r.validFor - 60, 30) * 1000; // renew a minute early
    lastError = '';
  } catch (e) {
    lastError = e.message;
    window.turnstile?.reset(widgetId); // try again with a fresh token
  }
  settle();
}

function mount() {
  if (widgetId != null) return Promise.resolve();
  if (mounting) return mounting;
  fatal = '';
  mounting = loadScript()
    .then(() => {
      widgetId = window.turnstile.render(slot, {
        sitekey: siteKey,
        action: 'liff',
        appearance: 'interaction-only',
        size: 'flexible',
        language: 'th',
        'refresh-expired': 'auto',
        callback: onToken,
        'before-interactive-callback': () => (box.hidden = false),
        'after-interactive-callback': () => (box.hidden = true),
        'error-callback': (code) => {
          lastError = `ยืนยันไม่สำเร็จ (${code}) กรุณาลองใหม่`; // Turnstile retries by itself
        },
        'unsupported-callback': () => {
          fatal = 'อุปกรณ์นี้ไม่รองรับการยืนยัน กรุณาอัปเดตแอป LINE แล้วลองใหม่';
          settle();
        },
      });
    })
    .catch((e) => {
      fatal = e.message;
      settle();
    })
    .finally(() => (mounting = null));
  return mounting;
}

// startHuman sets up the check and solves the first challenge in the background.
// key "" = the server has the bot check off.
export function startHuman(key, exchangeToken) {
  siteKey = key;
  exchange = exchangeToken;
  if (!siteKey || box) return;
  box = document.createElement('div');
  box.className = 'human';
  box.hidden = true;
  const title = document.createElement('p');
  title.textContent = 'กรุณายืนยันว่าไม่ใช่บอท';
  slot = document.createElement('div');
  box.append(title, slot);
  document.body.append(box);
  mount();
}

// ensureHuman resolves once there is a valid human pass (at once when the
// bot check is off) and rejects with a message to show if it can't be had.
export function ensureHuman() {
  if (!siteKey || Date.now() < passUntil) return Promise.resolve();
  if (widgetId == null) mount(); // e.g. the script failed to load before: try again
  return new Promise((resolve, reject) => {
    const w = { resolve, reject };
    waiters.push(w);
    setTimeout(() => {
      if (!waiters.includes(w)) return;
      waiters = waiters.filter((x) => x !== w);
      reject(new Error(lastError || 'ยืนยันว่าไม่ใช่บอทไม่สำเร็จ กรุณาลองใหม่'));
    }, WAIT_MS);
  });
}

// withHuman runs fn after the check, and once more if the server says the
// pass is gone (expired or lost), after getting a fresh one.
export async function withHuman(fn) {
  await ensureHuman();
  try {
    return await fn();
  } catch (x) {
    if (x.code !== 'human_required' || !siteKey) throw x;
    passUntil = 0;
    window.turnstile?.reset(widgetId);
    await ensureHuman();
    return fn();
  }
}
