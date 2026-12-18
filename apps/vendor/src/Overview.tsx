import { useEffect, useState } from 'react';
import { ApiError, acting, vendor, type MyShop, type Overview as Data, type UsageRow } from './api';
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
  const [usage, setUsage] = useState<UsageRow[] | null>(null);

  useEffect(() => {
    setData(null);
    setUsage(null);
    setError('');
    vendor.overview(shop.id, days).then(setData, (e: ApiError) => setError(e.message));
    vendor.usage(shop.id, days).then(
      (u) => setUsage(u.branches),
      () => setUsage([]),
    );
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
          {usage && usage.length > 0 && <HowUsed rows={usage} />}
        </>
      )}
      {!acting() && <Leave shop={shop} onLeft={onLeft} />}
    </>
  );
}

const n = (x: number) => x.toLocaleString('th-TH');

// How staff confirmed coupons at each branch. A branch that only ever types the
// code may have given it away; scanning the customer's QR is the safer way.
function HowUsed({ rows }: { rows: UsageRow[] }) {
  return (
    <>
      <h2>ยืนยันการใช้อย่างไร</h2>
      <table className="table">
        <caption className="sr">วิธียืนยันการใช้คูปองแยกตามสาขา</caption>
        <thead>
          <tr>
            <th scope="col">สาขา</th>
            <th scope="col" className="n">
              สแกน QR
            </th>
            <th scope="col" className="n">
              กรอกรหัส
            </th>
            <th scope="col" className="n">
              วิธีอื่น
            </th>
            <th scope="col" className="n">
              ยกเลิก
            </th>
            <th scope="col" className="n">
              หมดเวลา
            </th>
          </tr>
        </thead>
        <tbody>
          {rows.map((r) => {
            const scan = r.methods.scan ?? 0;
            const code = (r.methods.branch_code ?? 0) + (r.methods.shop_code ?? 0);
            return (
              <tr key={r.branchId || 'none'}>
                <th scope="row">{r.branch || 'สาขาหลัก'}</th>
                <td className="n">{n(scan)}</td>
                <td className="n">{n(code)}</td>
                <td className="n">{n(r.used - scan - code)}</td>
                <td className="n">{n(r.undone)}</td>
                <td className="n">{n(r.timedOut)}</td>
              </tr>
            );
          })}
        </tbody>
      </table>
      <p className="muted small">วิธีอื่น: ลูกค้ากดเอง หมดเวลาแล้วนับเป็นใช้แล้วอัตโนมัติ หรือทีมงาน SLUXPOP ยืนยันให้ · หมดเวลา: ลูกค้ากดรับแล้วไม่ได้ใช้ภายในเวลา</p>
    </>
  );
}
