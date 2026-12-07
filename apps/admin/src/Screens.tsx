import { useCallback, useEffect, useState } from 'react';
import { api, type ScreenLink } from './api';

const fmt = (iso: string) => new Intl.DateTimeFormat('th-TH', { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(iso));

// The executive dashboard, and the links that open it on a TV.
export function Screens({
  back,
  notify,
  onAuthError,
}: {
  back: () => void;
  notify: (m: string) => void;
  onAuthError: (e: unknown) => boolean;
}) {
  const [items, setItems] = useState<ScreenLink[] | null>(null);
  const [name, setName] = useState('');
  const [link, setLink] = useState<{ name: string; url: string } | null>(null);
  const [err, setErr] = useState('');
  const [busy, setBusy] = useState(false);

  const fail = useCallback((e: unknown) => void (onAuthError(e) || setErr((e as Error).message)), [onAuthError]);
  const load = useCallback(() => api.screens().then(setItems).catch(fail), [fail]);
  useEffect(() => {
    load();
  }, [load]);

  async function create(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true);
    setErr('');
    try {
      const { token } = await api.createScreen(name.trim());
      setLink({ name: name.trim(), url: `${location.origin}/screen.html#/t/${token}` });
      setName('');
      load();
    } catch (x) {
      fail(x);
    } finally {
      setBusy(false);
    }
  }

  async function revoke(s: ScreenLink) {
    if (!window.confirm(`ปิดจอ "${s.name}"?\nจอนี้จะดูข้อมูลไม่ได้อีก ถ้าจะใช้ต้องสร้างลิงก์ใหม่`)) return;
    try {
      await api.revokeScreen(s.id);
      notify('ปิดจอแล้ว');
      setLink(null);
      load();
    } catch (x) {
      fail(x);
    }
  }

  async function copy(url: string) {
    try {
      await navigator.clipboard.writeText(url);
      notify('คัดลอกลิงก์แล้ว');
    } catch {
      window.prompt('คัดลอกลิงก์นี้', url);
    }
  }

  return (
    <main className="page narrow">
      <div className="head">
        <h1>จอผู้บริหาร</h1>
        <button className="btn ghost" onClick={back}>
          ‹ กลับ
        </button>
      </div>
      <div className="card">
        <div className="head">
          <div className="grow">
            <h2>เปิดดูบนเครื่องนี้</h2>
            <p className="muted small">ใช้บัญชี Admin ที่เข้าอยู่ ต้องเข้าระบบใหม่ทุก 8 ชั่วโมง</p>
          </div>
          <a className="btn" href="/screen.html" target="_blank" rel="noopener" style={{ textDecoration: 'none' }}>
            เปิดจอ
          </a>
        </div>
      </div>
      <form className="card" onSubmit={create} style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
        <div>
          <h2>ลิงก์สำหรับ TV</h2>
          <p className="muted small">
            เปิดค้างทั้งวันได้โดยไม่ต้องเข้าระบบ ดูได้อย่างเดียว ไม่มีชื่อหรือเบอร์ลูกค้า ลิงก์ใช้ได้ 180 วัน ใครมีลิงก์ก็เปิดได้
            จึงควรส่งให้เฉพาะคนที่ดูแลจอ
          </p>
        </div>
        <div className="row">
          <input
            className="grow"
            aria-label="ชื่อจอ"
            placeholder="ชื่อจอ เช่น TV ห้องประชุมใหญ่"
            maxLength={60}
            value={name}
            onChange={(e) => setName(e.target.value)}
          />
          <button className="btn" disabled={busy || !name.trim()}>
            สร้างลิงก์
          </button>
        </div>
        {err && <p className="err">{err}</p>}
        {link && (
          <div className="notice">
            <p>
              <strong>ลิงก์ของ {link.name}</strong> แสดงครั้งนี้ครั้งเดียว คัดลอกไปเปิดบน TV
            </p>
            <p className="small" style={{ overflowWrap: 'anywhere', margin: '6px 0' }}>
              {link.url}
            </p>
            <button type="button" className="btn small" onClick={() => copy(link.url)}>
              คัดลอกลิงก์
            </button>
          </div>
        )}
      </form>
      <h2>จอที่เปิดใช้อยู่</h2>
      {items === null && !err && <p className="muted">กำลังโหลด…</p>}
      {items?.length === 0 && <p className="muted">ยังไม่มี</p>}
      <div className="list">
        {items?.map((s) => (
          <div className="card row" style={{ flexWrap: 'nowrap' }} key={s.id}>
            <div className="grow">
              <strong>{s.name}</strong>
              <p className="muted small">
                {s.lastSeenAt ? `ดูล่าสุด ${fmt(s.lastSeenAt)}` : 'ยังไม่เคยเปิด'} · หมดอายุ {fmt(s.expiresAt)} · สร้างโดย {s.createdBy}
              </p>
            </div>
            <button className="btn danger small" onClick={() => revoke(s)}>
              ปิดจอ
            </button>
          </div>
        ))}
      </div>
    </main>
  );
}
