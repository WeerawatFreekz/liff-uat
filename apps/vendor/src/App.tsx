import { useCallback, useEffect, useState } from 'react';
import { ApiError, can, newLoginId, vendor, type Me, type MyShop } from './api';
import { startHuman } from './human';
import { Login } from './Login';
import { Join } from './Join';
import { Overview } from './Overview';
import { TeamPage } from './Team';
import { ScanPage } from './Scan';

type Route = { name: 'overview' } | { name: 'team' } | { name: 'scan' } | { name: 'join'; token: string };

// The invitation token stays in the address's #part, which browsers never send.
function parse(hash: string): Route {
  const join = hash.match(/^#\/join\/([A-Za-z0-9_-]{20,64})$/);
  if (join) return { name: 'join', token: join[1] };
  if (hash === '#/team') return { name: 'team' };
  if (hash === '#/scan') return { name: 'scan' };
  return { name: 'overview' };
}

const SHOP = 'vendorShop';

export function App() {
  const [route, setRoute] = useState<Route>(() => parse(location.hash));
  const [me, setMe] = useState<Me | null | undefined>(undefined); // undefined = loading, null = signed out
  const [error, setError] = useState('');
  const [shopId, setShopId] = useState(() => localStorage.getItem(SHOP) ?? '');
  const [deadLink, setDeadLink] = useState(''); // why the invitation link no longer works
  const joinToken = route.name === 'join' ? route.token : '';

  // A revoked, used or expired link says so before the sign-in page, so no one asks for an OTP for nothing.
  useEffect(() => {
    setDeadLink('');
    if (!joinToken) return;
    vendor.checkInvite(joinToken).then(
      () => undefined,
      (e: ApiError) => {
        if (e.status === 404) setDeadLink(e.message);
      },
    );
  }, [joinToken]);

  useEffect(() => {
    const on = () => setRoute(parse(location.hash));
    addEventListener('hashchange', on);
    return () => removeEventListener('hashchange', on);
  }, []);

  const load = useCallback(() => {
    setError('');
    return vendor.me().then(setMe, (e: ApiError) => {
      if (e.status === 401) setMe(null);
      else setError(e.message);
    });
  }, []);

  useEffect(() => {
    void load();
    vendor.config().then(
      (c) => startHuman(c.turnstileSiteKey ?? '', vendor.human),
      () => undefined,
    );
  }, [load]);

  const pick = (id: string) => {
    localStorage.setItem(SHOP, id);
    setShopId(id);
  };

  const logout = async () => {
    await vendor.logout().catch(() => undefined);
    newLoginId();
    setMe(null);
  };

  if (error)
    return (
      <main className="center">
        <p className="alert bad" role="alert">
          {error}
        </p>
        <button className="btn" onClick={() => void load()}>
          ลองใหม่
        </button>
      </main>
    );
  if (deadLink)
    return (
      <main className="center narrow">
        <h1>ไม่พบลิงก์เชิญนี้</h1>
        <p className="alert bad" role="alert">
          {deadLink}
        </p>
        <a className="btn ghost" href="#/">
          ไปหน้าหลักร้าน
        </a>
      </main>
    );
  if (me === undefined) return <main className="center muted">กำลังโหลด…</main>;
  if (me === null) return <Login joining={route.name === 'join'} onDone={load} />;

  if (route.name === 'join')
    return (
      <Join
        token={route.token}
        me={me}
        onJoined={async (ws) => {
          pick(ws);
          await load();
          location.hash = '#/';
        }}
      />
    );

  const shop: MyShop | undefined = me.shops.find((s) => s.id === shopId) ?? me.shops[0];
  if (!shop) return <NoShop me={me} onLogout={logout} />;

  const tabs = [
    { key: 'scan', label: 'สแกน', show: can(shop, 'shop.redeem') },
    { key: 'overview', label: 'ภาพรวม', show: can(shop, 'shop.overview') },
    { key: 'team', label: 'ทีม', show: can(shop, 'shop.team') },
  ].filter((t) => t.show);

  return (
    <div className="shell">
      <header className="top">
        <div className="brand">
          <span className="dot" aria-hidden="true" />
          SLUXPOP <span className="muted">สำหรับร้าน</span>
        </div>
        {me.shops.length > 1 ? (
          <label className="shop-pick">
            <span className="sr">เลือกร้าน</span>
            <select value={shop.id} onChange={(e) => pick(e.target.value)}>
              {me.shops.map((s) => (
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
        {tabs.map((t) => (
          <a key={t.key} href={t.key === 'overview' ? '#/' : `#/${t.key}`} aria-current={route.name === t.key ? 'page' : undefined}>
            {t.label}
          </a>
        ))}
      </nav>
      <main className="page" key={shop.id}>
        {route.name === 'scan' && can(shop, 'shop.redeem') ? (
          <ScanPage shop={shop} />
        ) : route.name === 'team' && can(shop, 'shop.team') ? (
          <TeamPage shop={shop} onLeft={load} />
        ) : can(shop, 'shop.overview') ? (
          <Overview shop={shop} onLeft={load} />
        ) : (
          <p className="muted">บัญชีนี้ยังไม่มีสิทธิ์ดูหน้าไหนในร้านนี้ ติดต่อ Owner Admin ของร้าน</p>
        )}
      </main>
    </div>
  );
}

function NoShop({ me, onLogout }: { me: Me; onLogout: () => void }) {
  return (
    <main className="center narrow">
      <h1>บัญชีนี้ยังไม่ได้อยู่ในร้านใด</h1>
      <p className="muted">เข้าระบบด้วย {me.phone || me.name} แล้ว ถ้าคุณเป็นพนักงานร้าน ขอลิงก์เชิญจาก Owner Admin ของร้าน แล้วเปิดลิงก์นั้นบนเครื่องนี้</p>
      <p className="muted">ถ้าคุณเป็นเจ้าของร้านที่ยังไม่ได้สมัคร สมัครได้ในแอป SLUXPOP ที่ "เปิดร้านใน SLUXPOP"</p>
      <button className="btn ghost" onClick={onLogout}>
        ออกจากระบบ
      </button>
    </main>
  );
}
