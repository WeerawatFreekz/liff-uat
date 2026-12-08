// Places, the shops' branches at them, choosing a coupon's branches and their
// seats, and the report of customers by place.
import { useCallback, useEffect, useId, useState, type FormEvent } from 'react';
import { api, type Branch, type BranchesData, type Campaign, type Place, type Workspace } from './api';
import { downloadCSV } from './Codes';
import { ProvinceOptions, useRegions } from './Places';

const num = (n: number) => n.toLocaleString('th-TH');
const today = () => new Date().toLocaleDateString('sv-SE');

export interface BranchStore {
  data: BranchesData | null;
  err: string;
  reload: () => Promise<void>;
}

export function useBranches(onAuthError: (e: unknown) => boolean): BranchStore {
  const [data, setData] = useState<BranchesData | null>(null);
  const [err, setErr] = useState('');
  const reload = useCallback(async () => {
    try {
      setData(await api.branches());
      setErr('');
    } catch (e) {
      if (!onAuthError(e)) setErr((e as Error).message);
    }
  }, [onAuthError]);
  useEffect(() => {
    reload();
  }, [reload]);
  return { data, err, reload };
}

// Everything customers of a place can be grouped by.
const allTags = (p: Place) => [p.name, p.province, ...p.tags];

interface PageProps {
  notify: (m: string) => void;
  onAuthError: (e: unknown) => boolean;
}

// Runs a change, then loads the lists again; returns what to show if it failed.
function useSave(store: BranchStore, { notify, onAuthError }: PageProps) {
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState('');
  async function run(change: () => Promise<unknown>, done: string) {
    setErr('');
    setBusy(true);
    try {
      await change();
      await store.reload();
      notify(done);
      return true;
    } catch (e) {
      if (!onAuthError(e)) setErr((e as Error).message);
      return false;
    } finally {
      setBusy(false);
    }
  }
  return { busy, err, setErr, run };
}

// ---------------------------------------------------------------------------
// places

export function PlacesCard({ store, ...page }: { store: BranchStore } & PageProps) {
  const [editing, setEditing] = useState<string | null>(null); // a place's id, '' = a new one
  const { busy, err, run } = useSave(store, page);
  const places = store.data?.places ?? [];
  const count = (id: string) => store.data?.branches.filter((b) => b.placeId === id).length ?? 0;

  return (
    <section className="card form">
      <div className="head">
        <div>
          <h2>สถานที่</h2>
          <p className="muted small">ใช้ร่วมกันได้ทุกร้าน ชื่อ จังหวัด และ tag ใช้จัดกลุ่มลูกค้าตามที่ที่เขารับหรือใช้คูปอง</p>
        </div>
        {editing !== '' && (
          <button className="btn small" onClick={() => setEditing('')}>
            + เพิ่มสถานที่
          </button>
        )}
      </div>
      {store.err && <p className="err">{store.err}</p>}
      {err && <p className="err">{err}</p>}
      {editing === '' && <PlaceForm store={store} close={() => setEditing(null)} {...page} />}
      {store.data && !places.length && editing !== '' && <p className="muted small">ยังไม่มีสถานที่ เพิ่มก่อน แล้วจึงเพิ่มสาขาของร้านได้</p>}
      <ul className="lines">
        {places.map((p) =>
          editing === p.id ? (
            <li key={p.id}>
              <PlaceForm place={p} store={store} close={() => setEditing(null)} {...page} />
            </li>
          ) : (
            <li key={p.id} className="line">
              <div className="grow">
                <strong>{p.name}</strong>
                <p className="muted small">
                  {[p.province, ...p.tags].join(', ')} · {num(count(p.id))} สาขา{p.lat == null && ' · ยังไม่มีพิกัด'}
                </p>
              </div>
              <button className="btn ghost small" aria-label={`แก้ไข ${p.name}`} onClick={() => setEditing(p.id)}>
                แก้ไข
              </button>
              {count(p.id) === 0 && (
                <button
                  className="btn danger small"
                  aria-label={`ลบ ${p.name}`}
                  disabled={busy}
                  onClick={() => window.confirm(`ลบสถานที่ "${p.name}" ?`) && run(() => api.deletePlace(p.id), 'ลบสถานที่แล้ว')}
                >
                  ลบ
                </button>
              )}
            </li>
          ),
        )}
      </ul>
    </section>
  );
}

// "13.766, 100.642", as Google Maps copies it. undefined = cannot be read.
export function parsePosition(s: string): { lat: number | null; lng: number | null } | undefined {
  if (!s.trim()) return { lat: null, lng: null };
  const m = s.trim().match(/^\(?\s*(-?\d+(?:\.\d+)?)\s*,\s*(-?\d+(?:\.\d+)?)\s*\)?$/);
  if (!m || Math.abs(+m[1]) > 90 || Math.abs(+m[2]) > 180) return undefined;
  return { lat: +m[1], lng: +m[2] };
}

function PlaceForm({ place, store, close, ...page }: { place?: Place; store: BranchStore; close: () => void } & PageProps) {
  const regions = useRegions();
  const [name, setName] = useState(place?.name ?? '');
  const [province, setProvince] = useState(place?.province ?? '');
  const [tags, setTags] = useState(place?.tags.join(', ') ?? '');
  const [position, setPosition] = useState(place?.lat != null ? `${place.lat}, ${place.lng}` : '');
  const { busy, err, setErr, run } = useSave(store, page);

  async function save(e: FormEvent) {
    e.preventDefault();
    const at = parsePosition(position);
    if (!name.trim()) return setErr('กรุณาใส่ชื่อสถานที่');
    if (!province) return setErr('กรุณาเลือกจังหวัด');
    if (!at) return setErr('พิกัดต้องเป็นตัวเลขสองตัวคั่นด้วยจุลภาค เช่น 13.766, 100.642');
    const body = { name, province, tags: tags.split(',').map((t) => t.trim()).filter(Boolean), ...at };
    if (await run(() => api.savePlace(place?.id ?? null, body), 'บันทึกสถานที่แล้ว')) close();
  }

  return (
    <form className="subform" onSubmit={save}>
      <div className="grid2">
        <label className="field">
          ชื่อสถานที่
          <input value={name} onChange={(e) => setName(e.target.value)} maxLength={80} placeholder="เดอะมอลล์บางกะปิ" autoFocus />
        </label>
        <label className="field">
          จังหวัด
          <select value={province} onChange={(e) => setProvince(e.target.value)}>
            <option value="">เลือกจังหวัด</option>
            {place && !regions.length && <option>{place.province}</option>}
            <ProvinceOptions regions={regions} />
          </select>
        </label>
        <label className="field">
          <span>
            tag อื่นๆ <span className="hint">เขต ย่าน หรือถนน คั่นด้วยจุลภาค</span>
          </span>
          <input value={tags} onChange={(e) => setTags(e.target.value)} placeholder="บางกะปิ, รามคำแหง" />
        </label>
        <label className="field">
          <span>
            พิกัด <span className="hint">ไม่บังคับ คัดลอกจาก Google Maps</span>
          </span>
          <input value={position} onChange={(e) => setPosition(e.target.value)} placeholder="13.766, 100.642" inputMode="text" />
        </label>
      </div>
      {err && <p className="err">{err}</p>}
      <div className="row end">
        <button type="button" className="btn ghost small" onClick={close}>
          ยกเลิก
        </button>
        <button className="btn small" disabled={busy}>
          {busy ? 'กำลังบันทึก…' : 'บันทึกสถานที่'}
        </button>
      </div>
    </form>
  );
}

// ---------------------------------------------------------------------------
// a shop's branches

export function ShopBranches({ shop, store, ...page }: { shop: Workspace; store: BranchStore } & PageProps) {
  const [editing, setEditing] = useState<string | null>(null); // a branch's id, '' = a new one
  const { busy, err, run } = useSave(store, page);
  if (!store.data) return null;
  const { places } = store.data;
  const list = store.data.branches.filter((b) => b.workspaceId === shop.id);

  return (
    <div className="branches">
      <div className="head">
        <h3>สาขา{list.length > 0 && ` (${num(list.length)})`}</h3>
        {editing !== '' && (
          <button className="btn ghost small" aria-label={`เพิ่มสาขาของ ${shop.name}`} disabled={!places.length} onClick={() => setEditing('')}>
            + เพิ่มสาขา
          </button>
        )}
      </div>
      {!places.length && <p className="muted small">เพิ่มสถานที่ก่อน จึงจะเพิ่มสาขาได้</p>}
      {err && <p className="err">{err}</p>}
      <ul className="lines">
        {list.map((b) =>
          editing === b.id ? (
            <li key={b.id}>
              <BranchForm branch={b} shop={shop} places={places} store={store} close={() => setEditing(null)} {...page} />
            </li>
          ) : (
            <li key={b.id} className="line">
              <div className="grow">
                <strong>{b.name}</strong>
                <p className="muted small">{places.find((p) => p.id === b.placeId)?.name}</p>
              </div>
              <span className="mono small">{b.redeemCode}</span>
              <button className="btn ghost small" aria-label={`แก้ไขสาขา ${b.name}`} onClick={() => setEditing(b.id)}>
                แก้ไข
              </button>
              <button
                className="btn danger small"
                aria-label={`ลบสาขา ${b.name}`}
                disabled={busy}
                onClick={() => window.confirm(`ลบสาขา "${b.name}" ของ ${shop.name} ?`) && run(() => api.deleteBranch(shop.id, b.id), 'ลบสาขาแล้ว')}
              >
                ลบ
              </button>
            </li>
          ),
        )}
      </ul>
      {editing === '' && <BranchForm shop={shop} places={places} store={store} close={() => setEditing(null)} {...page} />}
    </div>
  );
}

function BranchForm({
  branch,
  shop,
  places,
  store,
  close,
  ...page
}: { branch?: Branch; shop: Workspace; places: Place[]; store: BranchStore; close: () => void } & PageProps) {
  const [name, setName] = useState(branch?.name ?? '');
  const [placeId, setPlaceId] = useState(branch?.placeId ?? '');
  const [code, setCode] = useState(branch?.redeemCode ?? '');
  const { busy, err, setErr, run } = useSave(store, page);

  async function save(e: FormEvent) {
    e.preventDefault();
    if (!name.trim()) return setErr('กรุณาใส่ชื่อสาขา');
    if (!placeId) return setErr('กรุณาเลือกสถานที่');
    if (code.length < 4 || /\s/.test(code)) return setErr('รหัสต้องยาว 4–32 ตัว และไม่มีช่องว่าง');
    if (await run(() => api.saveBranch(shop.id, branch?.id ?? null, { name, placeId, redeemCode: code }), 'บันทึกสาขาแล้ว')) close();
  }

  return (
    <form className="subform" onSubmit={save}>
      <div className="grid2">
        <label className="field">
          <span>
            ชื่อสาขา <span className="hint">ลูกค้าเห็นเป็น "สาขา{name.trim() || '…'}"</span>
          </span>
          <input value={name} onChange={(e) => setName(e.target.value)} maxLength={80} placeholder="บางกะปิ" autoFocus />
        </label>
        <label className="field">
          สถานที่
          <select value={placeId} onChange={(e) => setPlaceId(e.target.value)}>
            <option value="">เลือกสถานที่</option>
            {places.map((p) => (
              <option key={p.id} value={p.id}>
                {p.name}
              </option>
            ))}
          </select>
        </label>
        <label className="field">
          <span>
            รหัสยืนยันของสาขา <span className="hint">ห้ามซ้ำกับสาขาอื่นหรือรหัสกลางของร้าน</span>
          </span>
          <input value={code} onChange={(e) => setCode(e.target.value)} maxLength={32} autoComplete="off" spellCheck={false} />
        </label>
      </div>
      {err && <p className="err">{err}</p>}
      <div className="row end">
        <button type="button" className="btn ghost small" onClick={close}>
          ยกเลิก
        </button>
        <button className="btn small" disabled={busy}>
          {busy ? 'กำลังบันทึก…' : 'บันทึกสาขา'}
        </button>
      </div>
    </form>
  );
}

// ---------------------------------------------------------------------------
// campaign form: where the coupon works, and the seats of each branch

export interface BranchPick {
  per: boolean; // seats per branch; false = the branches share the coupon's seats
  quota: Record<string, string>; // chosen branch -> its seats as typed
}

export const initialPick = (c?: Campaign): BranchPick => ({
  per: c?.branches.length ? c.byBranch : true,
  quota: Object.fromEntries((c?.branches ?? []).map((b) => [b.id, b.quota == null ? '' : String(b.quota)])),
});

export const picked = (p: BranchPick) => Object.keys(p.quota).length > 0;
// Seats added up; null = not per branch, the coupon's own number counts.
export const pickTotal = (p: BranchPick) =>
  p.per && picked(p) ? Object.values(p.quota).reduce((a, q) => a + (Number(q) || 0), 0) : null;
export const pickBody = (p: BranchPick) =>
  Object.entries(p.quota)
    .sort(([a], [b]) => a.localeCompare(b))
    .map(([id, q]) => ({ id, quota: p.per ? Number(q) : null }));

export function validatePick(p: BranchPick, importSeats: number | null): string {
  const total = pickTotal(p);
  if (total == null) return '';
  if (Object.values(p.quota).some((q) => !(Number.isInteger(Number(q)) && Number(q) > 0)))
    return 'ใส่จำนวนสิทธิ์ของแต่ละสาขาเป็นจำนวนเต็มมากกว่า 0';
  if (importSeats != null && importSeats !== total)
    return `สิทธิ์ทุกสาขารวมกัน ${num(total)} แต่นำเข้ารหัส ${num(importSeats)} รหัส ต้องเท่ากัน`;
  return '';
}

export function BranchesField({
  shopId,
  store,
  value,
  onChange,
  started,
  wasPerBranch,
}: {
  shopId: string; // '' = a shop not made yet
  store: BranchStore;
  value: BranchPick;
  onChange: (p: BranchPick) => void;
  started: boolean; // someone has pressed: seats are fixed
  wasPerBranch: boolean;
}) {
  const radio = useId();
  const list = store.data?.branches.filter((b) => b.workspaceId === shopId) ?? [];
  const place = (id: string) => store.data?.places.find((p) => p.id === id);
  const fixed = started && wasPerBranch;
  const total = pickTotal(value);

  const toggle = (id: string) => {
    const quota = { ...value.quota };
    if (id in quota) delete quota[id];
    else quota[id] = '';
    onChange({ per: started ? false : value.per, quota });
  };

  return (
    <fieldset className="codes">
      <legend>สาขาที่ใช้ได้</legend>
      {store.err && <p className="err">{store.err}</p>}
      {!store.data && !store.err && <p className="muted small">กำลังโหลด…</p>}
      {store.data && !list.length && (
        <p className="muted small">ร้านนี้ยังไม่มีสาขา เพิ่มได้ที่เมนู "ร้านค้า / สาขา" ถ้าไม่มีสาขา คูปองใช้รหัสกลางของร้าน</p>
      )}
      {list.length > 0 && (
        <>
          <p className="muted small">
            {fixed ? 'มีคนกดรับสิทธิ์แล้ว จึงแก้สาขาและจำนวนสิทธิ์ต่อสาขาไม่ได้' : 'ไม่เลือก = ไม่ผูกกับสาขา ใช้รหัสกลางของร้านหรือรหัสของสาขาไหนก็ได้'}
          </p>
          {picked(value) && (
            <div className="choices">
              <label className={`choice${value.per ? ' on' : ''}`}>
                <input type="radio" name={radio} checked={value.per} disabled={started} onChange={() => onChange({ ...value, per: true })} />
                <span>
                  แยกสิทธิ์ต่อสาขา
                  <span className="hint">ลูกค้าเลือกสาขาก่อนรับ เห็นเฉพาะสิทธิ์ของสาขานั้น และใช้ได้ที่สาขานั้นเท่านั้น</span>
                </span>
              </label>
              <label className={`choice${value.per ? '' : ' on'}`}>
                <input type="radio" name={radio} checked={!value.per} disabled={started} onChange={() => onChange({ ...value, per: false })} />
                <span>
                  ใช้สิทธิ์รวมกัน
                  <span className="hint">ไม่จำกัดต่อสาขา รับแล้วใช้ที่สาขาไหนก็ได้ที่เลือกไว้</span>
                </span>
              </label>
            </div>
          )}
          <ul className="lines">
            {list.map((b) => {
              const on = b.id in value.quota;
              return (
                <li key={b.id} className="line">
                  <label className="check-line grow">
                    <input type="checkbox" checked={on} disabled={fixed} onChange={() => toggle(b.id)} />
                    <span>
                      {b.name}
                      <span className="hint">{place(b.placeId) && allTags(place(b.placeId)!).join(', ')}</span>
                    </span>
                  </label>
                  {on && value.per && (
                    <label className="quota">
                      <input
                        type="number"
                        min={1}
                        step={1}
                        aria-label={`จำนวนสิทธิ์ของสาขา ${b.name}`}
                        value={value.quota[b.id]}
                        disabled={fixed}
                        onChange={(e) => onChange({ ...value, quota: { ...value.quota, [b.id]: e.target.value } })}
                      />
                      สิทธิ์
                    </label>
                  )}
                </li>
              );
            })}
          </ul>
          {total != null && (
            <p className="small" role="status">
              รวมทุกสาขา <b>{num(total)}</b> สิทธิ์ <span className="muted">(ลูกค้าไม่เห็นยอดรวมนี้)</span>
            </p>
          )}
        </>
      )}
    </fieldset>
  );
}

// ---------------------------------------------------------------------------
// report: customers by tag, and what became of each branch's coupons

export function PlaceReport({ onAuthError }: { onAuthError: (e: unknown) => boolean }) {
  const { data, err } = useBranches(onAuthError);
  const [shops, setShops] = useState<Workspace[]>([]);
  useEffect(() => {
    let on = true;
    api.workspaces().then(
      (w) => on && setShops(w),
      () => {}, // only the shops' names
    );
    return () => {
      on = false;
    };
  }, []);
  if (err) return <p className="err">{err}</p>;
  if (!data) return <p className="muted">กำลังโหลด…</p>;

  // Tags nobody has come for yet are listed too, at the end.
  const counted = new Set(data.tags.map((t) => t.tag));
  const tags = [
    ...data.tags,
    ...[...new Set(data.places.flatMap(allTags))].filter((t) => !counted.has(t)).map((tag) => ({ tag, people: 0, agreed: 0 })),
  ];
  const branches = data.branches
    .map((b) => ({ ...b, shop: shops.find((s) => s.id === b.workspaceId)?.name ?? '', place: data.places.find((p) => p.id === b.placeId)! }))
    .sort((a, b) => b.taken + b.used - a.taken - a.used || a.shop.localeCompare(b.shop, 'th') || a.name.localeCompare(b.name, 'th'));

  return (
    <>
      <section className="stack-lg">
        <div className="head">
          <div>
            <h2>แยกตาม tag สถานที่</h2>
            <p className="muted small">
              นับลูกค้าที่เลือกรับหรือใช้คูปองที่สาขาในสถานที่นั้น คนเดียวนับได้หลาย tag จึงรวมยอดข้ามแถวไม่ได้
            </p>
          </div>
          <button
            className="btn"
            disabled={!tags.length}
            onClick={() =>
              downloadCSV(`place-tags-${today()}.csv`, [
                ['tag', 'ลูกค้า (คน)', 'ยินยอมรับข่าวทาง LINE (คน)'],
                ...tags.map((t) => [t.tag, t.people, t.agreed]),
              ])
            }
          >
            ดาวน์โหลด CSV
          </button>
        </div>
        <div className="card table-card tall">
          {tags.length > 0 ? (
            <table>
              <thead>
                <tr>
                  <th>tag</th>
                  <th className="right">ลูกค้า (คน)</th>
                  <th className="right">ยินยอมรับข่าว (คน)</th>
                </tr>
              </thead>
              <tbody>
                {tags.map((t) => (
                  <tr key={t.tag}>
                    <td>
                      <strong>{t.tag}</strong>
                    </td>
                    <td className="num right">{num(t.people)}</td>
                    <td className="num right">{num(t.agreed)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          ) : (
            <p className="muted none">ยังไม่มีสถานที่ เพิ่มได้ที่เมนู "ร้านค้า / สาขา"</p>
          )}
        </div>
      </section>
      {branches.length > 0 && (
        <section className="stack-lg">
          <div className="head">
            <div>
              <h2>แยกตามสาขา</h2>
              <p className="muted small">"เลือกรับ" นับเฉพาะคูปองที่แยกสิทธิ์ต่อสาขา "ใช้ที่สาขา" นับทุกใบที่พนักงานยืนยันด้วยรหัสของสาขา</p>
            </div>
            <button
              className="btn"
              onClick={() =>
                downloadCSV(`branches-${today()}.csv`, [
                  ['ร้าน', 'สาขา', 'สถานที่', 'จังหวัด', 'tag', 'เลือกรับ (ใบ)', 'ใช้ที่สาขา (ใบ)'],
                  ...branches.map((b) => [b.shop, b.name, b.place.name, b.place.province, b.place.tags.join(', '), b.taken, b.used]),
                ])
              }
            >
              ดาวน์โหลด CSV
            </button>
          </div>
          <div className="card table-card tall">
            <table>
              <thead>
                <tr>
                  <th>สาขา</th>
                  <th>สถานที่</th>
                  <th className="right">เลือกรับ (ใบ)</th>
                  <th className="right">ใช้ที่สาขา (ใบ)</th>
                </tr>
              </thead>
              <tbody>
                {branches.map((b) => (
                  <tr key={b.id}>
                    <td>
                      <strong>{b.name}</strong>
                      <p className="muted small">{b.shop}</p>
                    </td>
                    <td>
                      {b.place.name}
                      <p className="muted small">{[b.place.province, ...b.place.tags].join(', ')}</p>
                    </td>
                    <td className="num right">{num(b.taken)}</td>
                    <td className="num right">{num(b.used)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </section>
      )}
    </>
  );
}
