import { useCallback, useEffect, useState } from 'react';
import { ApiError, can, cross, newLoginId, vendor, type Account, type AuthConfig, type Me, type MyShop, type Trial } from './api';
import { startHuman } from './human';
import { Login } from './Login';

// The shop's account website (account.sluxpop.com): where a shop signs in from
// the public website. The owner sees the plan, how much of it is used, and
// bills, and goes on to the back office for daily work; staff go straight there.

const SHOP = 'accountShop';
const VENDOR = import.meta.env.VITE_VENDOR_URL || 'http://vendor.localhost:5176';
const SITE = import.meta.env.VITE_SITE_URL || 'https://sluxpop.com';
const n = (x: number) => x.toLocaleString('th-TH');

export function AccountApp() {
  const [page, setPage] = useState(location.hash);
  const [me, setMe] = useState<Me | null | undefined>(undefined); // undefined = loading, null = signed out
  const [error, setError] = useState('');
  const [shopId, setShopId] = useState(() => localStorage.getItem(SHOP) ?? '');

  const load = useCallback(() => {
    setError('');
    return vendor.me().then(setMe, (e: ApiError) => (e.status === 401 ? setMe(null) : setError(e.message)));
  }, []);

  useEffect(() => {
    document.title = 'SLUXPOP บัญชีร้าน';
    const on = () => setPage(location.hash);
    addEventListener('hashchange', on);
    void load();
    vendor.config().then(
      (c: AuthConfig) => startHuman(c.turnstileSiteKey ?? '', vendor.human),
      () => undefined,
    );
    return () => removeEventListener('hashchange', on);
  }, [load]);

  const logout = async () => {
    try {
      await vendor.logout();
    } catch (e) {
      if ((e as ApiError).status !== 401) return setError((e as ApiError).message);
    }
    newLoginId();
    setMe(null);
  };

  if (error)
    return (
      <main className="center narrow">
        <p className="alert bad" role="alert">
          {error}
        </p>
        <button className="btn" onClick={() => void load()}>
          ลองใหม่
        </button>
      </main>
    );
  if (me === undefined) return <main className="center muted">กำลังโหลด…</main>;
  if (me === null) return <Login account onDone={load} />;

  const shops = me.shops.filter((s) => can(s, 'shop.billing'));
  const shop = shops.find((s) => s.id === shopId) ?? shops[0];
  if (!shop) return <NotOwner me={me} onLogout={() => void logout()} />;

  const billing = page === '#/billing';
  return (
    <div className="shell">
      <header className="top">
        <div className="brand">
          <span className="dot" aria-hidden="true" />
          SLUXPOP <span className="muted">บัญชีร้าน</span>
        </div>
        {shops.length > 1 ? (
          <label className="shop-pick">
            <span className="sr">เลือกร้าน</span>
            <select
              value={shop.id}
              onChange={(e) => {
                localStorage.setItem(SHOP, e.target.value);
                setShopId(e.target.value);
              }}
            >
              {shops.map((s) => (
                <option key={s.id} value={s.id}>
                  {s.name}
                </option>
              ))}
            </select>
          </label>
        ) : (
          <strong className="shop-name">{shop.name}</strong>
        )}
        <div className="who">
          <span>
            {me.name || me.phone} · {shop.roleName}
          </span>
          <button className="link" onClick={() => void logout()}>
            ออกจากระบบ
          </button>
        </div>
      </header>
      <nav className="tabs" aria-label="เมนู">
        <a href="#/" aria-current={billing ? undefined : 'page'}>
          การใช้งาน
        </a>
        <a href="#/billing" aria-current={billing ? 'page' : undefined}>
          แพ็กและบิล
        </a>
      </nav>
      <main className="page" key={shop.id}>
        <section className="card go-work">
          <p>สแกนคูปอง ดูแลสาขา และจัดการทีม ทำที่หลังบ้านร้าน</p>
          <ToVendor />
        </section>
        {billing ? <Billing shop={shop} /> : <Usage shop={shop} />}
      </main>
    </div>
  );
}

// This month and the eleven before it, on the shops' clock.
function months(): { value: string; label: string }[] {
  const [y, m] = new Date(Date.now() + 7 * 3600_000).toISOString().split('-').map(Number);
  return Array.from({ length: 12 }, (_, i) => {
    const d = new Date(Date.UTC(y, m - 1 - i, 1));
    return {
      value: d.toISOString().slice(0, 7),
      label: d.toLocaleDateString('th-TH', { month: 'long', year: 'numeric', timeZone: 'UTC' }),
    };
  });
}

function useAccount(shop: MyShop, month: string) {
  const [data, setData] = useState<Account | null>(null);
  const [error, setError] = useState('');
  useEffect(() => {
    let live = true;
    setData(null);
    setError('');
    vendor.account(shop.id, month).then(
      (d) => live && setData(d),
      (e: ApiError) => live && setError(e.message),
    );
    return () => {
      live = false;
    };
  }, [shop.id, month]);
  return { data, error };
}

const Problem = ({ text }: { text: string }) => (
  <p className="alert bad" role="alert">
    {text}
  </p>
);

function Usage({ shop }: { shop: MyShop }) {
  const [list] = useState(months);
  const [month, setMonth] = useState(list[0].value);
  const { data, error } = useAccount(shop, month);
  return (
    <>
      <div className="head-row">
        <h1>การใช้งาน</h1>
        <label className="shop-pick">
          <span className="sr">เดือน</span>
          <select value={month} onChange={(e) => setMonth(e.target.value)}>
            {list.map((m) => (
              <option key={m.value} value={m.value}>
                {m.label}
              </option>
            ))}
          </select>
        </label>
      </div>
      <p className="muted">ทุกสาขาของร้าน</p>
      {error && <Problem text={error} />}
      {!data && !error && <p className="muted">กำลังโหลด…</p>}
      {data && (
        <>
          {data.trial && <TrialCard t={data.trial} />}
          <div className="stats">
            <div className="stat">
              <span className="num">{n(data.claimed)}</span>
              <span>ลูกค้ากดรับสิทธิ์</span>
            </div>
            <div className="stat">
              <span className="num">{n(data.used)}</span>
              <span>ใช้ที่ร้านแล้ว</span>
            </div>
          </div>
          {data.coupons.length === 0 ? (
            <p className="card muted">ยังไม่มีลูกค้ารับหรือใช้คูปองในเดือนนี้</p>
          ) : (
            <table className="table">
              <caption className="sr">รับสิทธิ์และใช้แล้วแยกตามคูปอง</caption>
              <thead>
                <tr>
                  <th scope="col">คูปอง</th>
                  <th scope="col" className="n">
                    รับสิทธิ์
                  </th>
                  <th scope="col" className="n">
                    ใช้แล้ว
                  </th>
                </tr>
              </thead>
              <tbody>
                {data.coupons.map((c) => (
                  <tr key={c.id}>
                    <th scope="row">{c.title}</th>
                    <td className="n">{n(c.claimed)}</td>
                    <td className="n">{n(c.used)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </>
      )}
    </>
  );
}

const thaiDay = (d: string) =>
  new Date(`${d}T00:00:00Z`).toLocaleDateString('th-TH', { day: 'numeric', month: 'short', year: 'numeric', timeZone: 'UTC' });

function TrialCard({ t }: { t: Trial }) {
  const out = t.cap !== null && t.taken >= t.cap;
  return (
    <section className="card quota">
      <div className="quota-line">
        <strong>ช่วงใช้ฟรี</strong>
        {t.lastDay && (
          <span>
            {t.daysLeft! < 0
              ? `หมดเมื่อ ${thaiDay(t.lastDay)}`
              : t.daysLeft === 0
                ? 'วันนี้วันสุดท้าย'
                : `เหลือ ${n(t.daysLeft!)} วัน ถึง ${thaiDay(t.lastDay)}`}
          </span>
        )}
      </div>
      {t.cap !== null && (
        <>
          <progress max={Math.max(t.cap, 1)} value={Math.min(t.taken, t.cap)} aria-label="สิทธิ์ฟรีที่ใช้ไป" />
          <p className="muted">
            ใช้ไป {n(t.taken)} จาก {n(t.cap)} สิทธิ์ นับรวมทุกคูปองตั้งแต่เปิดร้าน
          </p>
        </>
      )}
      {t.state === 'ended' && (
        <p className="alert bad">
          {out ? 'สิทธิ์ฟรีหมดแล้ว' : 'ครบช่วงใช้ฟรีแล้ว'} ลูกค้าใหม่กดรับคูปองไม่ได้ คนที่รับไปแล้วยังใช้ที่ร้านได้ ติดต่อทีมงาน SLUXPOP เพื่อใช้ต่อ
        </p>
      )}
      {t.state !== 'running' && <Advice t={t} />}
    </section>
  );
}

// Near the end: which package fits what the shop used.
function Advice({ t }: { t: Trial }) {
  if (!t.days) return <p>ยังไม่มีลูกค้ากดรับคูปอง เลยยังบอกแพ็กที่เหมาะไม่ได้ ทีมงานช่วยดูคูปองให้ได้</p>;
  return (
    <div className="advice">
      <p>
        {n(t.days)} วันที่ผ่านมา ลูกค้ากดรับ {n(t.claimed)} สิทธิ์ ใช้ที่ร้านแล้ว {n(t.used)} ถ้าใช้เท่านี้ต่อ จะอยู่ที่ราว {n(t.monthly)} สิทธิ์ต่อเดือน
      </p>
      {t.plan ? (
        <>
          <p>
            <strong>
              แพ็กที่เหมาะ: {t.plan.name} ฿{n(t.plan.price)} ต่อเดือน
            </strong>{' '}
            ได้ {n(t.plan.quota)} สิทธิ์
          </p>
          {t.plan.total > t.plan.price && <p>รวมส่วนที่เกินโควตาแล้วราว ฿{n(Math.round(t.plan.total))} ต่อเดือน ถูกที่สุดสำหรับยอดนี้</p>}
          <p className="muted">ราคายังไม่รวม VAT ไม่เก็บเงินจนกว่าร้านจะเลือกแพ็ก</p>
        </>
      ) : (
        <p>ยอดนี้มากกว่าแพ็กมาตรฐาน ทีมงานจะเสนอราคาให้</p>
      )}
    </div>
  );
}

function Billing({ shop }: { shop: MyShop }) {
  const { data, error } = useAccount(shop, '');
  return (
    <>
      <h1>แพ็กและบิล</h1>
      {error && <Problem text={error} />}
      {!data && !error && <p className="muted">กำลังโหลด…</p>}
      {data && (
        <>
          <h2>แพ็กปัจจุบัน</h2>
          {data.trial ? (
            <TrialCard t={data.trial} />
          ) : (
            <section className="card">
              <strong>ยังไม่ได้ผูกกับแพ็ก</strong>
              <p className="muted">ทีมงาน SLUXPOP เปิดให้ร้านนี้แจกสิทธิ์ได้โดยไม่จำกัดจำนวน</p>
            </section>
          )}
          <h2>เลือกแพ็ก</h2>
          <section className="card">
            <p>ตอนนี้ยังไม่เปิดขายแพ็กและยังไม่มีการเก็บเงิน ดูแพ็กและราคาที่จะเปิดขายได้ก่อน</p>
            <div className="row">
              <a className="btn ghost" href={`${SITE}/pricing/`} target="_blank" rel="noopener">
                ดูแพ็กและราคา
              </a>
              <a href={`${SITE}/legal/billing/`} target="_blank" rel="noopener">
                กติกาการคิดเงิน
              </a>
            </div>
          </section>
          <h2>บิล</h2>
          <p className="card muted">ยังไม่มีบิล</p>
        </>
      )}
    </>
  );
}

// The link works by itself too (new tab): the back office then asks to sign in.
function ToVendor() {
  return (
    <a
      className="btn"
      href={VENDOR}
      onClick={(e) => {
        e.preventDefault();
        void cross(VENDOR);
      }}
    >
      เข้าหลังบ้านร้าน
    </a>
  );
}

function NotOwner({ me, onLogout }: { me: Me; onLogout: () => void }) {
  const staff = me.shops.length > 0;
  useEffect(() => {
    if (staff) void cross(VENDOR, true);
  }, [staff]);
  if (staff)
    return (
      <main className="center narrow">
        <p className="muted">กำลังไปหลังบ้านร้าน…</p>
        <ToVendor />
      </main>
    );
  return (
    <main className="center narrow">
      <h1>บัญชีนี้ยังไม่มีร้าน</h1>
      <p className="muted">เข้าระบบด้วย {me.phone || me.name} แล้ว ถ้ายังไม่มีร้าน ส่งใบสมัครได้ที่เว็บ SLUXPOP ถ้าเป็นพนักงาน ขอลิงก์เชิญจากเจ้าของร้าน</p>
      <a className="btn" href={`${SITE}/apply/`}>
        สมัครเปิดร้าน
      </a>
      <button className="btn ghost" onClick={onLogout}>
        ออกจากระบบ
      </button>
    </main>
  );
}
