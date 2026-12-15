import { useEffect, useState } from 'react';
import { ApiError, vendor, type InviteView, type Me } from './api';

// Opening an invitation link: see what it gives, then join.
export function Join({ token, me, onJoined }: { token: string; me: Me; onJoined: (ws: string) => Promise<void> }) {
  const [view, setView] = useState<InviteView | null>(null);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    vendor.previewInvite(token).then(setView, (e: ApiError) => setError(e.message));
  }, [token]);

  const accept = async () => {
    setBusy(true);
    setError('');
    try {
      const r = await vendor.acceptInvite(token);
      await onJoined(r.shop);
    } catch (e) {
      setError((e as ApiError).message);
      setBusy(false);
    }
  };

  return (
    <main className="center narrow">
      <h1>คำเชิญเข้าทีมร้าน</h1>
      {error && (
        <p className="alert bad" role="alert">
          {error}
        </p>
      )}
      {!view && !error && <p className="muted">กำลังเปิดคำเชิญ…</p>}
      {view && (
        <div className="card">
          <p className="big-line">{view.shop}</p>
          <dl className="facts">
            <dt>Role</dt>
            <dd>{view.roleName}</dd>
            <dt>สาขา</dt>
            <dd>{view.branches.length ? view.branches.map((b) => b.name).join(', ') : view.main ? 'สาขาหลัก' : 'ทุกสาขา'}</dd>
            <dt>เข้าร่วมด้วยบัญชี</dt>
            <dd>{me.phone || me.name}</dd>
          </dl>
          {view.member ? (
            <p className="alert">คุณอยู่ในทีมร้านนี้แล้ว</p>
          ) : (
            <button className="btn" disabled={busy} onClick={() => void accept()}>
              {busy ? 'กำลังเข้าร่วม…' : `เข้าร่วมร้าน ${view.shop}`}
            </button>
          )}
        </div>
      )}
      <a className="btn ghost" href="#/">
        ไปหน้าหลักร้าน
      </a>
    </main>
  );
}
