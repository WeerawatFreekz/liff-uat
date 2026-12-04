// Homepage management: banners and shelves shown in the LIFF app after the
// phone check, with views (people per day) and taps.
import { useCallback, useEffect, useMemo, useState } from 'react';
import { api, type Campaign, type HomeBanner, type HomeShelf, type HomeStat, type ShelfKind } from './api';

const num = (n: number) => n.toLocaleString('th-TH');
const fmt = (iso: string) =>
  new Intl.DateTimeFormat('th-TH', { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(iso));
const toLocalInput = (iso: string | null) => {
  if (!iso) return '';
  const d = new Date(iso);
  return new Date(d.getTime() - d.getTimezoneOffset() * 60000).toISOString().slice(0, 16);
};
const ctr = (views: number, clicks: number) => (views ? `${((clicks / views) * 100).toFixed(1)}%` : '–');

export const shelfKindLabel: Record<ShelfKind, string> = {
  manual: 'เลือกแคมเปญเอง',
  open_now: 'อัตโนมัติ: เปิดรับอยู่ตอนนี้',
  upcoming: 'อัตโนมัติ: เร็วๆ นี้',
  ending_soon: 'อัตโนมัติ: ใกล้ปิด (ภายใน 3 วัน)',
  newest: 'อัตโนมัติ: แคมเปญใหม่ล่าสุด',
  popular: 'อัตโนมัติ: ยอดนิยม (คนกดรับมากสุด 3 วัน)',
  for_you: 'อัตโนมัติ: แนะนำสำหรับคุณ (ตามประวัติการดู)',
};

function schedule(it: { startsAt: string | null; endsAt: string | null; active: boolean }) {
  if (!it.active) return 'ปิดอยู่';
  const now = Date.now();
  if (it.endsAt && Date.parse(it.endsAt) <= now) return `หมดเวลาแล้ว (${fmt(it.endsAt)})`;
  if (it.startsAt && Date.parse(it.startsAt) > now) return `เริ่ม ${fmt(it.startsAt)}`;
  return it.endsAt ? `แสดงอยู่ ถึง ${fmt(it.endsAt)}` : 'แสดงอยู่';
}
const live = (it: { startsAt: string | null; endsAt: string | null; active: boolean }) =>
  it.active && (!it.startsAt || Date.parse(it.startsAt) <= Date.now()) && (!it.endsAt || Date.parse(it.endsAt) > Date.now());

type Edit = { kind: 'banner'; item?: HomeBanner } | { kind: 'shelf'; item?: HomeShelf } | { kind: 'stats'; id: string; title: string } | null;

export function HomeAdmin({
  back,
  notify,
  onAuthError,
}: {
  back: () => void;
  notify: (msg: string) => void;
  onAuthError: (e: unknown) => boolean;
}) {
  const [data, setData] = useState<{ banners: HomeBanner[]; shelves: HomeShelf[] } | null>(null);
  const [campaigns, setCampaigns] = useState<Campaign[]>([]);
  const [edit, setEdit] = useState<Edit>(null);
  const [err, setErr] = useState('');

  const load = useCallback(() => {
    Promise.all([api.home(), api.campaigns()])
      .then(([h, cs]) => {
        setData(h);
        setCampaigns(cs);
      })
      .catch((e) => {
        if (!onAuthError(e)) setErr((e as Error).message);
      });
  }, [onAuthError]);
  useEffect(load, [load]);

  const byId = useMemo(() => new Map(campaigns.map((c) => [c.id, c])), [campaigns]);

  async function remove(kind: 'banners' | 'shelves', id: string, title: string) {
    if (!confirm(`ลบ "${title}" ออกจากหน้า Homepage? (สถิติที่เก็บไว้ยังอยู่)`)) return;
    try {
      await api.homeDelete(kind, id);
      notify('ลบแล้ว');
      load();
    } catch (e) {
      if (!onAuthError(e)) setErr((e as Error).message);
    }
  }

  async function toggle(kind: 'banner' | 'shelf', id: string, active: boolean) {
    try {
      await (kind === 'banner' ? api.homeBanner(id, { active }) : api.homeShelf(id, { active }));
      load();
    } catch (e) {
      if (!onAuthError(e)) setErr((e as Error).message);
    }
  }

  if (edit?.kind === 'banner')
    return (
      <BannerForm
        item={edit.item}
        campaigns={campaigns}
        onDone={(msg) => {
          notify(msg);
          setEdit(null);
          load();
        }}
        onCancel={() => setEdit(null)}
        onAuthError={onAuthError}
      />
    );
  if (edit?.kind === 'shelf')
    return (
      <ShelfForm
        item={edit.item}
        campaigns={campaigns}
        onDone={(msg) => {
          notify(msg);
          setEdit(null);
          load();
        }}
        onCancel={() => setEdit(null)}
        onAuthError={onAuthError}
      />
    );
  if (edit?.kind === 'stats') return <Stats id={edit.id} title={edit.title} back={() => setEdit(null)} onAuthError={onAuthError} />;

  return (
    <main className="page">
      <div className="head">
        <div>
          <h1>หน้า Homepage</h1>
          <p className="muted small">แสดงใน LINE หลังลูกค้ายืนยันเบอร์แล้ว · สถิติ 30 วันล่าสุด (ผู้ชม = คนต่อวัน)</p>
        </div>
        <button className="btn ghost" onClick={back}>
          ‹ กลับ
        </button>
      </div>
      <p className="notice">
        แบนเนอร์และ Shelf ลิงก์ได้เฉพาะแคมเปญในระบบนี้ ไม่ลิงก์ออกเว็บอื่น — LINE กำหนดว่าโฆษณาบุคคลที่สามใน MINI App
        ต้องผ่าน LY Ads (ดู docs/line-mini-app-policy.md ข้อ 6)
      </p>
      {err && <p className="err">{err}</p>}
      {!data ? (
        <p className="muted">กำลังโหลด…</p>
      ) : (
        <>
          <section className="stack-lg">
            <div className="head">
              <h2>แบนเนอร์ ({data.banners.filter(live).length} แสดงอยู่ · แสดงสูงสุด 10)</h2>
              <button className="btn" onClick={() => setEdit({ kind: 'banner' })}>
                + เพิ่มแบนเนอร์
              </button>
            </div>
            {data.banners.length === 0 && <p className="muted card">ยังไม่มีแบนเนอร์</p>}
            <div className="list">
              {data.banners.map((b) => (
                <div key={b.id} className={`item banner-item${live(b) ? '' : ' dim'}`}>
                  <img className="thumb wide" src={b.imageUrl} alt="" />
                  <div className="grow">
                    <div className="title">{b.title}</div>
                    <div className="muted small">
                      {b.campaignId ? `→ ${byId.get(b.campaignId)?.title ?? 'แคมเปญ'}` : 'รูปอย่างเดียว (ไม่มีลิงก์)'} · ลำดับ {b.sort}
                    </div>
                    <div className="muted small">{schedule(b)}</div>
                    <div className="small">
                      ผู้ชม {num(b.views30)} · แตะ {num(b.clicks30)} · CTR {ctr(b.views30, b.clicks30)}
                    </div>
                  </div>
                  <div className="actions">
                    <button className="btn ghost small" onClick={() => toggle('banner', b.id, !b.active)}>
                      {b.active ? 'ปิด' : 'เปิด'}
                    </button>
                    <button className="btn ghost small" onClick={() => setEdit({ kind: 'stats', id: b.id, title: b.title })}>
                      สถิติ
                    </button>
                    <button className="btn ghost small" onClick={() => setEdit({ kind: 'banner', item: b })}>
                      แก้ไข
                    </button>
                    <button className="btn danger small" onClick={() => remove('banners', b.id, b.title)}>
                      ลบ
                    </button>
                  </div>
                </div>
              ))}
            </div>
          </section>

          <section className="stack-lg">
            <div className="head">
              <h2>Shelf</h2>
              <button className="btn" onClick={() => setEdit({ kind: 'shelf' })}>
                + เพิ่ม Shelf
              </button>
            </div>
            {data.shelves.length === 0 && (
              <p className="muted card">
                ยังไม่มี Shelf — ตอนนี้ลูกค้าเห็น Shelf ตั้งต้น 2 แถว: "เปิดรับอยู่ตอนนี้" และ "เร็วๆ นี้"
              </p>
            )}
            <div className="list">
              {data.shelves.map((s) => (
                <div key={s.id} className={`item no-thumb${live(s) ? '' : ' dim'}`}>
                  <div className="grow">
                    <div className="title">{s.title}</div>
                    <div className="muted small">
                      {shelfKindLabel[s.kind]}
                      {s.kind === 'manual' ? ` · ${s.campaignIds.length} แคมเปญ` : ''} · สูงสุด {s.maxItems} ใบ · ลำดับ {s.sort}
                    </div>
                    <div className="muted small">{schedule(s)} · Shelf ที่ไม่มีแคมเปญเปิดอยู่จะถูกซ่อน</div>
                    <div className="small">
                      ผู้ชม {num(s.views30)} · แตะ {num(s.clicks30)} · CTR {ctr(s.views30, s.clicks30)}
                    </div>
                  </div>
                  <div className="actions">
                    <button className="btn ghost small" onClick={() => toggle('shelf', s.id, !s.active)}>
                      {s.active ? 'ปิด' : 'เปิด'}
                    </button>
                    <button className="btn ghost small" onClick={() => setEdit({ kind: 'stats', id: s.id, title: s.title })}>
                      สถิติ
                    </button>
                    <button className="btn ghost small" onClick={() => setEdit({ kind: 'shelf', item: s })}>
                      แก้ไข
                    </button>
                    <button className="btn danger small" onClick={() => remove('shelves', s.id, s.title)}>
                      ลบ
                    </button>
                  </div>
                </div>
              ))}
            </div>
          </section>
        </>
      )}
    </main>
  );
}

// Fields shared by both forms: when it shows, its order, on/off.
function useWhen(item?: { startsAt: string | null; endsAt: string | null; sort: number; active: boolean }) {
  const [startsAt, setStartsAt] = useState(toLocalInput(item?.startsAt ?? null));
  const [endsAt, setEndsAt] = useState(toLocalInput(item?.endsAt ?? null));
  const [sort, setSort] = useState(String(item?.sort ?? 0));
  const [active, setActive] = useState(item?.active ?? true);
  const error = () => {
    if (!Number.isInteger(Number(sort))) return 'ลำดับต้องเป็นตัวเลข';
    if (startsAt && endsAt && new Date(endsAt) <= new Date(startsAt)) return 'เวลาสิ้นสุดต้องอยู่หลังเวลาเริ่ม';
    return '';
  };
  const body = () => ({
    sort: Number(sort),
    active,
    ...(startsAt ? { startsAt: new Date(startsAt).toISOString() } : { noStart: true }),
    ...(endsAt ? { endsAt: new Date(endsAt).toISOString() } : { noEnd: true }),
  });
  const fields = (
    <>
      <div className="grid2">
        <label className="field">
          เริ่มแสดง <span className="hint">เวลาไทย · เว้นว่าง = ทันที</span>
          <input type="datetime-local" value={startsAt} onChange={(e) => setStartsAt(e.target.value)} />
        </label>
        <label className="field">
          หยุดแสดง <span className="hint">เว้นว่าง = ไม่มีกำหนด</span>
          <input type="datetime-local" value={endsAt} onChange={(e) => setEndsAt(e.target.value)} />
        </label>
        <label className="field">
          ลำดับ <span className="hint">น้อยขึ้นก่อน</span>
          <input type="number" step={1} value={sort} onChange={(e) => setSort(e.target.value)} />
        </label>
        <label className="field check-field">
          <span>
            <input type="checkbox" checked={active} onChange={(e) => setActive(e.target.checked)} /> เปิดใช้งาน
          </span>
        </label>
      </div>
    </>
  );
  return { error, body, fields };
}

// Campaigns that can still be shown (not closed, not a draft).
const pickable = (cs: Campaign[]) => cs.filter((c) => c.status === 'open' && Date.parse(c.closesAt) > Date.now());

function BannerForm({
  item,
  campaigns,
  onDone,
  onCancel,
  onAuthError,
}: {
  item?: HomeBanner;
  campaigns: Campaign[];
  onDone: (msg: string) => void;
  onCancel: () => void;
  onAuthError: (e: unknown) => boolean;
}) {
  const [title, setTitle] = useState(item?.title ?? '');
  const [imageUrl, setImageUrl] = useState(item?.imageUrl ?? '');
  const [campaignId, setCampaignId] = useState(item?.campaignId ?? '');
  const when = useWhen(item);
  const [err, setErr] = useState('');
  const [busy, setBusy] = useState(false);
  const options = pickable(campaigns);
  const imageOk = /^https:\/\/\S+$/.test(imageUrl);

  async function save(e: React.FormEvent) {
    e.preventDefault();
    const v = !title.trim() ? 'กรุณาใส่ชื่อ' : !imageOk ? 'ลิงก์รูปต้องขึ้นต้นด้วย https://' : when.error();
    setErr(v);
    if (v) return;
    setBusy(true);
    try {
      const body = { title: title.trim(), imageUrl: imageUrl.trim(), campaignId, ...when.body() };
      if (item) await api.homeBanner(item.id, body);
      else await api.homeBanner(null, body);
      onDone('บันทึกแบนเนอร์แล้ว');
    } catch (x) {
      if (!onAuthError(x)) setErr((x as Error).message);
    } finally {
      setBusy(false);
    }
  }

  return (
    <main className="page narrow">
      <div className="head">
        <h1>{item ? 'แก้ไขแบนเนอร์' : 'เพิ่มแบนเนอร์'}</h1>
        <button className="btn ghost" onClick={onCancel}>
          ยกเลิก
        </button>
      </div>
      <form className="card form" onSubmit={save}>
        <label className="field">
          ชื่อ <span className="hint">ใช้ในหน้านี้และเป็นข้อความแทนรูป</span>
          <input value={title} onChange={(e) => setTitle(e.target.value)} maxLength={120} />
        </label>
        <label className="field">
          ลิงก์รูป <span className="hint">https:// สัดส่วน 2:1 (เช่น 1200×600)</span>
          <input value={imageUrl} onChange={(e) => setImageUrl(e.target.value)} placeholder="https://…" />
        </label>
        {imageOk && <img className="preview banner-preview" src={imageUrl} alt="" />}
        <label className="field">
          แตะแล้วไปที่ <span className="hint">แคมเปญที่ปิดแล้ว แบนเนอร์จะหายเอง</span>
          <select value={campaignId} onChange={(e) => setCampaignId(e.target.value)}>
            <option value="">— รูปอย่างเดียว ไม่มีลิงก์ —</option>
            {item?.campaignId && !options.some((c) => c.id === item.campaignId) && (
              <option value={item.campaignId}>(แคมเปญเดิม ปิดแล้ว)</option>
            )}
            {options.map((c) => (
              <option key={c.id} value={c.id}>
                {c.title} — {c.workspaceName}
              </option>
            ))}
          </select>
        </label>
        {when.fields}
        {err && <p className="err">{err}</p>}
        <div className="row" style={{ justifyContent: 'flex-end' }}>
          <button className="btn" disabled={busy}>
            {busy ? 'กำลังบันทึก…' : 'บันทึก'}
          </button>
        </div>
      </form>
    </main>
  );
}

function ShelfForm({
  item,
  campaigns,
  onDone,
  onCancel,
  onAuthError,
}: {
  item?: HomeShelf;
  campaigns: Campaign[];
  onDone: (msg: string) => void;
  onCancel: () => void;
  onAuthError: (e: unknown) => boolean;
}) {
  const [title, setTitle] = useState(item?.title ?? '');
  const [kind, setKind] = useState<ShelfKind>(item?.kind ?? 'manual');
  const [maxItems, setMaxItems] = useState(String(item?.maxItems ?? 12));
  const [picked, setPicked] = useState<string[]>(item?.campaignIds ?? []);
  const when = useWhen(item);
  const [err, setErr] = useState('');
  const [busy, setBusy] = useState(false);
  const byId = useMemo(() => new Map(campaigns.map((c) => [c.id, c])), [campaigns]);
  const options = pickable(campaigns).filter((c) => !picked.includes(c.id));

  const move = (i: number, d: number) =>
    setPicked((p) => {
      const n = [...p];
      [n[i], n[i + d]] = [n[i + d], n[i]];
      return n;
    });

  async function save(e: React.FormEvent) {
    e.preventDefault();
    const m = Number(maxItems);
    const v = !title.trim()
      ? 'กรุณาใส่ชื่อ'
      : !(Number.isInteger(m) && m >= 1 && m <= 50)
        ? 'จำนวนสูงสุดต้องอยู่ระหว่าง 1–50'
        : kind === 'manual' && picked.length === 0
          ? 'กรุณาเลือกแคมเปญอย่างน้อย 1 รายการ'
          : when.error();
    setErr(v);
    if (v) return;
    setBusy(true);
    try {
      const body = {
        title: title.trim(),
        kind,
        maxItems: m,
        ...(kind === 'manual' ? { campaignIds: picked } : {}),
        ...when.body(),
      };
      await api.homeShelf(item ? item.id : null, body);
      onDone('บันทึก Shelf แล้ว');
    } catch (x) {
      if (!onAuthError(x)) setErr((x as Error).message);
    } finally {
      setBusy(false);
    }
  }

  return (
    <main className="page narrow">
      <div className="head">
        <h1>{item ? 'แก้ไข Shelf' : 'เพิ่ม Shelf'}</h1>
        <button className="btn ghost" onClick={onCancel}>
          ยกเลิก
        </button>
      </div>
      <form className="card form" onSubmit={save}>
        <label className="field">
          หัวข้อ <span className="hint">ลูกค้าเห็นเหนือแถว เช่น "คัดมาให้คุณ"</span>
          <input value={title} onChange={(e) => setTitle(e.target.value)} maxLength={120} />
        </label>
        <div className="grid2">
          <label className="field">
            ประเภท
            <select value={kind} onChange={(e) => setKind(e.target.value as ShelfKind)}>
              {(Object.keys(shelfKindLabel) as ShelfKind[]).map((k) => (
                <option key={k} value={k}>
                  {shelfKindLabel[k]}
                </option>
              ))}
            </select>
          </label>
          <label className="field">
            แสดงสูงสุด (ใบ)
            <input type="number" min={1} max={50} step={1} value={maxItems} onChange={(e) => setMaxItems(e.target.value)} />
          </label>
        </div>
        {kind === 'manual' ? (
          <fieldset className="codes">
            <legend>แคมเปญใน Shelf (ตามลำดับ)</legend>
            {picked.length === 0 && <p className="muted small">ยังไม่ได้เลือก</p>}
            {picked.map((id, i) => {
              const c = byId.get(id);
              return (
                <div key={id} className="row pick">
                  <span className="grow">
                    {i + 1}. {c ? `${c.title} — ${c.workspaceName}` : 'แคมเปญที่ไม่พบแล้ว'}
                    {c && (c.status !== 'open' || Date.parse(c.closesAt) <= Date.now()) && (
                      <span className="muted small"> (ไม่แสดง: ปิดแล้วหรือเป็นฉบับร่าง)</span>
                    )}
                  </span>
                  <button type="button" className="btn ghost small" disabled={i === 0} onClick={() => move(i, -1)}>
                    ↑
                  </button>
                  <button type="button" className="btn ghost small" disabled={i === picked.length - 1} onClick={() => move(i, 1)}>
                    ↓
                  </button>
                  <button type="button" className="btn danger small" onClick={() => setPicked((p) => p.filter((x) => x !== id))}>
                    เอาออก
                  </button>
                </div>
              );
            })}
            <select
              value=""
              onChange={(e) => e.target.value && setPicked((p) => [...p, e.target.value].slice(0, 50))}
              disabled={picked.length >= 50}
            >
              <option value="">+ เพิ่มแคมเปญ…</option>
              {options.map((c) => (
                <option key={c.id} value={c.id}>
                  {c.title} — {c.workspaceName}
                </option>
              ))}
            </select>
            <p className="muted small">แคมเปญที่เลือกเองจะแสดงแม้ปิด "แสดงในหน้า Homepage" ไว้ก็ตาม</p>
          </fieldset>
        ) : (
          <p className="muted small">
            ระบบเลือกแคมเปญให้เอง จากแคมเปญที่เปิด "แสดงในหน้า Homepage" ไว้
            {kind === 'popular' && ' · เรียงตามจำนวนคนที่กดรับสิทธิ์ (วันนี้นับมากสุด) แสดงอันดับ #1–#10 บนการ์ด'}
            {kind === 'for_you' &&
              ' · แต่ละคนเห็นไม่เหมือนกัน: แคมเปญที่คนดูคู่กัน หมวดหมู่เดียวกัน หรือร้านที่เคยดู ไม่แสดงที่รับไปแล้ว · คนที่ยังไม่เคยเปิดดูแคมเปญจะไม่เห็นแถวนี้'}
          </p>
        )}
        {when.fields}
        {err && <p className="err">{err}</p>}
        <div className="row" style={{ justifyContent: 'flex-end' }}>
          <button className="btn" disabled={busy}>
            {busy ? 'กำลังบันทึก…' : 'บันทึก'}
          </button>
        </div>
      </form>
    </main>
  );
}

function Stats({
  id,
  title,
  back,
  onAuthError,
}: {
  id: string;
  title: string;
  back: () => void;
  onAuthError: (e: unknown) => boolean;
}) {
  const [days, setDays] = useState(30);
  const [rows, setRows] = useState<HomeStat[] | null>(null);
  const [err, setErr] = useState('');
  useEffect(() => {
    setRows(null);
    api
      .homeStats(id, days)
      .then(setRows)
      .catch((e) => {
        if (!onAuthError(e)) setErr((e as Error).message);
      });
  }, [id, days, onAuthError]);
  const views = rows?.reduce((a, r) => a + r.views, 0) ?? 0;
  const clicks = rows?.reduce((a, r) => a + r.clicks, 0) ?? 0;
  const peak = Math.max(1, ...(rows ?? []).map((r) => r.views));

  return (
    <main className="page narrow">
      <div className="head">
        <div>
          <h1>สถิติ: {title}</h1>
          <p className="muted small">ผู้ชม = จำนวนคนที่เห็นต่อวัน (คนเดิมนับครั้งเดียวต่อวัน) · แตะ = จำนวนครั้ง</p>
        </div>
        <button className="btn ghost" onClick={back}>
          ‹ กลับ
        </button>
      </div>
      <div className="row">
        {[7, 30, 90].map((d) => (
          <button key={d} className={`btn small ${d === days ? '' : 'ghost'}`} onClick={() => setDays(d)}>
            {d} วัน
          </button>
        ))}
      </div>
      <div className="stats">
        <div className="stat">
          <div className="muted small">ผู้ชมรวม</div>
          <div className="v">{num(views)}</div>
        </div>
        <div className="stat">
          <div className="muted small">แตะรวม</div>
          <div className="v">{num(clicks)}</div>
        </div>
        <div className="stat">
          <div className="muted small">CTR</div>
          <div className="v">{ctr(views, clicks)}</div>
        </div>
      </div>
      {err && <p className="err">{err}</p>}
      {!rows ? (
        <p className="muted">กำลังโหลด…</p>
      ) : rows.length === 0 ? (
        <p className="muted card">ยังไม่มีข้อมูลในช่วงนี้</p>
      ) : (
        <div className="card" style={{ padding: 0, overflowX: 'auto' }}>
          <table>
            <thead>
              <tr>
                <th>วันที่</th>
                <th>ผู้ชม</th>
                <th />
                <th>แตะ</th>
                <th>CTR</th>
              </tr>
            </thead>
            <tbody>
              {[...rows].reverse().map((r) => (
                <tr key={r.day}>
                  <td>{new Intl.DateTimeFormat('th-TH', { dateStyle: 'medium' }).format(new Date(`${r.day}T00:00:00+07:00`))}</td>
                  <td className="num">{num(r.views)}</td>
                  <td style={{ width: '40%' }}>
                    <div className="meter" style={{ width: '100%' }}>
                      <span style={{ width: `${(r.views / peak) * 100}%` }} />
                    </div>
                  </td>
                  <td className="num">{num(r.clicks)}</td>
                  <td className="num">{ctr(r.views, r.clicks)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </main>
  );
}
