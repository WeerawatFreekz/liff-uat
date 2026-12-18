// Places, the shops' branches at them, choosing a coupon's branches and their
// seats, and the report of customers by place.
import { useCallback, useEffect, useId, useState, type ReactNode } from 'react';
import { api, placeKinds, type Area, type Branch, type BranchesData, type Campaign, type I18n, type Place, type PlaceKind, type Workspace } from './api';
import { downloadCSV } from './Codes';
import { LangFields } from './Translations';
import { DistrictField, ProvinceOptions, useProvince, useRegions } from './Places';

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

/** The places page: its header and the list (the page frame is in ShopsPage.tsx). */
export function PlacesCard({ store, ...page }: { store: BranchStore } & PageProps) {
  const [editing, setEditing] = useState<string | null>(null); // a place's id, '' = a new one
  const { busy, err, run } = useSave(store, page);
  const places = store.data?.places ?? [];
  const count = (id: string) => store.data?.branches.filter((b) => b.placeId === id).length ?? 0;

  return (
    <>
      <div className="head">
        <div>
          <h1>สถานที่ / ห้าง</h1>
          <p className="muted small">ห้าง ย่าน หรือร้านเดี่ยวนอกห้าง เพิ่มครั้งเดียว ทุกร้านเลือกใช้ร่วมกันได้ ใส่ตำแหน่งบนแผนที่ด้วย ลูกค้าที่กด "ใกล้ฉัน" จะเจอ</p>
        </div>
        {editing !== '' && (
          <button className="btn" onClick={() => setEditing('')}>
            + เพิ่มสถานที่
          </button>
        )}
      </div>
      <section className="card form">
      {store.err && <p className="err">{store.err}</p>}
      {err && <p className="err">{err}</p>}
      {editing === '' && <PlaceForm store={store} close={() => setEditing(null)} {...page} />}
      {store.data && !places.length && editing !== '' && <p className="muted small">ยังไม่มีสถานที่ เพิ่มที่นี่ หรือเพิ่มพร้อมสาขาของร้านก็ได้</p>}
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
                  {placeKinds.find(([k]) => k === p.kind)?.[1]} · {[p.province, ...p.tags].join(', ')}
                  {p.linkName && ` · /${p.linkName}`} · {num(count(p.id))} สาขา
                  {p.lat != null && (
                    <>
                      {' · '}
                      <a href={mapsAt(p.lat, p.lng!)} target="_blank" rel="noreferrer">
                        ดูบนแผนที่
                      </a>
                      {` · รัศมี ${metres(p.radius)}`}
                    </>
                  )}
                </p>
                {!p.linkName && (p.kind === 'mall' || p.kind === 'market') && <span className="pill draft wrap">ยังไม่ได้กันชื่อลิงก์ ใส่ชื่อภาษาอังกฤษหรือชื่อลิงก์</span>}
                {p.lat == null && <span className="pill draft wrap">ยังไม่มีตำแหน่ง ลูกค้าที่กด "ใกล้ฉัน" จะไม่เจอ</span>}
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
    </>
  );
}

const metres = (m: number) => (m < 1000 ? `${num(m)} ม.` : `${num(m / 1000)} กม.`);
const radii: [number, string][] = [
  [1000, 'ห้างใหญ่'],
  [500, 'ย่าน / ถนน / ตลาด'],
  [200, 'ร้านค้า / Store นอกห้าง'],
];

// "13.766, 100.642", as Google Maps copies it, or a Google Maps link with the
// position in it. undefined = cannot be read.
export function parsePosition(s: string): { lat: number | null; lng: number | null } | undefined {
  const text = s.trim();
  if (!text) return { lat: null, lng: null };
  const n = '(-?\\d{1,3}(?:\\.\\d+)?)';
  const ways = [
    new RegExp(`^\\(?\\s*${n}\\s*,\\s*${n}\\s*\\)?$`), // 13.766, 100.642
    new RegExp(`!3d${n}!4d${n}`), // the pin of a place's link
    new RegExp(`[?&](?:q|query|ll|destination|center)=${n}(?:,|%2C)\\s*${n}`, 'i'),
    new RegExp(`@${n},${n}`), // where the map was looking
  ];
  for (const re of ways) {
    const m = text.match(re);
    if (m && Math.abs(+m[1]) <= 90 && Math.abs(+m[2]) <= 180) return { lat: +m[1], lng: +m[2] };
  }
  return undefined;
}

// A short link (maps.app.goo.gl) has no position in it until it is opened.
const isShortMapLink = (s: string) => /goo\.gl\/|g\.co\/kgs/i.test(s);
const mapsSearch = (q: string) => `https://www.google.com/maps/search/?api=1&query=${encodeURIComponent(q)}`;
const mapsAt = (lat: number, lng: number) => `https://www.google.com/maps/search/?api=1&query=${lat},${lng}`;

// A small form that can sit inside the campaign form, where a real <form>
// may not: Enter saves this one, not the campaign.
function SubForm({
  label,
  saveLabel,
  busy,
  err,
  onSave,
  onCancel,
  children,
}: {
  label: string;
  saveLabel: string;
  busy: boolean;
  err: string;
  onSave: () => void;
  onCancel: () => void;
  children: ReactNode;
}) {
  return (
    <div
      className="subform"
      role="group"
      aria-label={label}
      onKeyDown={(e) => {
        if (e.key !== 'Enter' || !(e.target instanceof HTMLInputElement)) return;
        e.preventDefault();
        if (!busy && !e.nativeEvent.isComposing) onSave();
      }}
    >
      {children}
      {err && (
        <p className="err" role="alert">
          {err}
        </p>
      )}
      <div className="row end">
        <button type="button" className="btn ghost small" onClick={onCancel}>
          ยกเลิก
        </button>
        <button type="button" className="btn small" disabled={busy} onClick={onSave}>
          {busy ? 'กำลังบันทึก…' : saveLabel}
        </button>
      </div>
    </div>
  );
}

interface PlaceDraft {
  name: string;
  province: string;
  tags: string;
  position: string;
  radius: string;
  i18n: I18n;
  custom: boolean; // the radius is typed, not one of radii
  kind: PlaceKind | '';
  areaId: string;
  district: string;
  linkName: string;
}
const placeDraft = (p?: Place): PlaceDraft => ({
  name: p?.name ?? '',
  province: p?.province ?? '',
  tags: p?.tags.join(', ') ?? '',
  position: p?.lat != null ? `${p.lat}, ${p.lng}` : '',
  radius: String(p?.radius ?? 1000),
  i18n: p?.i18n ?? {},
  custom: !!p && !radii.some(([m]) => m === p.radius),
  kind: p?.kind ?? '',
  areaId: p?.areaId ?? '',
  district: p?.district ?? '',
  linkName: p?.linkName ?? '',
});

// What to save, or what is wrong.
function placeBody(d: PlaceDraft): Omit<Place, 'id'> | string {
  const at = parsePosition(d.position);
  if (!d.name.trim()) return 'กรุณาใส่ชื่อสถานที่';
  if (!d.province) return 'กรุณาเลือกจังหวัด';
  if (!at)
    return isShortMapLink(d.position)
      ? 'ลิงก์แบบย่อ (maps.app.goo.gl) ไม่มีตำแหน่งในลิงก์ ให้เปิดลิงก์ก่อน แล้วคัดลอกลิงก์จากช่องที่อยู่ด้านบนของเบราว์เซอร์มาวางแทน'
      : 'อ่านตำแหน่งไม่ได้ วางลิงก์จาก Google Maps หรือตัวเลขสองตัว เช่น 13.766, 100.642';
  if (!d.kind) return 'กรุณาเลือกชนิดของสถานที่';
  const radius = Number(d.radius);
  if (!(Number.isInteger(radius) && radius >= 50 && radius <= 5000)) return 'ระยะต้องเป็นตัวเลข 50–5,000 เมตร';
  return { name: d.name, province: d.province, tags: d.tags.split(',').map((t) => t.trim()).filter(Boolean), ...at, radius, i18n: d.i18n, kind: d.kind, areaId: d.areaId, district: d.district, linkName: d.linkName };
}

// inBranch: inside a new branch, whose own names in other languages are under
// it; the place's can be added later in "สถานที่".
function PlaceFields({
  value,
  onChange,
  autoFocus,
  inBranch,
}: {
  value: PlaceDraft;
  onChange: (d: PlaceDraft) => void;
  autoFocus?: boolean;
  inBranch?: boolean;
}) {
  const regions = useRegions();
  const areas = useAreas();
  const detail = useProvince(value.province);
  // One from before districts: its tags usually have it. Saved only with the rest.
  useEffect(() => {
    const d = !value.district && detail?.districts.find((x) => value.tags.split(',').some((t) => t.trim() === x.name));
    if (d) onChange({ ...value, district: d.name });
  }, [detail]);
  const set = (k: Exclude<keyof PlaceDraft, 'custom' | 'i18n' | 'kind'>) => (e: { target: { value: string } }) => onChange({ ...value, [k]: e.target.value });
  const name = { label: 'ชื่อสถานที่', value: value.name, maxLength: 80, placeholder: 'เช่น เดอะมอลล์บางกะปิ หรือชื่อร้านนอกห้าง', autoFocus };
  return (
    <>
      {inBranch ? (
        <label className="field">
          {name.label}
          <input value={value.name} onChange={set('name')} maxLength={80} placeholder={name.placeholder} />
        </label>
      ) : (
        <LangFields i18n={value.i18n} setI18n={(i18n) => onChange({ ...value, i18n })} title={{ ...name, onChange: (v) => onChange({ ...value, name: v }) }} />
      )}
      <div className="grid2">
        <label className="field">
          ชนิด
          <select value={value.kind} onChange={(e) => onChange({ ...value, kind: e.target.value as PlaceKind })}>
            <option value="" disabled>
              เลือกชนิด
            </option>
            {placeKinds.map(([k, label]) => (
              <option key={k} value={k}>
                {label}
              </option>
            ))}
          </select>
        </label>
        <label className="field">
          <span>
            จุดที่คนรู้จัก <span className="hint">ไม่บังคับ เพิ่มได้ที่เมนู "ใบสมัคร" แท็บ "พื้นที่"</span>
          </span>
          <select value={value.areaId} onChange={set('areaId')}>
            <option value="">ยังไม่ระบุ</option>
            {areas.map((a) => (
              <option key={a.id} value={a.id}>
                {a.name} ({a.province})
              </option>
            ))}
          </select>
        </label>
        {(value.kind === 'mall' || value.kind === 'market') && (
          <label className="field">
            <span>
              ชื่อลิงก์ <span className="hint">กันไว้ไม่ให้ร้านใช้ ไม่ใส่ = ตั้งจากชื่อภาษาอังกฤษ</span>
            </span>
            <input
              value={value.linkName}
              onChange={(e) => onChange({ ...value, linkName: e.target.value.toLowerCase().trim() })}
              maxLength={30}
              placeholder="เช่น the-mall-bangkapi"
              autoComplete="off"
              spellCheck={false}
            />
          </label>
        )}
        <label className="field">
          จังหวัด
          <select value={value.province} onChange={(e) => onChange({ ...value, province: e.target.value, district: '' })}>
            <option value="">เลือกจังหวัด</option>
            {value.province && !regions.length && <option>{value.province}</option>}
            <ProvinceOptions regions={regions} />
          </select>
        </label>
        <DistrictField of={detail} value={value.district} onChange={(district) => onChange({ ...value, district })} optional />
        <label className="field">
          <span>
            ชื่ออื่นที่คนเรียก <span className="hint">คั่นด้วยจุลภาค ใช้ค้นหา</span>
          </span>
          <input value={value.tags} onChange={set('tags')} placeholder="บางกะปิ, รามคำแหง" />
        </label>
      </div>
      <LocationField value={value.position} onChange={(position) => onChange({ ...value, position })} search={[value.name, value.province].filter(Boolean).join(' ')} />
      <div className="grid2">
        <label className="field">
          <span>
            ขนาดพื้นที่ <span className="hint">ลูกค้าที่อยู่ในระยะนี้นับว่าอยู่ที่นี่ · ถ้าอยู่ติดกับสถานที่อื่น ให้เลือกแคบลง</span>
          </span>
          <select
            value={value.custom ? '' : value.radius}
            onChange={(e) => onChange({ ...value, custom: !e.target.value, radius: e.target.value || value.radius })}
          >
            {radii.map(([m, label]) => (
              <option key={m} value={m}>
                {label} ({metres(m)})
              </option>
            ))}
            <option value="">กำหนดเอง</option>
          </select>
        </label>
        {value.custom && (
          <label className="field">
            <span>
              ระยะ (เมตร) <span className="hint">50–5,000</span>
            </span>
            <input type="number" min={50} max={5000} step={10} value={value.radius} onChange={set('radius')} />
          </label>
        )}
      </div>
    </>
  );
}

function useAreas(): Area[] {
  const [areas, setAreas] = useState<Area[]>([]);
  useEffect(() => {
    let on = true;
    api.areas().then(
      (a) => on && setAreas(a),
      () => {}, // the choices stay empty; everything else on the page works
    );
    return () => {
      on = false;
    };
  }, []);
  return areas;
}

// Where the place is: a Google Maps link or the two numbers, pasted. Opens
// Google Maps at the place's name to find it, and shows what was read so it
// can be checked on the map.
function LocationField({ value, onChange, search }: { value: string; onChange: (v: string) => void; search: string }) {
  const id = useId();
  const at = parsePosition(value);
  const read = at && at.lat != null && at.lng != null ? { lat: at.lat, lng: at.lng } : null;
  return (
    <div className="field location">
      <label htmlFor={id}>
        ตำแหน่งบนแผนที่ <span className="hint">ไม่ใส่ = ลูกค้าที่กด "ใกล้ฉัน" จะไม่เจอที่นี่</span>
      </label>
      <ol className="steps small">
        <li>
          กด{' '}
          <a href={mapsSearch(search || 'ประเทศไทย')} target="_blank" rel="noreferrer">
            เปิด Google Maps{search ? ` ค้นหา "${search}"` : ''}
          </a>{' '}
          แล้วกดเลือกสถานที่ให้ถูกที่
        </li>
        <li>คัดลอกลิงก์จากช่องที่อยู่ด้านบนของเบราว์เซอร์ (หรือคลิกขวาที่จุดบนแผนที่ แล้วกดตัวเลขบรรทัดแรก)</li>
        <li>วางในช่องด้านล่าง ระบบอ่านตำแหน่งให้เอง</li>
      </ol>
      <input
        id={id}
        value={value}
        onChange={(e) => {
          // A link becomes its two numbers, so what is saved can be read.
          const p = parsePosition(e.target.value);
          onChange(p && p.lat != null && /[a-z]/i.test(e.target.value) ? `${p.lat}, ${p.lng}` : e.target.value);
        }}
        placeholder="วางลิงก์ Google Maps หรือ 13.766, 100.642"
        inputMode="url"
        autoComplete="off"
        spellCheck={false}
      />
      {read ? (
        <p className="ok small">
          ได้ตำแหน่งแล้ว{' '}
          <a href={mapsAt(read.lat, read.lng)} target="_blank" rel="noreferrer">
            ตรวจบนแผนที่
          </a>
        </p>
      ) : value.trim() && !at ? (
        <p className="err small">
          {isShortMapLink(value)
            ? 'ลิงก์แบบย่อใช้ไม่ได้ ให้เปิดลิงก์ก่อน แล้วคัดลอกลิงก์จากช่องที่อยู่ของเบราว์เซอร์มาวาง'
            : 'อ่านตำแหน่งไม่ได้ วางลิงก์จาก Google Maps หรือตัวเลขสองตัวคั่นด้วยจุลภาค'}
        </p>
      ) : null}
    </div>
  );
}

function PlaceForm({ place, store, close, ...page }: { place?: Place; store: BranchStore; close: () => void } & PageProps) {
  const [draft, setDraft] = useState(() => placeDraft(place));
  const { busy, err, setErr, run } = useSave(store, page);

  async function save() {
    const body = placeBody(draft);
    if (typeof body === 'string') return setErr(body);
    if (await run(() => api.savePlace(place?.id ?? null, body), 'บันทึกสถานที่แล้ว')) close();
  }

  return (
    <SubForm label={place ? `แก้ไข ${place.name}` : 'สถานที่ใหม่'} saveLabel="บันทึกสถานที่" busy={busy} err={err} onSave={save} onCancel={close}>
      <PlaceFields value={draft} onChange={setDraft} autoFocus />
    </SubForm>
  );
}

// ---------------------------------------------------------------------------
// a shop's branches

export function ShopBranches({
  shop,
  store,
  tag,
  extra,
  ...page
}: {
  shop: Workspace;
  store: BranchStore;
  tag?: (b: Branch) => ReactNode; // beside the name, such as open or closed
  extra?: (b: Branch) => ReactNode; // under the row, such as the help buttons
} & PageProps) {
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
          <button className="btn ghost small" aria-label={`เพิ่มสาขาของ ${shop.name}`} onClick={() => setEditing('')}>
            + เพิ่มสาขา
          </button>
        )}
      </div>
      {err && <p className="err">{err}</p>}
      <ul className="lines">
        {list.map((b) =>
          editing === b.id ? (
            <li key={b.id}>
              <BranchForm branch={b} shop={shop} store={store} close={() => setEditing(null)} {...page} />
            </li>
          ) : (
            <li key={b.id} className="line">
              <div className="grow">
                <strong>{b.name}</strong> {tag?.(b)}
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
              {extra && <div className="line-extra">{extra(b)}</div>}
            </li>
          ),
        )}
      </ul>
      {editing === '' && <BranchForm shop={shop} store={store} close={() => setEditing(null)} {...page} />}
    </div>
  );
}

const NEW_PLACE = '__new__';

// Easy to read out and type: no 0/O or 1/I/L.
function newBranchCode() {
  const abc = 'ABCDEFGHJKMNPQRSTUVWXYZ23456789';
  const r = crypto.getRandomValues(new Uint32Array(6));
  return Array.from(r, (n) => abc[n % abc.length]).join('');
}

const byProvince = (places: Place[]) => {
  const m = new Map<string, Place[]>();
  for (const p of [...places].sort((a, b) => a.name.localeCompare(b.name, 'th'))) m.set(p.province, [...(m.get(p.province) ?? []), p]);
  return [...m].sort(([a], [b]) => (a === 'กรุงเทพมหานคร' ? -1 : b === 'กรุงเทพมหานคร' ? 1 : a.localeCompare(b, 'th')));
};

// The place can be a new one, filled in right here.
function BranchForm({
  branch,
  shop,
  store,
  close,
  onSaved,
  ...page
}: {
  branch?: Branch;
  shop: Pick<Workspace, 'id'>;
  store: BranchStore;
  close: () => void;
  onSaved?: (b: Branch) => void;
} & PageProps) {
  const places = store.data?.places ?? [];
  const [name, setName] = useState(branch?.name ?? '');
  const [named, setNamed] = useState(!!branch); // typed by hand: choosing a place leaves it alone
  const [placeId, setPlaceIdRaw] = useState(branch?.placeId ?? (places.length ? '' : NEW_PLACE));
  const setPlaceId = (id: string) => {
    setPlaceIdRaw(id);
    const p = places.find((x) => x.id === id);
    if (named) return;
    setName(p ? p.name : '');
    // Its names in other languages follow the place's too.
    setI18n((cur) => ({
      en: { ...cur.en, title: p?.i18n.en?.title ?? '' },
      zh: { ...cur.zh, title: p?.i18n.zh?.title ?? '' },
    }));
  };
  const [draft, setDraft] = useState(() => placeDraft());
  const [code, setCode] = useState(branch?.redeemCode ?? (() => newBranchCode()));
  const [i18n, setI18n] = useState(branch?.i18n ?? {});
  const { busy, err, setErr, run } = useSave(store, page);
  const codeId = useId();

  async function save() {
    if (!placeId) return setErr('กรุณาเลือกว่าสาขานี้อยู่ที่ไหน');
    if (!name.trim()) return setErr('กรุณาใส่ชื่อสาขา');
    if (code.length < 4 || /\s/.test(code)) return setErr('รหัสต้องยาว 4–32 ตัว และไม่มีช่องว่าง');
    const place = placeId === NEW_PLACE ? placeBody(draft) : null;
    if (typeof place === 'string') return setErr(place);
    const done = await run(async () => {
      let at = placeId;
      if (place) {
        at = (await api.savePlace(null, place)).id;
        await store.reload();
        setPlaceId(at); // if the branch is refused, the place is not made twice
      }
      const saved = await api.saveBranch(shop.id, branch?.id ?? null, { name, placeId: at, redeemCode: code, i18n });
      onSaved?.(saved);
    }, 'บันทึกสาขาแล้ว');
    if (done) close();
  }

  return (
    <SubForm label={branch ? `แก้ไขสาขา ${branch.name}` : 'สาขาใหม่'} saveLabel="บันทึกสาขา" busy={busy} err={err} onSave={save} onCancel={close}>
      <ol className="form-steps">
        <li>
          <label className="field">
            <span>
              สาขานี้อยู่ที่ไหน <span className="hint">ห้าง ย่าน หรือตึก ไม่มีในรายการ เลือก "+ เพิ่มสถานที่ใหม่"</span>
            </span>
            <select value={placeId} onChange={(e) => setPlaceId(e.target.value)} autoFocus={!branch}>
              <option value="">เลือกสถานที่</option>
              <option value={NEW_PLACE}>+ เพิ่มสถานที่ใหม่</option>
              {byProvince(places).map(([province, list]) => (
                <optgroup key={province} label={province}>
                  {list.map((p) => (
                    <option key={p.id} value={p.id}>
                      {p.name}
                      {p.lat == null ? ' (ยังไม่มีตำแหน่ง)' : ''}
                    </option>
                  ))}
                </optgroup>
              ))}
            </select>
          </label>
          {placeId === NEW_PLACE && (
            <div className="new-place">
              <PlaceFields
                value={draft}
                onChange={(d) => {
                  setDraft(d);
                  if (!named) setName(d.name);
                }}
                inBranch
              />
            </div>
          )}
        </li>
        <li>
          <div className="stack-tight">
            <LangFields
              i18n={i18n}
              setI18n={setI18n}
              title={{
                label: 'ชื่อสาขา',
                hint: `ลูกค้าเห็นเป็น "สาขา${name.trim() || '…'}" · ตั้งให้อัตโนมัติจากสถานที่ แก้ได้`,
                value: name,
                onChange: (v) => {
                  setName(v);
                  setNamed(!!v);
                },
                maxLength: 80,
                placeholder: 'เช่น บางกะปิ',
              }}
            />
          </div>
        </li>
        <li>
          <div className="field">
            <label htmlFor={codeId}>
              รหัสยืนยันของสาขา <span className="hint">พนักงานกรอกรหัสนี้บนมือถือลูกค้าตอนใช้คูปอง · ระบบสุ่มให้แล้ว เปลี่ยนเป็นรหัสที่จำง่ายได้</span>
            </label>
            <div className="row">
              <input
                id={codeId}
                className="grow mono"
                value={code}
                onChange={(e) => setCode(e.target.value.replace(/\s/g, ''))}
                maxLength={32}
                autoComplete="off"
                spellCheck={false}
              />
              <button type="button" className="btn ghost small" onClick={() => setCode(newBranchCode())}>
                สุ่มใหม่
              </button>
            </div>
          </div>
        </li>
      </ol>
    </SubForm>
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
  makeShop,
  adding,
  setAdding,
  ...page
}: {
  shopId: string; // '' = a shop not made yet
  store: BranchStore;
  value: BranchPick;
  onChange: (p: BranchPick) => void;
  started: boolean; // someone has pressed: seats are fixed
  wasPerBranch: boolean;
  makeShop: () => Promise<string>; // saves the new shop, so it can have branches; answers what went wrong
  adding: boolean; // a new branch is being filled in
  setAdding: (on: boolean) => void;
} & PageProps) {
  const radio = useId();
  const [shopErr, setShopErr] = useState('');
  const list = store.data?.branches.filter((b) => b.workspaceId === shopId) ?? [];
  const place = (id: string) => store.data?.places.find((p) => p.id === id);
  const fixed = started && wasPerBranch;
  const total = pickTotal(value);

  async function add() {
    const bad = shopId ? '' : await makeShop();
    setShopErr(bad);
    if (!bad) setAdding(true);
  }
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
        <p className="muted small">ร้านนี้ยังไม่มีสาขา ถ้าไม่เพิ่ม คูปองจะใช้รหัสกลางของร้าน</p>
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
      {store.data && !fixed && !adding && (
        <div className="row">
          <button type="button" className="btn ghost small" onClick={add}>
            + เพิ่มสาขา / สถานที่
          </button>
          <span className="muted small">
            {shopId ? 'บันทึกเป็นสาขาของร้านทันที ใช้กับคูปองใบอื่นได้ด้วย' : 'ระบบจะบันทึกร้านใหม่ให้ก่อน แล้วเพิ่มสาขาได้เลย'}
          </span>
        </div>
      )}
      {shopErr && !adding && (
        <p className="err" role="alert">
          {shopErr}
        </p>
      )}
      {adding && shopId && (
        <BranchForm
          key={shopId}
          shop={{ id: shopId }}
          store={store}
          close={() => setAdding(false)}
          // Chosen for this coupon at once, unless people already hold it: it
          // would then stop working where it does now.
          onSaved={(b) => !started && onChange({ ...value, quota: { ...value.quota, [b.id]: '' } })}
          {...page}
        />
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
