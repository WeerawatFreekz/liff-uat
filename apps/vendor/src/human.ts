// Bot check (Cloudflare Turnstile) before an SMS is sent, as on the
// customers' web page: each token is traded at POST /v1/human for a short
// "human pass". Nothing shows unless Cloudflare needs a tap.

const SCRIPT = 'https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit';
const WAIT_MS = 25_000;

interface Turnstile {
  render(el: HTMLElement, opts: Record<string, unknown>): string;
  reset(id?: string | null): void;
}
declare global {
  interface Window {
    turnstile?: Turnstile;
  }
}

let siteKey = '';
let exchange: (token: string) => Promise<{ validFor: number }> = async () => ({ validFor: 0 });
let box: HTMLDivElement | null = null;
let slot: HTMLDivElement | null = null;
let widgetId: string | null = null;
let mounting: Promise<void> | null = null;
let passUntil = 0;
let fatal = '';
let lastError = '';
let waiters: { resolve: () => void; reject: (e: Error) => void }[] = [];

function settle() {
  const ok = Date.now() < passUntil;
  if (!ok && !fatal) return;
  for (const w of waiters) {
    if (ok) w.resolve();
    else w.reject(new Error(fatal));
  }
  waiters = [];
}

function loadScript(): Promise<void> {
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

async function onToken(token: string) {
  try {
    const r = await exchange(token);
    passUntil = Date.now() + Math.max(r.validFor - 60, 30) * 1000;
    lastError = '';
  } catch (e) {
    lastError = (e as Error).message;
    window.turnstile?.reset(widgetId);
  }
  settle();
}

function block(on: boolean) {
  if (!box) return;
  box.hidden = !on;
  const app = document.getElementById('root');
  if (app) app.inert = on;
  if (on) box.focus();
}

function mount(): Promise<void> {
  if (widgetId != null) return Promise.resolve();
  if (mounting) return mounting;
  fatal = '';
  mounting = loadScript()
    .then(() => {
      widgetId = window.turnstile!.render(slot!, {
        sitekey: siteKey,
        action: 'liff',
        appearance: 'interaction-only',
        size: 'flexible',
        language: 'th',
        'refresh-expired': 'auto',
        callback: onToken,
        'before-interactive-callback': () => block(true),
        'after-interactive-callback': () => block(false),
        'error-callback': (code: string) => {
          lastError = `ยืนยันไม่สำเร็จ กรุณาลองใหม่ (${code})`;
        },
        'unsupported-callback': () => {
          fatal = 'เบราว์เซอร์นี้ไม่รองรับการยืนยัน กรุณาอัปเดตเบราว์เซอร์แล้วลองใหม่';
          settle();
        },
      });
    })
    .catch((e: Error) => {
      fatal = e.message;
      settle();
    })
    .finally(() => (mounting = null));
  return mounting;
}

export function startHuman(key: string, exchangeToken: (token: string) => Promise<{ validFor: number }>) {
  siteKey = key;
  exchange = exchangeToken;
  if (!siteKey || box) return;
  box = document.createElement('div');
  box.className = 'human';
  box.hidden = true;
  box.tabIndex = -1;
  box.setAttribute('role', 'dialog');
  box.setAttribute('aria-modal', 'true');
  box.setAttribute('aria-label', 'กรุณายืนยันว่าไม่ใช่บอท');
  const card = document.createElement('div');
  card.className = 'human-card';
  const title = document.createElement('p');
  title.textContent = 'กรุณายืนยันว่าไม่ใช่บอท';
  slot = document.createElement('div');
  card.append(title, slot);
  box.append(card);
  document.body.append(box);
  void mount();
}

function ensureHuman(): Promise<void> {
  if (!siteKey || Date.now() < passUntil) return Promise.resolve();
  if (widgetId == null) void mount();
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

// withHuman runs fn after the check, and once more if the pass has gone.
export async function withHuman<T>(fn: () => Promise<T>): Promise<T> {
  await ensureHuman();
  try {
    return await fn();
  } catch (x) {
    if ((x as { code?: string }).code !== 'human_required' || !siteKey) throw x;
    passUntil = 0;
    window.turnstile?.reset(widgetId);
    await ensureHuman();
    return fn();
  }
}
