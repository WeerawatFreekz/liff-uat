// Every shop's coupons added up by category or by campaign (series in the code).
import { Fragment, useEffect, useMemo, useState } from 'react';
import { api, categories, NEAR, seriesLink, type Campaign, type NearCampaign, type SeriesInfo, type ShopCoupon } from './api';
import { LangFields, type Lang } from './Translations';
import { CampaignPreview, Checklist, FormSection, SaveBar, type Check } from './FormParts';
import { BoostPanel } from './Boost';
import { noImage, noImageOnError } from './noImage';

export type GroupBy = 'category' | 'series';
export const NONE = '-'; // coupons without one

const num = (n: number) => n.toLocaleString('th-TH');
const day = (iso: string) => new Intl.DateTimeFormat('th-TH', { dateStyle: 'medium' }).format(new Date(iso));
const keyOf = (c: ShopCoupon, by: GroupBy) => c[by] || NONE;
const nameOf = (by: GroupBy, key: string) =>
  key === NONE
    ? by === 'category'
      ? 'ไม่ระบุหมวด'
      : 'ไม่อยู่ในแคมเปญ'
    : by === 'category'
      ? (categories.find(([id]) => id === key)?.[1] ?? key)
      : key;
export const inGroup = (c: ShopCoupon, by: GroupBy, key: string) => !key || keyOf(c, by) === key;

export async function copyLink(link: string, notify: (msg: string) => void) {
  try {
    await navigator.clipboard.writeText(link);
    notify('คัดลอกลิงก์แล้ว');
  } catch {
    window.prompt('คัดลอกลิงก์นี้', link);
  }
}

export function useAllCoupons(onAuthError: (e: unknown) => boolean) {
  const [data, setData] = useState<{ soonDays: number; coupons: ShopCoupon[] } | null>(null);
  const [err, setErr] = useState('');
  useEffect(() => {
    let on = true;
    api.allCoupons().then(
      (d) => on && setData(d),
      (e: Error) => on && !onAuthError(e) && setErr(e.message),
    );
    return () => {
      on = false;
    };
  }, [onAuthError]);
  return { data, err };
}

/** Groups that have coupons, by name; those without one last. */
function groups(list: ShopCoupon[], by: GroupBy, empty: string[] = []) {
  const m = new Map<string, ShopCoupon[]>(empty.map((key) => [key, []]));
  for (const c of list) m.set(keyOf(c, by), [...(m.get(keyOf(c, by)) ?? []), c]);
  return [...m]
    .map(([key, coupons]) => ({ key, name: nameOf(by, key), coupons }))
    .sort((a, b) => Number(a.key === NONE) - Number(b.key === NONE) || a.name.localeCompare(b.name, 'th'));
}

interface Pick {
  list: ShopCoupon[];
  value: string;
  onChange: (key: string) => void;
}
const GroupSelect = ({ list, value, onChange, by, all }: Pick & { by: GroupBy; all: string }) => (
  <select aria-label={by === 'category' ? 'หมวดหมู่' : 'แคมเปญ'} value={value} onChange={(e) => onChange(e.target.value)}>
    <option value="">{all}</option>
    {groups(list, by).map((g) => (
      <option key={g.key} value={g.key}>
        {g.name}
      </option>
    ))}
  </select>
);
export const CategorySelect = (p: Pick) => <GroupSelect {...p} by="category" all="ทุกหมวด" />;
export const SeriesSelect = (p: Pick) => <GroupSelect {...p} by="series" all="ทุกแคมเปญ" />;

export function CouponGroups({
  by,
  open,
  add,
  edit,
  empty,
  near,
  copy,
  expanded,
  setExpanded,
  claims,
  onAuthError,
}: {
  by: GroupBy;
  open: (key: string) => void; // the group's coupons
  add?: (key: string) => void; // a new coupon in the group
  edit?: (key: string) => void; // the campaign itself
  empty?: string[]; // listed even without coupons
  near?: NearCampaign; // listed first
  copy?: (key: string) => void; // the campaign's link
  expanded?: string[]; // groups whose coupons are listed under them
  setExpanded?: (keys: string[]) => void; // without it groups do not expand
  claims?: (c: ShopCoupon) => void; // who took the coupon
  onAuthError: (e: unknown) => boolean;
}) {
  const { data, err } = useAllCoupons(onAuthError);
  if (err) return <p className="err">{err}</p>;
  if (!data) return <p className="muted">กำลังโหลด…</p>;
  const nearIds = new Set(near?.coupons.filter((c) => !c.hidden).map((c) => c.id));
  const all = groups(data.coupons, by, empty);
  if (near) all.unshift({ key: NEAR, name: near.name, coupons: data.coupons.filter((c) => nearIds.has(c.id)) });
  const rows = all.map((g) => {
    const sum = (k: 'taken' | 'capacity' | 'used' | 'waiting' | 'soon') => g.coupons.reduce((a, c) => a + c[k], 0);
    return {
      ...g,
      shops: new Set(g.coupons.map((c) => c.shopId)).size,
      now: g.coupons.filter((c) => c.phase === 'open').length,
      taken: sum('taken'),
      capacity: sum('capacity'),
      used: sum('used'),
      waiting: sum('waiting'),
      soon: sum('soon'),
    };
  });
  return (
    <section className="stack-lg">
      {by === 'category' && (
        <div>
          <h2>แยกตามหมวดหมู่</h2>
          <p className="muted small">รวมคูปองทุกร้าน ตั้งหมวดของคูปองได้ที่เมนูจัดการคูปอง ปุ่มแก้ไข</p>
        </div>
      )}
      <div className="card table-card">
        {rows.length > 0 ? (
          <table>
            <thead>
              <tr>
                <th>{by === 'category' ? 'หมวดหมู่' : 'แคมเปญ'}</th>
                <th className="right">คูปอง</th>
                <th className="right">รับ / ทั้งหมด</th>
                <th className="right">ใช้แล้ว</th>
                <th className="right">รอมาใช้</th>
                <th className="right">หมดใน {data.soonDays} วัน</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {rows.map((g) => {
                const isOpen = !!expanded?.includes(g.key) && g.coupons.length > 0;
                return (
                  <Fragment key={g.key}>
                    <tr>
                      <td className="wide">
                        {setExpanded && g.coupons.length > 0 ? (
                          <button
                            className="expand"
                            aria-expanded={isOpen}
                            onClick={() => setExpanded(isOpen ? expanded!.filter((k) => k !== g.key) : [...(expanded ?? []), g.key])}
                          >
                            <strong>{g.name}</strong>
                          </button>
                        ) : (
                          <strong className={setExpanded && 'no-expand'}>{g.name}</strong>
                        )}
                        <p className={`muted small ${setExpanded ? 'no-expand' : ''}`}>
                          {g.key === NEAR && (near!.active ? 'ตามตำแหน่งลูกค้า · ' : 'ปิดอยู่ ลูกค้าไม่เห็น · ')}
                          {num(g.shops)} ร้าน
                          {setExpanded &&
                            g.coupons.length > 0 &&
                            ` · มีคนรับแล้ว ${num(g.coupons.filter((c) => c.taken > 0).length)} จาก ${num(g.coupons.length)} คูปอง`}
                        </p>
                      </td>
                      <td className="num right">
                        {num(g.coupons.length)}
                        <p className="muted small">เปิดรับ {num(g.now)}</p>
                      </td>
                      <td className="num right">
                        {num(g.taken)} / {num(g.capacity)}
                      </td>
                      <td className="num right">
                        {num(g.used)} {g.taken > 0 && <span className="muted small">({Math.round((g.used * 100) / g.taken)}%)</span>}
                      </td>
                      <td className="num right">{num(g.waiting)}</td>
                      <td className="num right">{num(g.soon)}</td>
                      <td className="right">
                        <div className="actions">
                          {edit && g.key !== NONE && (
                            <button className="btn ghost small" aria-label={`แก้ไขแคมเปญ ${g.name}`} onClick={() => edit(g.key)}>
                              แก้ไข
                            </button>
                          )}
                          {copy && g.key !== NONE && (
                            <button className="btn ghost small" aria-label={`คัดลอกลิงก์ ${g.name}`} onClick={() => copy(g.key)}>
                              คัดลอกลิงก์
                            </button>
                          )}
                          {add && g.key !== NONE && g.key !== NEAR && (
                            <button className="btn ghost small" aria-label={`เพิ่มคูปองใน ${g.name}`} onClick={() => add(g.key)}>
                              + เพิ่มคูปอง
                            </button>
                          )}
                          {g.coupons.length > 0 && g.key !== NEAR && (
                            <button className="btn ghost small" onClick={() => open(g.key)}>
                              ดูคูปอง
                            </button>
                          )}
                        </div>
                      </td>
                    </tr>
                    {isOpen &&
                      [...g.coupons]
                        .sort((a, b) => b.taken - a.taken || a.title.localeCompare(b.title, 'th'))
                        .map((c) => (
                          <tr key={c.id} className="child">
                            <td className="wide">
                              {c.title}
                              <p className="muted small">
                                {c.shop} · ถึง {day(c.closesAt)}
                              </p>
                            </td>
                            <td className="right">
                              <span className={`pill ${c.phase}`}>{phaseName[c.phase]}</span>
                            </td>
                            <td className="num right">
                              {c.taken > 0 ? <strong>{num(c.taken)}</strong> : <span className="muted">0</span>} / {num(c.capacity)}
                              <div className="meter">
                                <span style={{ width: `${c.capacity ? Math.min(100, (c.taken * 100) / c.capacity) : 0}%` }} />
                              </div>
                            </td>
                            <td className="num right">
                              {num(c.used)} {c.taken > 0 && <span className="muted small">({Math.round((c.used * 100) / c.taken)}%)</span>}
                            </td>
                            <td className="num right">{num(c.waiting)}</td>
                            <td className="num right">{num(c.soon)}</td>
                            <td className="right">
                              {claims && c.taken > 0 ? (
                                <button className="btn ghost small" aria-label={`ผู้ได้สิทธิ์ ${c.title}`} onClick={() => claims(c)}>
                                  ผู้ได้สิทธิ์
                                </button>
                              ) : (
                                c.taken === 0 && <span className="muted small">ยังไม่มีคนรับ</span>
                              )}
                            </td>
                          </tr>
                        ))}
                  </Fragment>
                );
              })}
            </tbody>
          </table>
        ) : (
          <p className="muted none">ยังไม่มีคูปอง</p>
        )}
      </div>
    </section>
  );
}

/** The campaigns: each a name shared by coupons, usually of several shops. */
export function Campaigns({
  open,
  add,
  claims,
  expanded,
  setExpanded,
  notify,
  onAuthError,
}: {
  open: (key: string) => void;
  add: (key: string) => void;
  claims: (c: Campaign) => void;
  expanded: string[];
  setExpanded: (keys: string[]) => void;
  notify: (msg: string) => void;
  onAuthError: (e: unknown) => boolean;
}) {
  const [editing, setEditing] = useState<string | null>(null); // '' = a new one
  const [infos, setInfos] = useState<SeriesInfo[] | null>(null);
  const [near, setNear] = useState<NearCampaign | null>(null);
  const [err, setErr] = useState('');
  useEffect(() => {
    if (editing !== null) return;
    let on = true;
    Promise.all([api.series(), api.near()]).then(
      ([list, n]) => {
        if (!on) return;
        setInfos(list);
        setNear(n);
      },
      (e: Error) => on && !onAuthError(e) && setErr(e.message),
    );
    return () => {
      on = false;
    };
  }, [editing, onAuthError]);

  // The claims page needs the whole coupon, with its codes and branches.
  const toClaims = async (c: ShopCoupon) => {
    try {
      const found = (await api.campaigns()).find((x) => x.id === c.id);
      if (found) claims(found);
      else notify('ไม่พบคูปองนี้แล้ว โหลดหน้านี้ใหม่');
    } catch (e) {
      if (!onAuthError(e)) notify((e as Error).message);
    }
  };
  const edit = (name: string) => {
    setEditing(name);
    window.scrollTo(0, 0);
  };
  const done = (msg: string) => {
    notify(msg);
    setInfos(null);
    setEditing(null);
    window.scrollTo(0, 0);
  };
  if (editing === NEAR && near)
    return <NearEditor near={near} onDone={done} onCancel={() => setEditing(null)} notify={notify} onAuthError={onAuthError} />;
  if (editing !== null)
    return (
      <CampaignEditor
        was={editing}
        info={infos?.find((s) => s.name === editing)}
        onDone={done}
        onCancel={() => setEditing(null)}
        onAuthError={onAuthError}
      />
    );
  return (
    <main className="page">
      <div className="head">
        <div>
          <h1>แคมเปญ</h1>
          <p className="muted small">แคมเปญรวมคูปองจากหลายร้าน กดชื่อแคมเปญเพื่อดูยอดรับของแต่ละคูปอง · นำขึ้นหน้าแรกของลูกค้าได้ที่เมนูหน้า Homepage หรือคัดลอกลิงก์ไปใส่ใน Rich menu และข้อความ LINE</p>
        </div>
        {infos && (
          <button className="btn" onClick={() => edit('')}>
            + สร้างแคมเปญ
          </button>
        )}
      </div>
      {err ? (
        <p className="err">{err}</p>
      ) : !infos || !near ? (
        <p className="muted">กำลังโหลด…</p>
      ) : (
        <CouponGroups
          by="series"
          open={open}
          add={add}
          edit={edit}
          empty={infos.map((s) => s.name)}
          near={near}
          copy={(key) => copyLink(seriesLink(key), notify)}
          expanded={expanded}
          setExpanded={setExpanded}
          claims={toClaims}
          onAuthError={onAuthError}
        />
      )}
    </main>
  );
}

const phaseName: Record<Campaign['phase'], string> = {
  draft: 'ฉบับร่าง',
  upcoming: 'รอเปิด',
  open: 'เปิดรับ',
  full: 'เต็มแล้ว',
  closed: 'ปิดแล้ว',
};

/** Make or change a campaign: what customers see, and the coupons in it. */
function CampaignEditor({
  was,
  info,
  onDone,
  onCancel,
  onAuthError,
}: {
  was: string; // '' = new
  info?: SeriesInfo;
  onDone: (msg: string) => void;
  onCancel: () => void;
  onAuthError: (e: unknown) => boolean;
}) {
  const [name, setName] = useState(was);
  const [imageUrl, setImageUrl] = useState(info?.imageUrl ?? '');
  const [description, setDescription] = useState(info?.description ?? '');
  const [lang, setLang] = useState<Lang>('th');
  const [i18n, setI18n] = useState(info?.i18n ?? {});
  const [coupons, setCoupons] = useState<Campaign[] | null>(null);
  const [changed, setChanged] = useState<Record<string, boolean>>({}); // ticked or unticked here
  const [text, setText] = useState('');
  const [onlyTicked, setOnlyTicked] = useState(false);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState(''); // from the server
  const [tried, setTried] = useState(false);
  useEffect(() => {
    let on = true;
    api.campaigns().then(
      (list) => on && setCoupons(list),
      (e: Error) => on && !onAuthError(e) && setErr(e.message),
    );
    return () => {
      on = false;
    };
  }, [onAuthError]);

  const inIt = (c: Campaign) => !!was && c.series === was;
  const ticked = (c: Campaign) => changed[c.id] ?? inIt(c);
  // Those in the campaign first; closed ones only when they are in it.
  const list = useMemo(
    () =>
      (coupons ?? [])
        .filter((c) => c.phase !== 'closed' || (was && c.series === was))
        .sort(
          (a, b) =>
            Number(!was || b.series === was) - Number(!was || a.series === was) ||
            a.workspaceName.localeCompare(b.workspaceName, 'th') ||
            a.title.localeCompare(b.title, 'th'),
        ),
    [coupons, was],
  );
  const words = text.toLowerCase().split(/\s+/).filter(Boolean);
  const shown = list.filter((c) => {
    const all = `${c.title} ${c.workspaceName} ${c.series} ${categories.find(([id]) => id === c.category)?.[1] ?? ''}`.toLowerCase();
    return words.every((w) => all.includes(w));
  });
  const total = list.filter(ticked).length;

  async function run(work: () => Promise<unknown>, msg: string) {
    setBusy(true);
    setErr('');
    try {
      await work();
      onDone(msg);
    } catch (x) {
      if (!onAuthError(x)) setErr((x as Error).message);
      setBusy(false);
    }
  }
  function save(e: React.FormEvent) {
    e.preventDefault();
    setTried(true);
    setErr('');
    if (!name.trim()) return;
    const body = {
      name: name.trim(),
      imageUrl: imageUrl.trim(),
      description,
      i18n,
      add: list.filter((c) => ticked(c) && !inIt(c)).map((c) => c.id),
      remove: list.filter((c) => !ticked(c) && inIt(c)).map((c) => c.id),
    };
    run(() => api.saveSeries(was, body), was ? 'บันทึกแคมเปญแล้ว' : 'สร้างแคมเปญแล้ว');
  }
  function remove() {
    if (confirm(`ลบแคมเปญ "${was}"? คูปองข้างในยังอยู่ แต่จะไม่อยู่ในแคมเปญใด และแบนเนอร์หรือ Shelf ของแคมเปญนี้จะหายจากหน้าแรก`))
      run(() => api.deleteSeries(was), 'ลบแคมเปญแล้ว');
  }

  const problem = name.trim() ? '' : 'กรุณาใส่ชื่อแคมเปญ';
  const chosen = list.filter(ticked);
  const visible = onlyTicked ? shown.filter(ticked) : shown;
  const checks: Check[] = [
    { label: 'ชื่อแคมเปญ', done: !!name.trim(), to: 'sec-info', must: true },
    { label: 'รูปแคมเปญ', done: !!imageUrl, to: 'sec-info' },
    { label: total > 0 ? 'คูปองในแคมเปญ' : 'คูปองในแคมเปญ: ยังไม่มี ลูกค้ายังไม่เห็นแคมเปญนี้', done: total > 0, to: 'sec-coupons' },
    { label: 'ภาษาอังกฤษ / จีน', done: !!(i18n.en?.title || i18n.zh?.title), to: 'sec-info' },
  ];

  return (
    <main className="page form-page">
      <div className="head">
        <div>
          <h1>{was ? 'แก้ไขแคมเปญ' : 'สร้างแคมเปญ'}</h1>
          {was && <p className="muted small">{was}</p>}
        </div>
        <button className="btn ghost" onClick={onCancel}>
          ยกเลิก
        </button>
      </div>
      <div className="form-layout">
        <form className="form-main" onSubmit={save} noValidate>
          <FormSection id="sec-info" need="must" title="แคมเปญนี้คืออะไร" text="ลูกค้าเห็นชื่อ รูป และรายละเอียดบนการ์ดและหน้าแคมเปญ">
            <LangFields
              i18n={i18n}
              setI18n={setI18n}
              lang={lang}
              setLang={setLang}
              title={{
                label: 'ชื่อแคมเปญ',
                hint: `เช่น ส่งท้ายปี ต้อนรับปีใหม่ 2570 · ${num(name.length)} / 60`,
                value: name,
                onChange: setName,
                maxLength: 60,
                autoFocus: !was,
              }}
              image={{ value: imageUrl, onChange: setImageUrl, hint: 'แนวนอน 16:9 เช่น 1920×1080 · ไม่ใส่ = ใช้รูปของคูปองในแคมเปญ', wide: true }}
              text={{
                label: 'รายละเอียด',
                hint: `ไม่บังคับ · แสดงเหนือรายการคูปอง · ${num(description.length)} / 1,000`,
                value: description,
                onChange: setDescription,
                maxLength: 1000,
                rows: 3,
              }}
            />
          </FormSection>

          <FormSection
            id="sec-coupons"
            need="show"
            title={`คูปองในแคมเปญ (${num(total)})`}
            text="คูปองหนึ่งใบอยู่ได้แคมเปญเดียว · บันทึกแคมเปญไว้ก่อนได้ แต่ลูกค้าจะเห็นแคมเปญเมื่อมีคูปองที่เปิดรับอย่างน้อย 1 ใบ"
          >
            {!coupons ? (
              <p className="muted small">กำลังโหลด…</p>
            ) : (
              <>
                <div className="pick-tools">
                  <input
                    type="search"
                    aria-label="ค้นหาคูปอง"
                    placeholder="ค้นหาชื่อคูปอง ร้าน หรือหมวด"
                    value={text}
                    onChange={(e) => setText(e.target.value)}
                    onKeyDown={(e) => e.key === 'Enter' && e.preventDefault()}
                  />
                  <div className="seg" role="group" aria-label="แสดง">
                    <button type="button" aria-pressed={!onlyTicked} onClick={() => setOnlyTicked(false)}>
                      ทั้งหมด {num(list.length)}
                    </button>
                    <button type="button" aria-pressed={onlyTicked} onClick={() => setOnlyTicked(true)}>
                      ที่เลือก {num(total)}
                    </button>
                  </div>
                </div>
                <div className="tick-list">
                  {visible.map((c) => (
                    <label key={c.id} className={`pick${ticked(c) ? ' on' : ''}`}>
                      <input type="checkbox" checked={ticked(c)} onChange={(e) => setChanged({ ...changed, [c.id]: e.target.checked })} />
                      <img src={c.imageUrl || noImage} alt="" onError={noImageOnError} />
                      <span>
                        <b>{c.title}</b>
                        <span className="hint">
                          {c.workspaceName} · {phaseName[c.phase]}
                          {c.series && !inIt(c) && (ticked(c) ? ` · ย้ายมาจาก "${c.series}"` : ` · อยู่ใน "${c.series}"`)}
                        </span>
                        {!c.showOnHome && <span className="hint warn-text">ปิดแสดงในหน้าแรก ลูกค้าจะไม่เห็นในหน้าแคมเปญ</span>}
                      </span>
                    </label>
                  ))}
                  {visible.length === 0 && (
                    <p className="muted small">{onlyTicked ? 'ยังไม่ได้เลือกคูปอง' : list.length ? 'ไม่พบคูปองที่ค้นหา' : 'ยังไม่มีคูปองให้เลือก'}</p>
                  )}
                </div>
              </>
            )}
          </FormSection>

          <FormSection id="sec-rank" need="later" title="ลำดับในหน้าแรก" text="ดันแคมเปญนี้ขึ้นก่อนแคมเปญอื่นในแถวการ์ดแคมเปญ ช่วงเวลาหนึ่ง">
            {was ? (
              <BoostPanel kind="series" id={was} onAuthError={onAuthError} />
            ) : (
              <p className="muted small">ตั้งได้หลังสร้างแคมเปญแล้ว</p>
            )}
          </FormSection>

          <SaveBar problem={problem} err={err} loud={tried}>
            {was && (
              <button type="button" className="btn danger" disabled={busy} onClick={remove}>
                ลบแคมเปญ
              </button>
            )}
            <button className="btn" disabled={busy || !coupons}>
              {busy ? 'กำลังบันทึก…' : was ? 'บันทึก' : 'สร้างแคมเปญ'}
            </button>
          </SaveBar>
        </form>
        <aside className="form-rail">
          <CampaignPreview
            name={(lang !== 'th' && i18n[lang]?.title) || name}
            imageUrl={(lang !== 'th' && i18n[lang]?.imageUrl) || imageUrl}
            description={(lang !== 'th' && i18n[lang]?.description) || description}
            titles={chosen.map((c) => ({ title: c.title, image: c.imageUrl }))} />
          <Checklist items={checks} />
        </aside>
      </div>
    </main>
  );
}

/** "Near me": coupons come in by their shops' branches; some can be left out. */
function NearEditor({
  near,
  onDone,
  onCancel,
  notify,
  onAuthError,
}: {
  near: NearCampaign;
  onDone: (msg: string) => void;
  onCancel: () => void;
  notify: (msg: string) => void;
  onAuthError: (e: unknown) => boolean;
}) {
  const [active, setActive] = useState(near.active);
  const [nearbyKm, setNearbyKm] = useState(String(near.nearbyKm ?? 5));
  const [name, setName] = useState(near.name);
  const [imageUrl, setImageUrl] = useState(near.imageUrl);
  const [description, setDescription] = useState(near.description);
  const [i18n, setI18n] = useState(near.i18n);
  const [changed, setChanged] = useState<Record<string, boolean>>({}); // ticked or unticked here
  const [coupons, setCoupons] = useState<Campaign[] | null>(null);
  const [text, setText] = useState('');
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState('');
  useEffect(() => {
    let on = true;
    api.campaigns().then(
      (list) => on && setCoupons(list),
      (e: Error) => on && !onAuthError(e) && setErr(e.message),
    );
    return () => {
      on = false;
    };
  }, [onAuthError]);

  const list = useMemo(() => {
    const byId = new Map((coupons ?? []).map((c) => [c.id, c]));
    return near.coupons
      .flatMap((n) => {
        const c = byId.get(n.id);
        return c ? [{ ...n, c }] : [];
      })
      .sort((a, b) => a.c.workspaceName.localeCompare(b.c.workspaceName, 'th') || a.c.title.localeCompare(b.c.title, 'th'));
  }, [coupons, near]);
  const ticked = (n: { id: string; hidden: boolean }) => changed[n.id] ?? !n.hidden;
  const words = text.toLowerCase().split(/\s+/).filter(Boolean);
  const shown = list.filter(({ c, places }) => {
    const all = `${c.title} ${c.workspaceName} ${c.series} ${places.join(' ')}`.toLowerCase();
    return words.every((w) => all.includes(w));
  });

  async function save(e: React.FormEvent) {
    e.preventDefault();
    if (!name.trim()) return setErr('กรุณาใส่ชื่อแคมเปญ');
    const km = Number(nearbyKm);
    if (nearbyKm.trim() === '' || !(km >= 0 && km <= 50)) return setErr('ระยะใกล้คุณต้องเป็นตัวเลข 0–50 กม.');
    setBusy(true);
    setErr('');
    try {
      await api.saveNear({
        name: name.trim(),
        imageUrl: imageUrl.trim(),
        description,
        i18n,
        active,
        nearbyKm: Math.round(km * 10) / 10,
        hide: list.filter((n) => !ticked(n) && !n.hidden).map((n) => n.id),
        show: list.filter((n) => ticked(n) && n.hidden).map((n) => n.id),
      });
      onDone('บันทึกแคมเปญแล้ว');
    } catch (x) {
      if (!onAuthError(x)) setErr((x as Error).message);
      setBusy(false);
    }
  }

  return (
    <main className="page narrow">
      <div className="head">
        <div>
          <h1>แก้ไขคูปองใกล้ฉัน</h1>
          <p className="muted small">ลูกค้าเปิดตำแหน่งแล้วเห็นคูปองของห้าง ย่าน หรือร้านที่อยู่ตอนนั้น ตั้งพิกัดและระยะของแต่ละที่ได้ที่เมนูร้านค้า / สาขา คนที่ไม่ยินยอมจะไม่เห็นเมนู แบนเนอร์ และการ์ดของแคมเปญนี้</p>
        </div>
        <button className="btn ghost" onClick={onCancel}>
          ยกเลิก
        </button>
      </div>
      <form className="card form" onSubmit={save}>
        <label className="check-line">
          <input type="checkbox" checked={active} onChange={(e) => setActive(e.target.checked)} />
          <span>
            เปิดใช้งาน
            <span className="hint">ปิดแล้ว ปุ่ม "ใกล้ฉัน" ในเมนูล่าง แบนเนอร์ และการ์ดที่มาที่นี่จะหายไปทุกคน</span>
          </span>
        </label>
        <LangFields
          i18n={i18n}
          setI18n={setI18n}
          title={{ label: 'ชื่อแคมเปญ', hint: 'ลูกค้าเห็นบนการ์ดของแคมเปญ', value: name, onChange: setName, maxLength: 60 }}
          image={{ value: imageUrl, onChange: setImageUrl, hint: 'ใช้บนการ์ดของแคมเปญ สัดส่วน 16:9 (เช่น 1920×1080) · ไม่ใส่ = ใช้รูปของคูปองในแคมเปญ', wide: true }}
          text={{ label: 'รายละเอียด', hint: 'แสดงท้ายหน้าใกล้ฉัน (ไม่ใส่ก็ได้)', value: description, onChange: setDescription, maxLength: 1000, rows: 3 }}
        />
        <label className="field">
          ระยะ "ใกล้คุณ" (กม.){' '}
          <span className="hint">
            ลูกค้าเห็นคูปองของสถานที่ที่อยู่ตอนนั้น และสถานที่ที่อยู่ห่างไม่เกินระยะนี้ พร้อมบอกระยะทาง (รวมสูงสุด 5 แห่งที่ใกล้ที่สุด) · ใส่ 0 = แสดงเฉพาะสถานที่ที่อยู่ตอนนั้น ·
            ขนาดพื้นที่ของแต่ละสถานที่ตั้งที่เมนูร้านค้า / สาขา
          </span>
          <div className="row">
            <input type="number" inputMode="decimal" min={0} max={50} step={0.5} value={nearbyKm} onChange={(e) => setNearbyKm(e.target.value)} style={{ maxWidth: 120 }} />
            <span className="muted">กม.</span>
          </div>
        </label>
        <div className="field">
          ลิงก์เข้าหน้านี้โดยตรง <span className="hint">ใส่ใน Rich menu หรือข้อความ LINE</span>
          <div className="row">
            <input className="grow" aria-label="ลิงก์" readOnly value={seriesLink(NEAR)} onFocus={(e) => e.target.select()} />
            <button type="button" className="btn ghost" onClick={() => copyLink(seriesLink(NEAR), notify)}>
              คัดลอก
            </button>
          </div>
        </div>
        <fieldset className="codes">
          <legend>คูปองที่แสดง ({num(list.filter(ticked).length)})</legend>
          {!coupons ? (
            <p className="muted small">กำลังโหลด…</p>
          ) : (
            <>
              <input
                type="search"
                aria-label="ค้นหาคูปอง"
                placeholder="ค้นหาชื่อคูปอง ร้าน หรือสถานที่"
                value={text}
                onChange={(e) => setText(e.target.value)}
                onKeyDown={(e) => e.key === 'Enter' && e.preventDefault()}
              />
              <div className="tick-list">
                {shown.map((n) => (
                  <label key={n.id} className="check-line">
                    <input type="checkbox" checked={ticked(n)} onChange={(e) => setChanged({ ...changed, [n.id]: e.target.checked })} />
                    <span>
                      {n.c.title}
                      <span className="hint">
                        {n.c.workspaceName} · {phaseName[n.c.phase]} · {n.places.join(', ')}
                        {!n.c.showOnHome && ' · ปิดแสดงในหน้า Homepage ลูกค้าจะไม่เห็น'}
                      </span>
                    </span>
                  </label>
                ))}
                {shown.length === 0 && <p className="muted small">{list.length ? 'ไม่พบคูปองที่ค้นหา' : 'ยังไม่มีร้านที่มีทั้งสาขาและคูปอง'}</p>}
              </div>
              <p className="muted small">
                คูปองเข้ามาเองตามสาขาของร้าน คูปองที่ไม่ได้เลือกสาขาถือว่าใช้ได้ทุกสาขา เอาติ๊กออกเพื่อไม่แสดง · ร้านที่ยังไม่มีสาขาจะไม่ขึ้น เพิ่มสาขาได้ในฟอร์มคูปอง ·
                คูปองยังอยู่ในแคมเปญเดิมของมันด้วย
              </p>
            </>
          )}
        </fieldset>
        {err && <p className="err">{err}</p>}
        <div className="row" style={{ justifyContent: 'flex-end' }}>
          <button className="btn" disabled={busy || !coupons}>
            {busy ? 'กำลังบันทึก…' : 'บันทึก'}
          </button>
        </div>
      </form>
    </main>
  );
}
