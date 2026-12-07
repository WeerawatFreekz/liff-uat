// What customers look for and no shop has: a list for the team to take along
// when inviting shops or planning campaigns.
import { useEffect, useState } from 'react';
import { api, type WantedCoupon } from './api';
import { downloadCSV, plain } from './Codes';

const num = (n: number) => n.toLocaleString('th-TH');
const day = (d: string) =>
  new Date(`${d}T00:00:00Z`).toLocaleDateString('th-TH', { timeZone: 'UTC', day: 'numeric', month: 'short' });
const change = (w: WantedCoupon) =>
  !w.was ? 'ใหม่' : w.searches === w.was ? 'เท่าเดิม' : `${w.searches > w.was ? '▲' : '▼'} จาก ${num(w.was)}`;

export function Wanted({ onAuthError }: { onAuthError: (e: unknown) => boolean }) {
  const [days, setDays] = useState(30);
  const [got, setGot] = useState<{ days: number; list: WantedCoupon[] } | null>(null);
  const [err, setErr] = useState('');

  useEffect(() => {
    let on = true;
    api.wanted(days).then(
      (list) => on && setGot({ days, list }),
      (e: Error) => on && !onAuthError(e) && setErr(e.message),
    );
    return () => {
      on = false;
    };
  }, [days, onAuthError]);

  const list = got?.days === days ? got.list : null;
  const download = () =>
    list &&
    downloadCSV(`wanted-coupons-${days}d-${new Date().toLocaleDateString('sv-SE')}.csv`, [
      ['คำที่ค้น', 'แบรนด์', `ค้น ${days} วัน`, `${days} วันก่อนหน้า`, 'ค้นล่าสุด', 'คูปองใกล้เคียงที่แสดงแทน', 'แล้วค้นต่อว่า'],
      ...list.map((w) => [
        plain(w.word),
        plain(w.brands.join(', ')),
        w.searches,
        w.was,
        w.last,
        plain(w.related.map((r) => `${r.title} (${r.shop})`).join(', ')),
        plain(w.next.join(', ')),
      ]),
    ]);

  return (
    <section className="stack-lg">
      <div className="head">
        <div className="grow">
          <h2>คูปองที่คนค้นหา แต่ยังไม่มีร้านไหนมี</h2>
          <p className="muted small">ค้นอย่างน้อย 2 ครั้ง และตอนนี้ไม่มีคูปองที่ตรง ใช้เลือกร้านที่จะชวนหรือแคมเปญที่จะทำต่อ ไม่มีข้อมูลว่าใครค้น</p>
        </div>
        <div className="row">
          <select
            className="days"
            aria-label="ช่วงเวลา"
            value={days}
            onChange={(e) => {
              setErr('');
              setDays(Number(e.target.value));
            }}
          >
            {[7, 30, 90].map((d) => (
              <option key={d} value={d}>
                {d} วันล่าสุด
              </option>
            ))}
          </select>
          <button className="btn" onClick={download} disabled={!list?.length}>
            ดาวน์โหลด CSV
          </button>
        </div>
      </div>
      {err && <p className="err">{err}</p>}
      {!list && !err && <p className="muted">กำลังโหลด…</p>}
      {list?.length === 0 && (
        <div className="card empty">
          <p>ช่วงนี้ทุกคำที่คนค้นมีคูปองที่ตรงแล้ว</p>
        </div>
      )}
      {!!list?.length && (
        <div className="card table-card">
          <table>
            <thead>
              <tr>
                <th>คำที่ค้น</th>
                <th className="right">ค้น</th>
                <th className="right">เทียบ {days} วันก่อนหน้า</th>
                <th className="right">ล่าสุด</th>
                <th>ตอนนี้ลูกค้าเห็นอะไรแทน</th>
                <th>แล้วค้นต่อว่า</th>
              </tr>
            </thead>
            <tbody>
              {list.map((w) => (
                <tr key={w.word}>
                  <td>
                    <strong>{w.word}</strong>
                    {w.brands.length > 0 && <p className="muted small">แบรนด์ {w.brands.join(', ')}</p>}
                  </td>
                  <td className="num right">{num(w.searches)}</td>
                  <td className="num right">{change(w)}</td>
                  <td className="num right">{day(w.last)}</td>
                  <td className="small">
                    {w.related.map((r) => r.title).join(', ') || <span className="muted">คูปองยอดนิยมทั่วไป</span>}
                  </td>
                  <td className="small">{w.next.join(', ') || '–'}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </section>
  );
}
