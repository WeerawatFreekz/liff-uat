// How coupons are confirmed at each branch (part 4), and checks that point at a
// branch worth a look. An Admin closes a check with what they found.
import { useEffect, useState } from 'react';
import { api, type Usage, type UsageCheck } from './api';

const RANGES = [7, 30, 90];
const n = (x: number) => x.toLocaleString('th-TH');
const when = (s: string) => new Date(s).toLocaleString('th-TH', { dateStyle: 'medium', timeStyle: 'short' });

const KIND: Record<string, string> = {
  code_only: 'กรอกรหัสทุกครั้ง',
  undo_high: 'ยกเลิกบ่อย',
  timed_out_high: 'หมดเวลาเยอะ',
  wrong_code: 'กรอกรหัสผิดบ่อย',
};

export function UsagePage({
  canClose,
  notify,
  onAuthError,
}: {
  canClose: boolean;
  notify: (m: string) => void;
  onAuthError: (e: unknown) => boolean;
}) {
  const [days, setDays] = useState(30);
  const [data, setData] = useState<Usage | null>(null);
  const [err, setErr] = useState('');
  const [closing, setClosing] = useState<UsageCheck | null>(null);

  const load = (d: number) => {
    setErr('');
    return api.usage(d).then(setData, (e) => {
      if (!onAuthError(e)) setErr((e as Error).message);
    });
  };
  useEffect(() => {
    setData(null);
    void load(days);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [days]);

  return (
    <main className="page">
      <div className="row" style={{ justifyContent: 'space-between' }}>
        <div>
          <h1>ตรวจการใช้</h1>
          <p className="muted small">ร้านยืนยันการใช้คูปองอย่างไร และสาขาที่ควรดู เช่น กรอกรหัสทุกครั้ง ยกเลิกบ่อย หมดเวลาเยอะ</p>
        </div>
        <div className="row" role="group" aria-label="ช่วงเวลา">
          {RANGES.map((d) => (
            <button key={d} className={`btn small${days === d ? '' : ' ghost'}`} aria-pressed={days === d} onClick={() => setDays(d)}>
              {d} วัน
            </button>
          ))}
        </div>
      </div>
      {err && <p className="err">{err}</p>}
      {!data && !err && <p className="muted">กำลังโหลด…</p>}
      {data && (
        <>
          <section className="card">
            <h2>ควรดู ({data.checks.length})</h2>
            {data.checks.length === 0 ? (
              <p className="muted">ไม่มีสาขาที่ผิดปกติในช่วงนี้</p>
            ) : (
              <ul className="lines">
                {data.checks.map((c) => {
                  const key = `${c.workspaceId}|${c.branchId}|${c.kind}`;
                  const open = closing && `${closing.workspaceId}|${closing.branchId}|${closing.kind}` === key;
                  return (
                    <li key={key}>
                      <div className="row" style={{ justifyContent: 'space-between' }}>
                        <span>
                          <strong>
                            {c.shop}
                            {c.kind !== 'wrong_code' && ` · ${c.branch || 'สาขาหลัก'}`}
                          </strong>{' '}
                          <span className="pill draft">{c.title}</span>
                          <div className="muted small">{c.detail}</div>
                        </span>
                        {canClose && !open && (
                          <button className="btn ghost small" onClick={() => setClosing(c)}>
                            ปิดเรื่อง…
                          </button>
                        )}
                      </div>
                      {open && (
                        <CloseForm
                          cancel={() => setClosing(null)}
                          run={async (note) => {
                            try {
                              await api.closeReview({ workspaceId: c.workspaceId, branchId: c.branchId, kind: c.kind, note });
                              setClosing(null);
                              notify('ปิดเรื่องแล้ว');
                              await load(days);
                            } catch (e) {
                              if (!onAuthError(e)) setErr((e as Error).message);
                            }
                          }}
                        />
                      )}
                    </li>
                  );
                })}
              </ul>
            )}
          </section>

          <section className="card">
            <h2>วิธียืนยันแยกสาขา</h2>
            {data.branches.length === 0 ? (
              <p className="muted">ยังไม่มีการใช้คูปองในช่วงนี้</p>
            ) : (
              <div style={{ overflowX: 'auto' }}>
                <table className="table">
                  <thead>
                    <tr>
                      <th scope="col">ร้าน / สาขา</th>
                      <th scope="col" className="num">
                        ใช้
                      </th>
                      <th scope="col" className="num">
                        สแกน
                      </th>
                      <th scope="col" className="num">
                        รหัสสาขา
                      </th>
                      <th scope="col" className="num">
                        รหัสร้าน
                      </th>
                      <th scope="col" className="num">
                        วิธีอื่น
                      </th>
                      <th scope="col" className="num">
                        ยกเลิก
                      </th>
                      <th scope="col" className="num">
                        หมดเวลา
                      </th>
                    </tr>
                  </thead>
                  <tbody>
                    {data.branches.map((r) => {
                      const scan = r.methods.scan ?? 0;
                      const bc = r.methods.branch_code ?? 0;
                      const sc = r.methods.shop_code ?? 0;
                      return (
                        <tr key={`${r.workspaceId}|${r.branchId}`}>
                          <th scope="row">
                            {r.shop} <span className="muted">· {r.branch || 'สาขาหลัก'}</span>
                          </th>
                          <td className="num">{n(r.used)}</td>
                          <td className="num">{n(scan)}</td>
                          <td className="num">{n(bc)}</td>
                          <td className="num">{n(sc)}</td>
                          <td className="num">{n(r.used - scan - bc - sc)}</td>
                          <td className="num">{n(r.undone)}</td>
                          <td className="num">{n(r.timedOut)}</td>
                        </tr>
                      );
                    })}
                  </tbody>
                </table>
              </div>
            )}
            <p className="muted small">วิธีอื่น: ลูกค้ากดเอง หมดเวลาแล้วนับเป็นใช้แล้วอัตโนมัติ ทีมงานยืนยันให้ หรือร้านที่ไม่ตั้งรหัส · ยกเลิก: พนักงานยกเลิกภายใน 5 นาที</p>
          </section>

          <section className="card">
            <h2>ปิดเรื่องแล้ว (90 วันล่าสุด)</h2>
            {data.reviews.length === 0 ? (
              <p className="muted">ยังไม่มี</p>
            ) : (
              <ul className="lines">
                {data.reviews.map((v) => (
                  <li key={v.id}>
                    <strong>
                      {v.shop}
                      {v.kind !== 'wrong_code' && ` · ${v.branch || 'สาขาหลัก'}`}
                    </strong>{' '}
                    <span className="pill">{KIND[v.kind] ?? v.kind}</span>
                    <div className="small">{v.note}</div>
                    <div className="muted small">
                      {when(v.closedAt)} · {v.closedBy}
                    </div>
                  </li>
                ))}
              </ul>
            )}
          </section>
        </>
      )}
    </main>
  );
}

function CloseForm({ cancel, run }: { cancel: () => void; run: (note: string) => Promise<void> }) {
  const [note, setNote] = useState('');
  const [busy, setBusy] = useState(false);
  return (
    <div className="subform">
      <label className="field">
        ตรวจแล้วพบอะไร ทำอะไรไป
        <input
          value={note}
          maxLength={500}
          onChange={(e) => setNote(e.target.value)}
          placeholder="เช่น โทรคุยกับร้านแล้ว เครื่องสแกนเสีย เปลี่ยนรหัสสาขาให้แล้ว"
        />
      </label>
      <div className="row">
        <button
          className="btn small"
          disabled={note.trim().length < 3 || busy}
          onClick={async () => {
            setBusy(true);
            await run(note);
            setBusy(false);
          }}
        >
          {busy ? 'กำลังบันทึก…' : 'บันทึกและปิดเรื่อง'}
        </button>
        <button className="btn ghost small" onClick={cancel}>
          ยกเลิก
        </button>
      </div>
    </div>
  );
}
