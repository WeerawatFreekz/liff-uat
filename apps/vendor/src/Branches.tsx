import { useCallback, useEffect, useState } from 'react';
import { ApiError, can, vendor, type MyShop, type OwnBranch } from './api';

// The shop's branches: their codes, and closing one for a while.
export function BranchesPage({ shop }: { shop: MyShop }) {
  const [data, setData] = useState<{ hours: string; branches: OwnBranch[] } | null>(null);
  const [error, setError] = useState('');
  const [said, setSaid] = useState('');
  const edit = can(shop, 'shop.branches_edit');

  const load = useCallback(() => vendor.branches(shop.id).then(setData, (e: ApiError) => setError(e.message)), [shop.id]);
  useEffect(() => void load(), [load]);

  const put = (b: OwnBranch, words: string) => {
    setData((d) => d && { ...d, branches: d.branches.map((x) => (x.id === b.id ? b : x)) });
    setSaid(words);
  };

  return (
    <>
      <div className="head-row">
        <h1>สาขา</h1>
        {edit && shop.allBranches && (
          <a className="btn" href="#/branches/new">
            + เปิดสาขาใหม่
          </a>
        )}
      </div>
      <p className="muted">รหัสสาขาให้พนักงานกรอกบนมือถือลูกค้าตอนใช้คูปอง อย่าบอกลูกค้า ถ้ารหัสหลุด ติดต่อทีมงาน SLUXPOP ให้เปลี่ยน</p>
      {error && (
        <p className="alert bad" role="alert">
          {error}
        </p>
      )}
      <p className={said ? 'alert good' : ''} role="status">
        {said}
      </p>
      {!data && !error && <p className="muted">กำลังโหลด…</p>}
      {data && (
        <ul className="list">
          {data.branches.map((b) => (
            <BranchCard key={b.id} shop={shop} b={b} hours={data.hours} edit={edit} onDone={put} />
          ))}
        </ul>
      )}
    </>
  );
}

function BranchCard({
  shop,
  b,
  hours,
  edit,
  onDone,
}: {
  shop: MyShop;
  b: OwnBranch;
  hours: string;
  edit: boolean;
  onDone: (b: OwnBranch, said: string) => void;
}) {
  const [code, setCode] = useState(false);
  const [mode, setMode] = useState<'' | 'edit' | 'close'>('');
  const [name, setName] = useState(b.name);
  const [own, setOwn] = useState(b.hours);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');

  const run = async (change: { name?: string; hours?: string; paused?: boolean }, said: string) => {
    setBusy(true);
    setError('');
    try {
      onDone(await vendor.changeBranch(shop.id, b.id, change), said);
      setMode('');
    } catch (e) {
      setError((e as ApiError).message);
    } finally {
      setBusy(false);
    }
  };
  const where = [b.place && b.place !== b.name ? b.place : '', b.floor, b.district, b.province].filter(Boolean).join(', ');

  return (
    <li className="card stack">
      <div className="card-head">
        <h2>{b.name}</h2>
        {b.paused ? <span className="tag warn">ปิดชั่วคราว</span> : <span className="tag good">เปิดอยู่</span>}
      </div>
      <p className="muted">
        {where}
        <br />
        {b.hours || hours}
        {!b.paused && (
          <>
            <br />
            {b.coupons ? `คูปองที่แจกอยู่ ${b.coupons} ใบ` : 'ยังไม่มีคูปองที่แจกอยู่'}
          </>
        )}
      </p>
      {b.paused && !b.byShop && <p className="alert warn">ทีมงาน SLUXPOP ปิดไว้: {b.pausedNote} ติดต่อทีมงานเพื่อเปิดอีกครั้ง</p>}
      {code && (
        <p className="big-code" aria-live="polite">
          <span className="muted small">รหัสสาขา</span>
          {b.code}
        </p>
      )}
      {error && (
        <p className="alert bad" role="alert">
          {error}
        </p>
      )}
      {mode === 'close' && (
        <div className="ask">
          <p>ลูกค้าจะใช้คูปองที่สาขานี้ไม่ได้จนกว่าจะเปิดอีกครั้ง คูปองที่ใช้ได้หลายสาขายังใช้ที่สาขาอื่นได้</p>
          <div className="acts">
            <button className="btn" disabled={busy} onClick={() => void run({ paused: true }, `ปิดสาขา${b.name}ชั่วคราวแล้ว`)}>
              ปิดชั่วคราว
            </button>
            <button className="btn ghost" onClick={() => setMode('')}>
              ไม่ปิด
            </button>
          </div>
        </div>
      )}
      {mode === 'edit' && (
        <form
          className="form"
          onSubmit={(e) => {
            e.preventDefault();
            void run({ name, hours: own }, 'บันทึกแล้ว');
          }}
        >
          <label className="field">
            ชื่อสาขา
            <input value={name} maxLength={80} onChange={(e) => setName(e.target.value)} />
          </label>
          <label className="field">
            เวลาเปิดปิด
            <input value={own} maxLength={100} placeholder={hours} onChange={(e) => setOwn(e.target.value)} />
            <span className="muted small plain">เว้นว่างไว้ ใช้เวลาเดียวกับร้าน</span>
          </label>
          <div className="acts">
            <button className="btn" disabled={busy || !name.trim()}>
              บันทึก
            </button>
            <button className="btn ghost" type="button" onClick={() => setMode('')}>
              ยกเลิก
            </button>
          </div>
        </form>
      )}
      {!mode && (
        <div className="acts">
          <button className="btn ghost" aria-expanded={code} onClick={() => setCode(!code)}>
            {code ? 'ซ่อนรหัส' : 'ดูรหัสสาขา'}
          </button>
          {edit && (
            <button className="btn ghost" onClick={() => setMode('edit')}>
              แก้ไข
            </button>
          )}
          {edit && !b.paused && (
            <button className="btn ghost" onClick={() => setMode('close')}>
              ปิดชั่วคราว
            </button>
          )}
          {edit && b.paused && b.byShop && (
            <button className="btn" disabled={busy} onClick={() => void run({ paused: false }, `เปิดสาขา${b.name}อีกครั้งแล้ว`)}>
              เปิดอีกครั้ง
            </button>
          )}
        </div>
      )}
    </li>
  );
}
