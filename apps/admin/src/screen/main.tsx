// The executive dashboard (/screen.html): opened by a signed-in admin, or on
// a TV with a screen link (/screen.html#/t/<token>). Made to stay on all day.
import { StrictMode, useCallback, useEffect, useRef, useState } from 'react';
import { createRoot } from 'react-dom/client';
import '@fontsource-variable/anuphan';
import './screen.css';
import { AppView } from './AppView';
import { clock, dash, ScreenError, thaiDay, thaiHour, type Now } from './data';
import { NowView } from './NowView';
import { Mark, needs, type Light } from './parts';
import { RedeemView } from './RedeemView';

const VIEWS = { now: 'ตอนนี้', redeem: 'ใช้สิทธิ์มากสุด', app: 'ภาพรวมแอป' };
type ViewName = keyof typeof VIEWS;
const viewName = (): ViewName => (location.hash.slice(1) in VIEWS ? (location.hash.slice(1) as ViewName) : 'now');

const REFRESH = 4000;
const started = Date.now();

function Screen() {
  const [view, setView] = useState(viewName);
  const [data, setData] = useState<Now | null>(null);
  const [gate, setGate] = useState(''); // why the screen may not be shown
  const [lost, setLost] = useState(false);
  const offset = useRef(0); // server clock - this device's clock: TVs are often wrong
  const [time, setTime] = useState(Date.now());

  const onError = useCallback((e: unknown) => {
    if (e instanceof ScreenError && e.status === 401) setGate(e.message);
    else setLost(true);
  }, []);

  useEffect(() => {
    const go = () => {
      if (tokenIn()) location.reload(); // another screen link pasted into an open tab
      setView(viewName());
    };
    window.addEventListener('hashchange', go);
    return () => window.removeEventListener('hashchange', go);
  }, []);

  useEffect(() => {
    let on = true;
    let timer = 0;
    const load = async () => {
      try {
        const d = await dash.now();
        if (!on) return;
        offset.current = Date.parse(d.now) - Date.now();
        setData(d);
        setLost(false);
        setGate('');
      } catch (e) {
        if (on) onError(e);
      }
      if (on) timer = window.setTimeout(load, REFRESH);
    };
    load();
    return () => {
      on = false;
      window.clearTimeout(timer);
    };
  }, [onError]);

  useEffect(() => {
    const t = window.setInterval(() => setTime(Date.now() + offset.current), 1000);
    return () => window.clearInterval(t);
  }, []);

  // Once a night, while the server answers: pick up new versions.
  useEffect(() => {
    if (data && !lost && thaiHour(time) === 4 && Date.now() - started > 2 * 36e5) location.reload();
  }, [time, data, lost]);

  if (gate)
    return (
      <div className="gate">
        <h1>จอนี้สำหรับผู้บริหารและ Admin</h1>
        <p>{gate}</p>
        <p className="note">ถ้าเป็น TV ให้ขอลิงก์จอใหม่จาก Admin</p>
        <a className="act" href="/">
          เข้าสู่ระบบ Admin
        </a>
      </div>
    );
  if (!data)
    return (
      <div className="gate">
        <p>{lost ? 'เชื่อมต่อไม่ได้ กำลังลองใหม่…' : 'กำลังโหลด…'}</p>
      </div>
    );

  const count: Record<Light, number> = { red: 0, yel: 0, ok: 0 };
  data.coupons.forEach((c) => (count[needs(c).k] += 1));
  // Move everything a hair every 2 minutes, so nothing burns into the panel.
  const k = Math.floor(time / 120000) % 4;
  const shift = { transform: `translate(${[0, 2, 2, 0][k]}px, ${[0, 0, 2, 2][k]}px)` };

  return (
    <div className="wall" style={shift}>
      <header>
        <nav aria-label="มุมมอง">
          {(Object.entries(VIEWS) as [ViewName, string][]).map(([v, label]) => (
            <a key={v} href={`#${v}`} aria-current={v === view ? 'page' : undefined}>
              {label}
            </a>
          ))}
        </nav>
        <span className="lights">
          {([['red', 'ด่วน'], ['yel', 'ควรดู'], ['ok', 'ปกติ']] as [Light, string][]).map(([c, label]) => (
            <span key={c} className={count[c] ? c : 'note'}>
              <Mark k={c} />
              {count[c]} {label}
            </span>
          ))}
        </span>
        <span className="clock">
          <small className={lost ? 'red' : 'ok'} role="status">
            <Mark k={lost ? 'red' : 'ok'} />
            {lost ? `ขาดการเชื่อมต่อ ตัวเลขเมื่อ ${clock(Date.parse(data.now)).slice(0, 5)}` : 'สด'}
          </small>
          {clock(time)}
        </span>
        <FullScreen />
      </header>
      {view === 'now' && <NowView data={data} />}
      {view === 'redeem' && <RedeemView today={thaiDay(Date.parse(data.now))} onError={onError} />}
      {view === 'app' && <AppView onError={onError} />}
    </div>
  );
}

function FullScreen() {
  const [failed, setFailed] = useState(false);
  return (
    <button
      className="act"
      type="button"
      onClick={() => {
        const p = document.fullscreenElement ? document.exitFullscreen() : document.documentElement.requestFullscreen?.();
        if (p) p.catch(() => setFailed(true));
        else setFailed(true);
      }}
    >
      {failed ? 'กด F11 แทน' : 'เต็มจอ'}
    </button>
  );
}

const tokenIn = () => location.hash.match(/^#\/t\/([\w-]+)$/)?.[1];

// A screen link: swap it for the cookie, and take it out of the address bar.
async function boot() {
  const token = tokenIn();
  if (token) {
    for (;;) {
      try {
        await dash.open(token);
        break;
      } catch (e) {
        if (e instanceof ScreenError && e.status === 401) break; // the dashboard says why
        await new Promise((r) => setTimeout(r, 3000)); // a TV that starts before the network does
      }
    }
    history.replaceState(null, '', location.pathname);
  }
  createRoot(document.getElementById('root')!).render(
    <StrictMode>
      <Screen />
    </StrictMode>,
  );
}
boot();
