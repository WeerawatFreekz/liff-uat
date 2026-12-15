import { useEffect, useState } from 'react';
import { ApiError, vendor, type MyShop, type Overview as Data } from './api';
import { Leave } from './Leave';

const RANGES = [
  { days: 1, label: '24 ชม.' },
  { days: 7, label: '7 วัน' },
  { days: 30, label: '30 วัน' },
];

export function Overview({ shop, onLeft }: { shop: MyShop; onLeft: () => Promise<void> }) {
  const [days, setDays] = useState(7);
  const [data, setData] = useState<Data | null>(null);
  const [error, setError] = useState('');

  useEffect(() => {
    setData(null);
    setError('');
    vendor.overview(shop.id, days).then(setData, (e: ApiError) => setError(e.message));
  }, [shop.id, days]);

  const total = data?.branches.reduce((a, b) => ({ claimed: a.claimed + b.claimed, used: a.used + b.used }), { claimed: 0, used: 0 });

  return (
    <>
      <div className="head-row">
        <h1>ภาพรวม</h1>
        <div className="seg" role="group" aria-label="ช่วงเวลา">
          {RANGES.map((r) => (
            <button key={r.days} aria-pressed={days === r.days} onClick={() => setDays(r.days)}>
              {r.label}
            </button>
          ))}
        </div>
      </div>
      <p className="muted">
        {shop.allBranches ? 'ทุกสาขาของร้าน' : `สาขาที่คุณดูแล: ${shop.branches.map((b) => b.name).join(', ') || 'สาขาหลัก'}`}
      </p>
      {error && (
        <p className="alert bad" role="alert">
          {error}
        </p>
      )}
      {!data && !error && <p className="muted">กำลังโหลด…</p>}
      {data && total && (
        <>
          <div className="stats">
            <div className="stat">
              <span className="num">{total.claimed.toLocaleString('th-TH')}</span>
              <span>ลูกค้ากดรับสิทธิ์</span>
            </div>
            <div className="stat">
              <span className="num">{total.used.toLocaleString('th-TH')}</span>
              <span>ใช้ที่ร้านแล้ว</span>
            </div>
            <div className="stat">
              <span className="num">{data.openCoupons.toLocaleString('th-TH')}</span>
              <span>คูปองที่เปิดอยู่ตอนนี้</span>
            </div>
          </div>
          {data.branches.length === 0 ? (
            <p className="card muted">ยังไม่มีลูกค้ารับหรือใช้คูปองในช่วงนี้</p>
          ) : (
            <table className="table">
              <caption className="sr">รับสิทธิ์และใช้แล้วแยกตามสาขา</caption>
              <thead>
                <tr>
                  <th scope="col">สาขา</th>
                  <th scope="col" className="n">
                    รับสิทธิ์
                  </th>
                  <th scope="col" className="n">
                    ใช้แล้ว
                  </th>
                </tr>
              </thead>
              <tbody>
                {data.branches.map((b) => (
                  <tr key={b.id || 'none'}>
                    <th scope="row">{b.name || 'สาขาหลัก'}</th>
                    <td className="n">{b.claimed.toLocaleString('th-TH')}</td>
                    <td className="n">{b.used.toLocaleString('th-TH')}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </>
      )}
      <Leave shop={shop} onLeft={onLeft} />
    </>
  );
}
