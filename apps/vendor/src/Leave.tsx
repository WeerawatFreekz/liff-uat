import { useState } from 'react';
import { ApiError, vendor, type MyShop } from './api';

// Anyone may leave a shop; the last Owner Admin is refused by the API.
export function Leave({ shop, onLeft }: { shop: MyShop; onLeft: () => Promise<void> }) {
  const [ask, setAsk] = useState(false);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);

  const leave = async () => {
    setBusy(true);
    setError('');
    try {
      await vendor.removeMember(shop.id, 'me');
      await onLeft();
    } catch (e) {
      setError((e as ApiError).message);
      setBusy(false);
    }
  };

  return (
    <section className="leave">
      {!ask ? (
        <button className="link danger" onClick={() => setAsk(true)}>
          ออกจากทีมร้านนี้
        </button>
      ) : (
        <div className="card">
          <p>ออกจากทีม {shop.name}? หลังจากนี้บัญชีนี้จะเปิดหลังบ้านร้านนี้ไม่ได้ จนกว่าจะได้รับคำเชิญใหม่</p>
          {error && (
            <p className="alert bad" role="alert">
              {error}
            </p>
          )}
          <div className="row">
            <button className="btn danger" disabled={busy} onClick={() => void leave()}>
              ออกจากทีม
            </button>
            <button className="btn ghost" onClick={() => setAsk(false)}>
              ยกเลิก
            </button>
          </div>
        </div>
      )}
    </section>
  );
}
