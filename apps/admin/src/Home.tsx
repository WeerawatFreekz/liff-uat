// Homepage management: banners and shelves shown in the LIFF app after the
// phone check, with views (people per day) and taps.
import { useCallback, useEffect, useMemo, useState } from 'react';
import { api, categories, NEAR, type BannerTarget, type Campaign, type HomeBanner, type HomeButton, type HomeShelf, type HomeStat, type ShelfKind } from './api';
import { ShelfButtons } from './ShelfButtons';
import { BoostOverview } from './Boost';
import { LangFields } from './Translations';
import { noImage, noImageOnError } from './noImage';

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
  manual: 'เลือกคูปองเอง',
  open_now: 'อัตโนมัติ: เปิดรับอยู่ตอนนี้',
  upcoming: 'อัตโนมัติ: เร็วๆ นี้',
  ending_soon: 'อัตโนมัติ: ใกล้ปิด (ภายใน 3 วัน)',
  newest: 'อัตโนมัติ: คูปองใหม่ล่าสุด',
  popular: 'อัตโนมัติ: ยอดนิยม (คนกดรับมากสุด 3 วัน)',
  for_you: 'อัตโนมัติ: แนะนำสำหรับคุณ (ตามประวัติการดู)',
  shops: 'ร้าน: โลโก้ร้านที่เปิดคูปองอยู่ แตะเพื่อเข้าหน้าร้าน',
  series_cards: 'แคมเปญ: การ์ดแคมเปญ แตะเพื่อดูคูปองข้างใน',
  series: 'แคมเปญ: คูปองของแคมเปญเดียว',
  category_cards: 'หมวดหมู่: ให้ลูกค้าเลือกหมวด',
  category: 'หมวดหมู่: คูปองของหมวดเดียว',
  wallet: 'กระเป๋าคูปอง: คูปองที่ลูกค้ารับไว้แล้ว',
};
const categoryName = (id: string) => categories.find(([c]) => c === id)?.[1] ?? id;

// What a shelf was given, next to its kind in the list.
function shelfOf(s: HomeShelf) {
  switch (s.kind) {
    case 'manual':
      return ` · ${s.campaignIds.length} คูปอง`;
    case 'series_cards':
      return s.series.length ? ` · ${s.series.length} แคมเปญที่เลือก` : ' · ทุกแคมเปญที่มีคูปองเปิดอยู่';
    case 'series':
      return ` · ${s.series[0] ?? ''}`;
    case 'category':
      return ` · ${categoryName(s.category)}`;
    default:
      return '';
  }
}

const nearLabel = 'คูปองใกล้ฉัน (ตามตำแหน่งลูกค้า)';

function bannerTo(b: HomeBanner, byId: Map<string, Campaign>) {
  switch (b.target) {
    case 'coupon':
      return `→ คูปอง: ${b.campaignId ? (byId.get(b.campaignId)?.title ?? 'ไม่พบแล้ว') : 'ถูกลบแล้ว'}`;
    case 'coupons':
      return `→ คูปองที่เลือก ${b.campaignIds.length} ใบ`;
    case 'series':
      return `→ แคมเปญ: ${b.series === NEAR ? nearLabel : b.series}`;
    default:
      return 'รูปอย่างเดียว (ไม่มีลิงก์)';
  }
}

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
  notify,
  onAuthError,
}: {
  notify: (msg: string) => void;
  onAuthError: (e: unknown) => boolean;
}) {
  const [data, setData] = useState<{ banners: HomeBanner[]; shelves: HomeShelf[] } | null>(null);
  const [campaigns, setCampaigns] = useState<Campaign[]>([]);
  const [names, setNames] = useState<string[]>([]); // campaigns, also those without coupons
  const [edit, setEdit] = useState<Edit>(null);
  const [err, setErr] = useState('');

  const load = useCallback(() => {
    Promise.all([api.home(), api.campaigns(), api.series()])
      .then(([h, cs, infos]) => {
        setNames(infos.map((s) => s.name));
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

  // Swaps a banner or shelf with its neighbour and saves the whole order.
  async function move(kind: 'banners' | 'shelves', ids: string[], i: number, by: -1 | 1) {
    const next = [...ids];
    [next[i], next[i + by]] = [next[i + by], next[i]];
    try {
      await api.homeOrder(kind, next);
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
        names={names}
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
        names={names}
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
          <p className="muted small">แสดงใน LINE หลังลูกค้ายืนยันเบอร์แล้ว · สถิติ 30 วันล่าสุด (ผู้ชมและคนกดดู นับคนเดิมครั้งเดียวต่อวัน)</p>
        </div>
      </div>
      <p className="notice">
        แบนเนอร์และ Shelf ลิงก์ได้เฉพาะคูปองและแคมเปญในระบบนี้ ไม่ลิงก์ออกเว็บอื่น เพราะ LINE กำหนดว่าโฆษณาของบุคคลที่สามใน MINI App
        ต้องลงผ่าน LY Ads
      </p>
      {err && <p className="err">{err}</p>}
      <BoostOverview onAuthError={onAuthError} />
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
              {data.banners.map((b, i) => (
                <div key={b.id} className={`item banner-item${live(b) ? '' : ' dim'}`}>
                  <img className="thumb wide" src={b.imageUrl || noImage} alt="" onError={noImageOnError} />
                  <div className="grow">
                    <div className="title">{b.title}</div>
                    <div className="muted small">
                      {bannerTo(b, byId)} · ลำดับที่ {i + 1}
                    </div>
                    <div className="muted small">{schedule(b)}</div>
                    <div className="small">
                      ผู้ชม {num(b.views30)} · คนกดดู {num(b.clicks30)} · CTR {ctr(b.views30, b.clicks30)}
                    </div>
                  </div>
                  <div className="actions">
                    <button
                      className="btn ghost small"
                      disabled={i === 0}
                      aria-label={`เลื่อน "${b.title}" ขึ้น`}
                      onClick={() => move('banners', data.banners.map((x) => x.id), i, -1)}
                    >
                      ↑
                    </button>
                    <button
                      className="btn ghost small"
                      disabled={i === data.banners.length - 1}
                      aria-label={`เลื่อน "${b.title}" ลง`}
                      onClick={() => move('banners', data.banners.map((x) => x.id), i, 1)}
                    >
                      ↓
                    </button>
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
                ยังไม่มี Shelf — ตอนนี้ลูกค้าเห็น Shelf ตั้งต้น: "เลือกตามหมวดหมู่", "แคมเปญ", "ยอดนิยม", "แนะนำสำหรับคุณ",
                "เปิดรับอยู่ตอนนี้" และ "เร็วๆ นี้"
              </p>
            )}
            <div className="list">
              {data.shelves.map((s, i) => (
                <div key={s.id} className={`item no-thumb${live(s) ? '' : ' dim'}`}>
                  <div className="grow">
                    <div className="title">{s.title}</div>
                    <div className="muted small">
                      {shelfKindLabel[s.kind]}
                      {shelfOf(s)}
                      {s.kind !== 'category_cards' && ` · สูงสุด ${s.maxItems} ${s.kind === 'shops' ? 'ร้าน' : 'ใบ'}`} · ลำดับที่ {i + 1}
                    </div>
                    <div className="muted small">
                      {schedule(s)} ·{' '}
                      {s.kind === 'wallet' ? 'ลูกค้าที่ยังไม่มีคูปองที่ใช้ได้จะไม่เห็นแถวนี้' : 'Shelf ที่ไม่มีคูปองเปิดอยู่จะถูกซ่อน'}
                    </div>
                    <div className="small">
                      ผู้ชม {num(s.views30)} · คนกดดู {num(s.clicks30)} · CTR {ctr(s.views30, s.clicks30)}
                    </div>
                  </div>
                  <div className="actions">
                    <button
                      className="btn ghost small"
                      disabled={i === 0}
                      aria-label={`เลื่อน "${s.title}" ขึ้น`}
                      onClick={() => move('shelves', data.shelves.map((x) => x.id), i, -1)}
                    >
                      ↑
                    </button>
                    <button
                      className="btn ghost small"
                      disabled={i === data.shelves.length - 1}
                      aria-label={`เลื่อน "${s.title}" ลง`}
                      onClick={() => move('shelves', data.shelves.map((x) => x.id), i, 1)}
                    >
                      ↓
                    </button>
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

// Fields shared by both forms: when it shows, on/off. The order is set with
// the arrows in the list; a new item goes last.
function useWhen(item?: { startsAt: string | null; endsAt: string | null; active: boolean }) {
  const [startsAt, setStartsAt] = useState(toLocalInput(item?.startsAt ?? null));
  const [endsAt, setEndsAt] = useState(toLocalInput(item?.endsAt ?? null));
  const [active, setActive] = useState(item?.active ?? true);
  const error = () => {
    if (startsAt && endsAt && new Date(endsAt) <= new Date(startsAt)) return 'เวลาสิ้นสุดต้องอยู่หลังเวลาเริ่ม';
    return '';
  };
  const body = () => ({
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
const pickable = (cs: Campaign[]) => cs.filter(isLive);

const isLive = (c: Campaign) => c.status === 'open' && Date.parse(c.closesAt) > Date.now();

// Campaigns (groups of coupons) by name, with how many of their coupons
// customers would see; those with none yet come last.
function seriesOptions(cs: Campaign[], names: string[]): Option[] {
  const n = new Map<string, number>(names.map((name) => [name, 0]));
  for (const c of cs) if (c.series) n.set(c.series, (n.get(c.series) ?? 0) + Number(isLive(c) && c.showOnHome));
  return [...n]
    .sort((a, b) => Number(!a[1]) - Number(!b[1]) || a[0].localeCompare(b[0], 'th'))
    .map(([name, live]) => ({ id: name, label: `${name} (${live ? `${live} คูปอง` : 'ยังไม่มีคูปองเปิดอยู่'})` }));
}
// Where customers are sent to a campaign: "near me" is one too.
const linkOptions = (cs: Campaign[], names: string[]): Option[] => [{ id: NEAR, label: nearLabel }, ...seriesOptions(cs, names)];
const couponOptions = (cs: Campaign[]): Option[] => pickable(cs).map((c) => ({ id: c.id, label: `${c.title} — ${c.workspaceName}` }));

interface Option {
  id: string;
  label: string;
}

/** Choose one; what was chosen stays listed even when it is no longer offered. */
function PickOne({
  label,
  hint,
  value,
  onChange,
  options,
  gone,
}: {
  label: string;
  hint: string;
  value: string;
  onChange: (id: string) => void;
  options: Option[];
  gone: string;
}) {
  return (
    <label className="field">
      {label} <span className="hint">{hint}</span>
      <select value={value} onChange={(e) => onChange(e.target.value)}>
        <option value="">— เลือก —</option>
        {value && !options.some((o) => o.id === value) && <option value={value}>{gone}</option>}
        {options.map((o) => (
          <option key={o.id} value={o.id}>
            {o.label}
          </option>
        ))}
      </select>
    </label>
  );
}

/** Choose several, in order. */
function PickMany({
  legend,
  picked,
  onChange,
  options,
  labelOf,
  add,
  empty,
  note,
}: {
  legend: string;
  picked: string[];
  onChange: (ids: string[]) => void;
  options: Option[];
  labelOf: (id: string) => React.ReactNode;
  add: string;
  empty: string;
  note: string;
}) {
  const move = (i: number, d: number) => {
    const n = [...picked];
    [n[i], n[i + d]] = [n[i + d], n[i]];
    onChange(n);
  };
  return (
    <fieldset className="codes">
      <legend>{legend}</legend>
      {picked.length === 0 && <p className="muted small">{empty}</p>}
      {picked.map((id, i) => (
        <div key={id} className="row pick">
          <span className="grow">
            {i + 1}. {labelOf(id)}
          </span>
          <button type="button" className="btn ghost small" aria-label="เลื่อนขึ้น" disabled={i === 0} onClick={() => move(i, -1)}>
            ↑
          </button>
          <button
            type="button"
            className="btn ghost small"
            aria-label="เลื่อนลง"
            disabled={i === picked.length - 1}
            onClick={() => move(i, 1)}
          >
            ↓
          </button>
          <button type="button" className="btn danger small" onClick={() => onChange(picked.filter((x) => x !== id))}>
            เอาออก
          </button>
        </div>
      ))}
      <select
        aria-label={add}
        value=""
        onChange={(e) => e.target.value && onChange([...picked, e.target.value].slice(0, 50))}
        disabled={picked.length >= 50}
      >
        <option value="">{add}</option>
        {options
          .filter((o) => !picked.includes(o.id))
          .map((o) => (
            <option key={o.id} value={o.id}>
              {o.label}
            </option>
          ))}
      </select>
      <p className="muted small">{note}</p>
    </fieldset>
  );
}

function PickCoupons({
  legend,
  campaigns,
  picked,
  onChange,
}: {
  legend: string;
  campaigns: Campaign[];
  picked: string[];
  onChange: (ids: string[]) => void;
}) {
  const byId = useMemo(() => new Map(campaigns.map((c) => [c.id, c])), [campaigns]);
  return (
    <PickMany
      legend={legend}
      picked={picked}
      onChange={onChange}
      options={couponOptions(campaigns)}
      labelOf={(id) => {
        const c = byId.get(id);
        if (!c) return 'คูปองที่ไม่พบแล้ว';
        return (
          <>
            {c.title} — {c.workspaceName}
            {!isLive(c) && <span className="muted small"> (ไม่แสดง: ปิดแล้วหรือเป็นฉบับร่าง)</span>}
          </>
        );
      }}
      add="+ เพิ่มคูปอง…"
      empty="ยังไม่ได้เลือก"
      note={'คูปองที่เลือกเองจะแสดงแม้ปิด "แสดงในหน้า Homepage" ไว้ก็ตาม'}
    />
  );
}

const targetLabel: [BannerTarget, string][] = [
  ['none', 'ไม่ไปไหน (รูปอย่างเดียว)'],
  ['coupon', 'คูปองเดียว'],
  ['coupons', 'หลายคูปองที่เลือกเอง'],
  ['series', 'แคมเปญ'],
];

function BannerForm({
  item,
  campaigns,
  names,
  onDone,
  onCancel,
  onAuthError,
}: {
  item?: HomeBanner;
  campaigns: Campaign[];
  names: string[];
  onDone: (msg: string) => void;
  onCancel: () => void;
  onAuthError: (e: unknown) => boolean;
}) {
  const [title, setTitle] = useState(item?.title ?? '');
  const [imageUrl, setImageUrl] = useState(item?.imageUrl ?? '');
  const [i18n, setI18n] = useState(item?.i18n ?? {});
  const [target, setTarget] = useState<BannerTarget>(item?.target ?? 'coupon');
  const [campaignId, setCampaignId] = useState(item?.campaignId ?? '');
  const [picked, setPicked] = useState<string[]>(item?.campaignIds ?? []);
  const [series, setSeries] = useState(item?.series ?? '');
  const when = useWhen(item);
  const [err, setErr] = useState('');
  const [busy, setBusy] = useState(false);
  const imageOk = /^https:\/\/\S+$/.test(imageUrl);

  async function save(e: React.FormEvent) {
    e.preventDefault();
    const v = !title.trim() ? 'กรุณาใส่ชื่อ' : !imageUrl ? 'กรุณาใส่รูป' : !imageOk ? 'ลิงก์รูปต้องขึ้นต้นด้วย https://'
      : target === 'coupon' && !campaignId ? 'กรุณาเลือกคูปองที่แบนเนอร์จะเปิด'
      : target === 'coupons' && !picked.length ? 'กรุณาเลือกคูปองอย่างน้อย 1 ใบ'
      : target === 'series' && !series ? 'กรุณาเลือกแคมเปญ' : when.error();
    setErr(v);
    if (v) return;
    setBusy(true);
    try {
      const body = { title: title.trim(), imageUrl: imageUrl.trim(), i18n, target, campaignId, campaignIds: picked, series, ...when.body() };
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
        <LangFields
          i18n={i18n}
          setI18n={setI18n}
          title={{
            label: 'ชื่อ',
            hint: target === 'coupons' ? 'ลูกค้าเห็นเป็นหัวข้อของหน้ารวมคูปอง' : 'ใช้ในหน้านี้และเป็นข้อความแทนรูป',
            value: title,
            onChange: setTitle,
            maxLength: 120,
          }}
          image={{ value: imageUrl, onChange: setImageUrl, hint: 'สัดส่วน 16:9 (เช่น 1920×1080)', wide: true }}
        />
        <label className="field">
          แตะแล้วไปที่
          <select value={target} onChange={(e) => setTarget(e.target.value as BannerTarget)}>
            {targetLabel.map(([id, label]) => (
              <option key={id} value={id}>
                {label}
              </option>
            ))}
          </select>
        </label>
        {target === 'coupon' && (
          <PickOne
            label="คูปอง"
            hint="คูปองปิดแล้ว แบนเนอร์จะหายเอง"
            value={campaignId}
            onChange={setCampaignId}
            options={couponOptions(campaigns)}
            gone="(คูปองเดิม ปิดแล้ว)"
          />
        )}
        {target === 'coupons' && (
          <>
            <PickCoupons legend="คูปองหลังแบนเนอร์ (ตามลำดับ)" campaigns={campaigns} picked={picked} onChange={setPicked} />
            <p className="muted small">แตะแล้วเปิดหน้ารวมคูปองที่เลือก · ปิดครบทุกใบแล้ว แบนเนอร์จะหายเอง</p>
          </>
        )}
        {target === 'series' && (
          <PickOne
            label="แคมเปญ"
            hint="เปิดหน้าแคมเปญ คูปองที่เพิ่มทีหลังขึ้นเอง · ไม่มีคูปองเปิดอยู่ แบนเนอร์จะหายเอง"
            value={series}
            onChange={setSeries}
            options={linkOptions(campaigns, names)}
            gone={series}
          />
        )}
        {target === 'series' && series === NEAR && <p className="muted small">ลูกค้าที่ไม่ยินยอมให้ใช้ตำแหน่งจะไม่เห็นแบนเนอร์นี้</p>}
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
  names,
  onDone,
  onCancel,
  onAuthError,
}: {
  item?: HomeShelf;
  campaigns: Campaign[];
  names: string[];
  onDone: (msg: string) => void;
  onCancel: () => void;
  onAuthError: (e: unknown) => boolean;
}) {
  const [title, setTitle] = useState(item?.title ?? '');
  const [i18n, setI18n] = useState(item?.i18n ?? {});
  const [kind, setKind] = useState<ShelfKind>(item?.kind ?? 'manual');
  const [maxItems, setMaxItems] = useState(String(item?.maxItems ?? 12));
  const [picked, setPicked] = useState<string[]>(item?.campaignIds ?? []);
  const [cards, setCards] = useState<string[]>(item?.kind === 'series_cards' ? item.series : []);
  const [one, setOne] = useState(item?.kind === 'series' ? (item.series[0] ?? '') : '');
  const [category, setCategory] = useState(item?.category ?? '');
  const [buttons, setButtons] = useState<HomeButton[] | null>(item?.buttons ?? null);
  const when = useWhen(item);
  const [err, setErr] = useState('');
  const [busy, setBusy] = useState(false);
  const campaignNames = useMemo(() => linkOptions(campaigns, names), [campaigns, names]);

  async function save(e: React.FormEvent) {
    e.preventDefault();
    const m = Number(maxItems);
    const v = !title.trim()
      ? 'กรุณาใส่ชื่อ'
      : !(Number.isInteger(m) && m >= 1 && m <= 50)
        ? 'จำนวนสูงสุดต้องอยู่ระหว่าง 1–50'
        : kind === 'manual' && picked.length === 0
          ? 'กรุณาเลือกคูปองอย่างน้อย 1 รายการ'
          : kind === 'series' && !one
            ? 'กรุณาเลือกแคมเปญ'
            : kind === 'category' && !category
              ? 'กรุณาเลือกหมวดหมู่'
              : when.error();
    setErr(v);
    if (v) return;
    setBusy(true);
    try {
      const body = {
        title: title.trim(),
        i18n,
        kind,
        maxItems: m,
        ...(kind === 'manual' ? { campaignIds: picked } : {}),
        ...(kind === 'series_cards' ? { series: cards } : kind === 'series' ? { series: [one] } : {}),
        ...(kind === 'category' ? { category } : {}),
        ...(kind === 'category_cards' ? { buttons } : {}),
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
        <LangFields
          i18n={i18n}
          setI18n={setI18n}
          title={{ label: 'หัวข้อ', hint: 'ลูกค้าเห็นเหนือแถว เช่น "คัดมาให้คุณ"', value: title, onChange: setTitle, maxLength: 120 }}
        />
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
          {kind !== 'category_cards' && (
            <label className="field">
              แสดงสูงสุด ({kind === 'shops' ? 'ร้าน' : 'ใบ'}) <span className="hint">ที่เหลืออยู่หลังปุ่ม "ดูทั้งหมด" (รวมไม่เกิน 50)</span>
              <input type="number" min={1} max={50} step={1} value={maxItems} onChange={(e) => setMaxItems(e.target.value)} />
            </label>
          )}
        </div>
        {kind === 'manual' ? (
          <PickCoupons legend="คูปองใน Shelf (ตามลำดับ)" campaigns={campaigns} picked={picked} onChange={setPicked} />
        ) : kind === 'series_cards' ? (
          <PickMany
            legend="แคมเปญใน Shelf (ตามลำดับ)"
            picked={cards}
            onChange={setCards}
            options={campaignNames}
            labelOf={(id) => campaignNames.find((o) => o.id === id)?.label ?? `${id} (ไม่มีคูปองแล้ว)`}
            add="+ เพิ่มแคมเปญ…"
            empty="ไม่เลือก = แสดงทุกแคมเปญที่มีคูปองเปิดอยู่ คูปองใกล้ฉันขึ้นก่อน แล้วเรียงตามจำนวนคูปอง"
            note="ตั้งรูปและรายละเอียดของแคมเปญได้ที่เมนูแคมเปญ"
          />
        ) : kind === 'series' ? (
          <PickOne
            label="แคมเปญ"
            hint="แสดงคูปองของแคมเปญนี้ คูปองที่เพิ่มทีหลังขึ้นเอง"
            value={one}
            onChange={setOne}
            options={campaignNames.filter((o) => o.id !== NEAR)}
            gone={one}
          />
        ) : kind === 'category' ? (
          <PickOne
            label="หมวดหมู่"
            hint="แสดงคูปองของหมวดนี้ที่ยังไม่เต็ม"
            value={category}
            onChange={setCategory}
            options={categories.filter(([id]) => id).map(([id, label]) => ({ id, label }))}
            gone={category}
          />
        ) : kind === 'wallet' ? (
          <p className="muted small">
            แต่ละคนเห็นคูปองที่ตัวเองรับไว้และยังใช้ได้ ใบที่ใกล้หมดอายุขึ้นก่อน คนที่ยังไม่มีคูปองจะไม่เห็นแถวนี้ ·
            ปุ่มบนการ์ดทำตาม "วิธีใช้คูปอง" ของแต่ละใบ: แสดง QR ที่ร้าน เปิดเว็บไซต์ หรือเปิดแอปของร้าน
          </p>
        ) : kind === 'shops' ? (
          <p className="muted small">
            ระบบเลือกร้านให้เอง จากร้านที่มีคูปองเปิดอยู่และไม่ได้ตั้งเป็น Private · รูปมาจากโลโก้ในหน้าร้าน ร้านที่ยังไม่ใส่แสดงเป็นตัวอักษรแรกของชื่อ
          </p>
        ) : kind === 'category_cards' ? (
          <ShelfButtons value={buttons} onChange={setButtons} series={campaignNames} coupons={couponOptions(campaigns)} />
        ) : (
          <p className="muted small">
            ระบบเลือกคูปองให้เอง จากคูปองที่เปิด "แสดงในหน้า Homepage" ไว้
            {kind === 'popular'
              ? ' · เรียงตามคะแนน 7 วันล่าสุด: คนดู ×1 กดรับสิทธิ์ ×3 ใช้จริงที่ร้าน ×5 (วันใหม่นับมากกว่า) แสดงอันดับ #1–#10 บนการ์ด · ดันขึ้นด้วยระดับไม่ได้'
              : kind !== 'for_you' && ' · คูปองที่ตั้งระดับ "ปักหมุด" หรือ "แนะนำ" ขึ้นก่อน ที่เหลือเรียงตามแบบของแถว'}
            {kind === 'for_you' &&
              ' · แต่ละคนเห็นไม่เหมือนกัน: คูปองที่คนดูคู่กัน หมวดหมู่เดียวกัน หรือร้านที่เคยดู ไม่แสดงที่รับไปแล้ว · คนที่ยังไม่เคยเปิดดูคูปองจะไม่เห็นแถวนี้'}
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
          <p className="muted small">ผู้ชม = จำนวนคนที่เห็นต่อวัน · คนกดดู = จำนวนคนที่กดดูต่อวัน · คนเดิมนับครั้งเดียวต่อวัน · ข้อมูลก่อน 10 ธ.ค. 2569 นับการกดดูทุกครั้ง CTR ช่วงนั้นจึงเกิน 100% ได้</p>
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
          <div className="muted small">คนกดดูรวม</div>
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
                <th>คนกดดู</th>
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
