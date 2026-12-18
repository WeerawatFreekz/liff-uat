// Who asked to join: the website's short form first (SiteApplications.tsx),
// then shops filling in the full form in the customers' app,
// opened with the invitation they were sent ("?shop=..."). Also
// the areas shops can be in, and the link names. Only SLUXPOP says
// where a shop is and what its link is called: docs/shop-links-rules.md.
import { useCallback, useEffect, useId, useState } from 'react';
import {
  api,
  categories,
  linkKinds,
  siteApplyLink,
  type Application,
  type ApplicationChecks,
  type Area,
  type LinkCheck,
  type LinkName,
  type Place,
  type SpecialKind,
} from './api';
import { copyLink } from './CouponGroups';
import { ProvinceOptions, useRegions } from './Places';
import { SiteApplications } from './SiteApplications';

interface PageProps {
  notify: (m: string) => void;
  onAuthError: (e: unknown) => boolean;
}

const fmt = (iso: string) => new Intl.DateTimeFormat('th-TH', { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(iso));
const num = (n: number) => n.toLocaleString('th-TH');
const mapsAt = (lat: number, lng: number) => `https://www.google.com/maps/search/?api=1&query=${lat},${lng}`;

const statusOf: Record<Application['status'], [string, string]> = {
  pending: ['รอตรวจ', 'upcoming'],
  changes: ['รอร้านแก้', 'draft'],
  approved: ['อนุมัติแล้ว', 'open'],
  rejected: ['ไม่อนุมัติ', 'closed'],
};

type Tab = 'site' | 'asked' | 'areas' | 'names';
const tabs: [Tab, string][] = [
  ['site', 'จากเว็บไซต์'],
  ['asked', 'คำขอเปิดร้าน'],
  ['areas', 'ย่าน'],
  ['names', 'ชื่อลิงก์'],
];

export function JoinDesk({ reviewed, ...page }: { reviewed: () => void } & PageProps) {
  const [tab, setTab] = useState<Tab>('site');
  const [waiting, setWaiting] = useState<Partial<Record<Tab, number>>>({});
  const count = useCallback(() => void api.applicationsWaiting().then((r) => setWaiting({ site: r.site, asked: r.shops }), () => undefined), []);
  useEffect(count, [count]);
  const changed = () => {
    count();
    reviewed(); // the menu's number
  };
  return (
    <main className="page">
      <div className="head">
        <div>
          <h1>ใบสมัคร</h1>
          <p className="muted small">คัดใบสมัครจากเว็บไซต์ก่อน ร้านที่ผ่านกรอกข้อมูลเต็ม แล้วมาอนุมัติที่แท็บคำขอเปิดร้าน</p>
        </div>
        <button type="button" className="btn ghost" onClick={() => copyLink(siteApplyLink(), page.notify)}>
          คัดลอกลิงก์ใบสมัคร
        </button>
      </div>
      <div className="tt-tabs" role="tablist">
        {tabs.map(([id, label]) => (
          <button key={id} type="button" role="tab" aria-selected={tab === id} onClick={() => setTab(id)}>
            {label}
            {!!waiting[id] && ` (${num(waiting[id])})`}
          </button>
        ))}
      </div>
      {tab === 'site' && <SiteApplications changed={changed} {...page} />}
      {tab === 'asked' && <Applications toAreas={() => setTab('areas')} reviewed={changed} {...page} />}
      {tab === 'areas' && <Areas {...page} />}
      {tab === 'names' && <LinkNames {...page} />}
    </main>
  );
}

// ---------------------------------------------------------------------------
// the desk

function Applications({ toAreas, reviewed, notify, onAuthError }: { toAreas: () => void; reviewed: () => void } & PageProps) {
  const [list, setList] = useState<Application[] | null>(null);
  const [areas, setAreas] = useState<Area[]>([]);
  const [places, setPlaces] = useState<Place[]>([]);
  const [chosen, setChosen] = useState('');
  const [err, setErr] = useState('');

  const load = useCallback(async () => {
    try {
      const [l, a, b] = await Promise.all([api.applications(), api.areas(), api.branches()]);
      setList(l);
      setAreas(a);
      setPlaces(b.places.filter((p) => p.kind === 'mall' || p.kind === 'market'));
      setChosen((c) => (l.some((x) => x.id === c) ? c : (l[0]?.id ?? '')));
      setErr('');
    } catch (e) {
      if (!onAuthError(e)) setErr((e as Error).message);
    }
  }, [onAuthError]);
  useEffect(() => {
    load();
  }, [load]);

  if (!list) return err ? <p className="err">{err}</p> : <p className="muted">กำลังโหลด…</p>;
  if (!list.length)
    return (
      <div className="card empty">
        <h2>ยังไม่มีร้านสมัคร</h2>
        <p className="muted">ให้ใบสมัครผ่านที่แท็บ "จากเว็บไซต์" แล้วส่งข้อความเชิญให้ร้านกรอกข้อมูลเต็ม</p>
      </div>
    );
  const a = list.find((x) => x.id === chosen);
  return (
    <>
      {err && <p className="err">{err}</p>}
      <div className="desk">
        <ul className="desk-list" aria-label="คำขอเปิดร้าน">
          {list.map((x) => (
            <li key={x.id}>
              <button type="button" aria-current={x.id === chosen ? 'true' : undefined} onClick={() => setChosen(x.id)}>
                <b>{x.shopName}</b>
                <span className={`pill ${statusOf[x.status][1]}`}>{statusOf[x.status][0]}</span>
                <span className="muted small">ส่งเมื่อ {fmt(x.submittedAt)}</span>
              </button>
            </li>
          ))}
        </ul>
        {a && (
          <Desk
            key={`${a.id} ${a.rev} ${a.status}`}
            a={a}
            areas={areas}
            places={places}
            toAreas={toAreas}
            onAuthError={onAuthError}
            done={async (msg) => {
              notify(msg);
              reviewed();
              await load();
            }}
          />
        )}
      </div>
    </>
  );
}

const STREET = '-';

function Desk({
  a,
  areas,
  places,
  toAreas,
  done,
  onAuthError,
}: {
  a: Application;
  areas: Area[];
  places: Place[];
  toAreas: () => void;
  done: (msg: string) => Promise<void>;
  onAuthError: (e: unknown) => boolean;
}) {
  const open = a.status === 'pending';
  const [checks, setChecks] = useState<ApplicationChecks | null>(null);
  const [phone, setPhone] = useState(a.phone);
  const [placeId, setPlaceId] = useState(a.inPlace ? a.placeId : STREET);
  const placeArea = (id: string) => places.find((p) => p.id === id)?.areaId ?? '';
  const [areaId, setAreaId] = useState(a.areaId || placeArea(a.placeId));
  const [branch, setBranch] = useState('');
  const [link, setLink] = useState(a.linkName);
  const [brand, setBrand] = useState(false); // saw proof that the brand is theirs
  const [asking, setAsking] = useState<'' | 'changes' | 'rejected'>('');
  const [note, setNote] = useState('');
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState('');
  const name = useLinkCheck(link, a.shopId);

  useEffect(() => {
    let on = true;
    api.applicationChecks(a.id).then(
      (c) => on && setChecks(c),
      (e) => on && !onAuthError(e) && setErr((e as Error).message),
    );
    return () => {
      on = false;
    };
  }, [a.id, onAuthError]);

  async function run(change: () => Promise<unknown>, msg: string) {
    setErr('');
    setBusy(true);
    try {
      await change();
      await done(msg);
    } catch (e) {
      if (!onAuthError(e)) setErr((e as Error).message);
    } finally {
      setBusy(false);
    }
  }
  function approve() {
    if (!placeId) return setErr('กรุณาเลือกห้างหรือตลาด ถ้ายังไม่มีในรายการ ให้เพิ่มที่เมนู "ร้านค้า / สาขา" ก่อน');
    if (!areaId) return setErr('กรุณาเลือกย่าน ถ้ายังไม่มีในรายการ ให้เพิ่มที่แท็บ "ย่าน" ก่อน');
    const body = {
      rev: a.rev,
      areaId,
      placeId: placeId === STREET ? '' : placeId,
      branchName: branch,
      linkName: link,
      brandProven: brand && name?.state === 'brand',
    };
    run(() => api.approveApplication(a.id, body), `เปิดร้าน ${a.shopName} แล้ว`);
  }

  const where = a.inPlace ? a.placeName || `${a.placeOther} (ไม่มีในรายการ)` : a.areaName || `${a.areaOther} (ไม่มีในรายการ)`;
  const facts: [string, React.ReactNode][] = [
    ['ประเภท', categories.find(([id]) => id === a.category)?.[1]],
    ['ที่ตั้ง', [where, a.floor, a.province].filter(Boolean).join(' · ')],
    ['เวลา', a.hours],
    ['ผู้ดูแล', a.contactName || 'ลบข้อมูลแล้ว'],
    [
      'เบอร์',
      <>
        {phone || 'ลบข้อมูลแล้ว'}{' '}
        {phone.includes('X') && (
          <button
            type="button"
            className="btn link small"
            onClick={() =>
              api.customerPhone(a.customerId).then(
                (r) => setPhone(r.phone),
                (e) => !onAuthError(e) && setErr((e as Error).message),
              )
            }
          >
            ดูเบอร์เต็ม
          </button>
        )}
      </>,
    ],
    ['LINE OA', a.lineOa || 'ไม่มี'],
    ['ชื่อลิงก์ที่ขอ', a.linkName ? `/s/${a.linkName}` : 'ไม่ได้ขอ'],
  ];
  const branchHint = placeId === STREET ? areas.find((x) => x.id === areaId)?.name : places.find((p) => p.id === placeId)?.name;

  return (
    <section className="card form desk-one" aria-label={a.shopName}>
      <div className="head">
        <h2>{a.shopName}</h2>
        {a.rev > 1 && <span className="muted small">ส่งครั้งที่ {a.rev}</span>}
      </div>
      <div className="desk-cols">
        {a.photoUrl ? (
          <a href={a.photoUrl} target="_blank" rel="noreferrer">
            <img className="desk-photo" src={a.photoUrl} alt={`รูปหน้าร้าน ${a.shopName}`} />
          </a>
        ) : (
          <p className="muted small desk-photo none">ไม่มีรูปหน้าร้าน</p>
        )}
        <dl className="desk-facts">
          {facts.map(([k, v]) => (
            <div key={k}>
              <dt>{k}</dt>
              <dd>{v}</dd>
            </div>
          ))}
        </dl>
      </div>
      {a.lat != null && a.lng != null && (
        <p>
          <a href={mapsAt(a.lat, a.lng)} target="_blank" rel="noreferrer">
            เปิดตำแหน่งร้านบน Google Maps
          </a>{' '}
          <span className="muted small">ตรวจว่าหมุดตรงกับร้านจริง</span>
        </p>
      )}

      {open && checks && (
        <ul className="desk-checks" aria-label="ผลตรวจ">
          <Check ok>เบอร์ยืนยันด้วย OTP แล้ว</Check>
          {checks.site &&
            (checks.site.samePhone === false ? (
              <Check>เบอร์ไม่ตรงกับใบสมัคร {checks.site.ref} จากเว็บไซต์ โทรถามร้านก่อนอนุมัติ</Check>
            ) : (
              <Check ok>มาจากใบสมัคร {checks.site.ref} จากเว็บไซต์{checks.site.samePhone && ' เบอร์ตรงกัน'}</Check>
            ))}
          <Check ok={!checks.ownerShops}>{checks.ownerShops ? `เบอร์นี้มีร้านอยู่แล้ว ${num(checks.ownerShops)} ร้าน` : 'เบอร์นี้ยังไม่เคยเปิดร้าน'}</Check>
          {checks.similar.map((x, i) => (
            <Check key={i}>
              {x.metres != null && x.metres <= 100 ? 'มีร้านอยู่ใกล้กันมาก' : 'มีร้านชื่อคล้ายกัน'}: {x.name}
              {x.place && x.place !== x.name && ` ที่ ${x.place}`}
              {x.metres != null && ` ห่าง ${x.metres < 1000 ? `${num(x.metres)} เมตร` : `${num(Math.round(x.metres / 1000))} กม.`}`}
            </Check>
          ))}
          {!checks.similar.length && <Check ok>ไม่พบร้านชื่อคล้ายกัน หรือร้านอื่นในระยะ 100 เมตร</Check>}
        </ul>
      )}

      {open && (
        <>
          <div className="grid2">
            <label className="field">
              ห้างหรือตลาด
              <select
                value={placeId}
                onChange={(e) => {
                  setPlaceId(e.target.value);
                  const at = placeArea(e.target.value);
                  if (at) setAreaId(at);
                }}
              >
                <option value="">เลือกห้างหรือตลาด</option>
                <option value={STREET} disabled={a.lat == null}>
                  ไม่มี อยู่ริมถนน{a.lat == null ? ' (ร้านไม่ได้ให้ตำแหน่ง)' : ''}
                </option>
                {places.map((p) => (
                  <option key={p.id} value={p.id}>
                    {p.name}
                  </option>
                ))}
              </select>
            </label>
            <label className="field">
              ย่าน
              <select value={areaId} onChange={(e) => setAreaId(e.target.value)} disabled={!!placeArea(placeId)}>
                <option value="">เลือกย่าน</option>
                {areas.map((x) => (
                  <option key={x.id} value={x.id}>
                    {x.name} ({x.province})
                  </option>
                ))}
              </select>
            </label>
            <label className="field">
              <span>
                ชื่อสาขา <span className="hint">ไม่ใส่ = สาขา{branchHint ?? 'ตามชื่อที่ตั้ง'}</span>
              </span>
              <input value={branch} onChange={(e) => setBranch(e.target.value)} maxLength={80} placeholder={branchHint} />
            </label>
            <LinkField value={link} onChange={setLink} check={name} proven={brand} setProven={setBrand} />
          </div>
          {!areas.length && (
            <p className="notice">
              ยังไม่มีย่านในระบบ ต้องมีก่อนจึงอนุมัติได้{' '}
              <button type="button" className="btn link small" onClick={toAreas}>
                เพิ่มย่าน
              </button>
            </p>
          )}
          {asking && (
            <label className="field">
              {asking === 'changes' ? 'บอกร้านว่าต้องแก้อะไร' : 'บอกร้านว่าทำไมยังเปิดไม่ได้'}
              <textarea value={note} onChange={(e) => setNote(e.target.value)} maxLength={300} autoFocus />
            </label>
          )}
        </>
      )}
      {!open && (
        <p className="muted small">
          {a.reviewedAt && `ตรวจเมื่อ ${fmt(a.reviewedAt)} โดย ${a.reviewedBy}`}
          {a.note && ` · "${a.note}"`}
        </p>
      )}
      {err && (
        <p className="err" role="alert">
          {err}
        </p>
      )}
      {open && (
        <div className="row">
          {asking ? (
            <>
              <button
                type="button"
                className="btn"
                disabled={busy || !note.trim()}
                onClick={() =>
                  run(
                    () => api.replyApplication(a.id, { rev: a.rev, status: asking, note }),
                    asking === 'changes' ? 'ส่งให้ร้านแก้แล้ว' : 'บันทึกว่าไม่อนุมัติแล้ว',
                  )
                }
              >
                {busy ? 'กำลังส่ง…' : asking === 'changes' ? 'ส่งให้ร้านแก้' : 'ยืนยันไม่อนุมัติ'}
              </button>
              <button type="button" className="btn ghost" onClick={() => setAsking('')}>
                ยกเลิก
              </button>
            </>
          ) : (
            <>
              <button type="button" className="btn" disabled={busy} onClick={approve}>
                {busy ? 'กำลังเปิดร้าน…' : 'อนุมัติ และเปิดร้าน'}
              </button>
              <button type="button" className="btn ghost" onClick={() => setAsking('changes')}>
                ขอแก้ไข
              </button>
              <button type="button" className="btn danger desk-no" onClick={() => setAsking('rejected')}>
                ไม่อนุมัติ
              </button>
            </>
          )}
        </div>
      )}
    </section>
  );
}

const Check = ({ ok, children }: { ok?: boolean; children: React.ReactNode }) => (
  <li>
    <span className={`pill ${ok ? 'open' : 'draft'}`}>{ok ? 'ผ่าน' : 'ดูอีกครั้ง'}</span> <span>{children}</span>
  </li>
);

// What the API says about a link name while it is typed; null = nothing typed, or not known yet.
function useLinkCheck(name: string, shop: string): LinkCheck | null {
  const [check, setCheck] = useState<LinkCheck | null>(null);
  useEffect(() => {
    let on = true;
    setCheck(null);
    if (!name) return;
    const t = window.setTimeout(
      () =>
        api.checkLinkName(name, shop).then(
          (c) => on && setCheck(c),
          () => {}, // said again on saving
        ),
      300,
    );
    return () => {
      on = false;
      window.clearTimeout(t);
    };
  }, [name, shop]);
  return check;
}

function LinkField({
  value,
  onChange,
  check,
  proven,
  setProven,
}: {
  value: string;
  onChange: (v: string) => void;
  check: LinkCheck | null;
  proven: boolean;
  setProven: (v: boolean) => void;
}) {
  const id = useId();
  return (
    <div className="field">
      <label htmlFor={id}>
        ชื่อลิงก์ <span className="hint">/s/… ไม่ใส่ก็ได้ ตั้งทีหลังได้</span>
      </label>
      <input
        id={id}
        value={value}
        onChange={(e) => onChange(e.target.value.toLowerCase().trim())}
        maxLength={30}
        autoComplete="off"
        spellCheck={false}
      />
      {check && (
        <p className={`small ${check.state === 'free' ? 'ok' : 'err'}`}>{check.state === 'brand' ? 'ชื่อนี้เป็นชื่อแบรนด์' : check.message}</p>
      )}
      {check?.warn && <p className="notice">มีชื่อห้างหรือแบรนด์อยู่ข้างใน: {check.warn.join(', ')} ตรวจว่าเกี่ยวข้องกันจริง</p>}
      {check?.state === 'brand' && (
        <label className="check-line small">
          <input type="checkbox" checked={proven} onChange={(e) => setProven(e.target.checked)} />
          <span>เห็นหลักฐานแล้วว่าเป็นเจ้าของแบรนด์ หรือได้รับอนุญาต</span>
        </label>
      )}
    </div>
  );
}

// ---------------------------------------------------------------------------
// areas

function Areas({ notify, onAuthError }: PageProps) {
  const [list, setList] = useState<Area[] | null>(null);
  const [editing, setEditing] = useState<string | null>(null); // '' = a new one
  const [err, setErr] = useState('');
  const load = useCallback(
    () =>
      api.areas().then(setList, (e) => {
        if (!onAuthError(e)) setErr((e as Error).message);
      }),
    [onAuthError],
  );
  useEffect(() => {
    load();
  }, [load]);

  const form = (area?: Area) => (
    <AreaForm
      area={area}
      onAuthError={onAuthError}
      close={() => setEditing(null)}
      saved={async () => {
        await load();
        setEditing(null);
        notify('บันทึกย่านแล้ว');
      }}
    />
  );
  return (
    <section className="card form">
      <div className="head">
        <div>
          <h2>ย่าน</h2>
          <p className="muted small">ใช้ชื่อที่คนเรียก ไม่ใช่เขตราชการ ชื่อลิงก์ของย่านกันไว้ให้ SLUXPOP ร้านจองไม่ได้</p>
        </div>
        {editing !== '' && (
          <button className="btn small" onClick={() => setEditing('')}>
            + เพิ่มย่าน
          </button>
        )}
      </div>
      {err && <p className="err">{err}</p>}
      {editing === '' && form()}
      {list === null && !err && <p className="muted">กำลังโหลด…</p>}
      {list && !list.length && editing !== '' && <p className="muted small">ยังไม่มีย่าน เพิ่มย่านที่จะเริ่มหาร้านก่อน เช่น ลาดพร้าว</p>}
      <ul className="lines">
        {list?.map((a) =>
          editing === a.id ? (
            <li key={a.id}>{form(a)}</li>
          ) : (
            <li key={a.id} className="line">
              <div className="grow">
                <strong>{a.name}</strong>
                <p className="muted small">
                  {a.province} · /{a.linkName} · {num(a.places)} สถานที่
                </p>
              </div>
              <button className="btn ghost small" aria-label={`แก้ไขย่าน ${a.name}`} onClick={() => setEditing(a.id)}>
                แก้ไข
              </button>
              {!a.places && (
                <button
                  className="btn danger small"
                  aria-label={`ลบย่าน ${a.name}`}
                  onClick={() => {
                    if (!window.confirm(`ลบย่าน "${a.name}" ?`)) return;
                    setErr('');
                    api.deleteArea(a.id).then(
                      () => {
                        notify('ลบย่านแล้ว');
                        load();
                      },
                      (e) => !onAuthError(e) && setErr((e as Error).message),
                    );
                  }}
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

function AreaForm({
  area,
  close,
  saved,
  onAuthError,
}: {
  area?: Area;
  close: () => void;
  saved: () => Promise<void>;
  onAuthError: (e: unknown) => boolean;
}) {
  const regions = useRegions();
  const [name, setName] = useState(area?.name ?? '');
  const [province, setProvince] = useState(area?.province ?? 'กรุงเทพมหานคร');
  const [linkName, setLinkName] = useState(area?.linkName ?? '');
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState('');
  return (
    <form
      className="subform"
      aria-label={area ? `แก้ไขย่าน ${area.name}` : 'ย่านใหม่'}
      onSubmit={async (e) => {
        e.preventDefault();
        setErr('');
        setBusy(true);
        try {
          await api.saveArea(area?.id ?? null, { name, province, linkName });
          await saved();
        } catch (x) {
          if (!onAuthError(x)) setErr((x as Error).message);
          setBusy(false);
        }
      }}
    >
      <div className="grid2">
        <label className="field">
          ชื่อย่าน
          <input value={name} onChange={(e) => setName(e.target.value)} maxLength={80} placeholder="เช่น ลาดพร้าว" autoFocus required />
        </label>
        <label className="field">
          จังหวัด
          <select value={province} onChange={(e) => setProvince(e.target.value)}>
            {!regions.length && <option>{province}</option>}
            <ProvinceOptions regions={regions} />
          </select>
        </label>
        <label className="field">
          <span>
            ชื่อลิงก์ <span className="hint">อังกฤษ เช่น ladprao</span>
          </span>
          <input
            value={linkName}
            onChange={(e) => setLinkName(e.target.value.toLowerCase().trim())}
            maxLength={30}
            autoComplete="off"
            spellCheck={false}
            required
          />
        </label>
      </div>
      {err && (
        <p className="err" role="alert">
          {err}
        </p>
      )}
      <div className="row end">
        <button type="button" className="btn ghost small" onClick={close}>
          ยกเลิก
        </button>
        <button className="btn small" disabled={busy}>
          {busy ? 'กำลังบันทึก…' : 'บันทึกย่าน'}
        </button>
      </div>
    </form>
  );
}

// ---------------------------------------------------------------------------
// link names

function LinkNames({ notify, onAuthError }: PageProps) {
  const [list, setList] = useState<LinkName[] | null>(null);
  const [kind, setKind] = useState('');
  const [q, setQ] = useState('');
  const [name, setName] = useState('');
  const [newKind, setNewKind] = useState<SpecialKind>('brand');
  const [note, setNote] = useState('');
  const [err, setErr] = useState('');
  const [busy, setBusy] = useState(false);
  const [renaming, setRenaming] = useState(''); // a shop's id

  const fail = useCallback((e: unknown) => void (!onAuthError(e) && setErr((e as Error).message)), [onAuthError]);
  const load = useCallback(() => api.linkNames().then(setList, fail), [fail]);
  useEffect(() => {
    load();
  }, [load]);

  const text = q.trim().toLowerCase();
  const found = (list ?? []).filter(
    (x) => (!kind || x.kind === kind) && (!text || `${x.name} ${x.owner} ${x.note}`.toLowerCase().includes(text)),
  );
  const kindName = (k: string) => linkKinds.find(([id]) => id === k)?.[1] ?? k;

  return (
    <>
      <section className="card form">
        <div>
          <h2>กันชื่อพิเศษเพิ่ม</h2>
          <p className="muted small">ร้านจองชื่อพิเศษไม่ได้ แม้เขียนมีหรือไม่มีขีดกลาง ย่านและห้างที่เพิ่มในระบบกันให้อัตโนมัติ</p>
        </div>
        <form
          className="form"
          onSubmit={async (e) => {
            e.preventDefault();
            setErr('');
            setBusy(true);
            try {
              await api.addLinkName({ name, kind: newKind, note });
              setName('');
              setNote('');
              await load();
              notify(`กันชื่อ ${name} แล้ว`);
            } catch (x) {
              fail(x);
            } finally {
              setBusy(false);
            }
          }}
        >
          <div className="grid2">
            <label className="field">
              ชื่อ
              <input
                value={name}
                onChange={(e) => setName(e.target.value.toLowerCase().trim())}
                maxLength={30}
                placeholder="เช่น starbucks"
                autoComplete="off"
                spellCheck={false}
                required
              />
            </label>
            <label className="field">
              ชนิด
              <select value={newKind} onChange={(e) => setNewKind(e.target.value as SpecialKind)}>
                {linkKinds
                  .filter(([k]) => k !== 'shop')
                  .map(([k, label]) => (
                    <option key={k} value={k}>
                      {label}
                    </option>
                  ))}
              </select>
            </label>
            <label className="field">
              หมายเหตุ
              <input value={note} onChange={(e) => setNote(e.target.value)} maxLength={100} placeholder="เช่น สตาร์บัคส์" />
            </label>
          </div>
          <div className="row end">
            <button className="btn small" disabled={busy || !name}>
              กันชื่อนี้
            </button>
          </div>
        </form>
      </section>
      {err && (
        <p className="err" role="alert">
          {err}
        </p>
      )}
      <div className="row">
        <input
          className="grow"
          type="search"
          aria-label="ค้นหาชื่อลิงก์"
          placeholder="ค้นหาชื่อลิงก์หรือชื่อร้าน"
          value={q}
          onChange={(e) => setQ(e.target.value)}
        />
        <select aria-label="ชนิดของชื่อ" style={{ width: 'auto' }} value={kind} onChange={(e) => setKind(e.target.value)}>
          <option value="">ทุกชนิด</option>
          {linkKinds.map(([k, label]) => (
            <option key={k} value={k}>
              {label}
            </option>
          ))}
        </select>
      </div>
      {list === null && !err && <p className="muted">กำลังโหลด…</p>}
      {list && (
        <div className="card table-card">
          <table>
            <thead>
              <tr>
                <th>ชื่อลิงก์ ({num(found.length)})</th>
                <th>ชนิด</th>
                <th>ของ</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {found.map((x) => (
                <tr key={x.name}>
                  <td>
                    <strong>{x.name}</strong>
                    {!x.current && <p className="muted small">ชื่อเก่า ยังเป็นของร้านนี้</p>}
                  </td>
                  <td>{kindName(x.kind)}</td>
                  <td>
                    {renaming && renaming === x.shopId && x.current ? (
                      <RenameShop
                        shop={x}
                        close={() => setRenaming('')}
                        saved={async () => {
                          await load();
                          setRenaming('');
                          notify('เปลี่ยนชื่อลิงก์แล้ว');
                        }}
                        onAuthError={onAuthError}
                      />
                    ) : (
                      x.owner || <span className="muted small">{x.note || 'กันไว้'}</span>
                    )}
                  </td>
                  <td className="right">
                    {x.kind === 'shop' && x.current && renaming !== x.shopId && (
                      <button className="btn ghost small" aria-label={`เปลี่ยนชื่อ ${x.name}`} onClick={() => setRenaming(x.shopId)}>
                        เปลี่ยนชื่อ
                      </button>
                    )}
                    {x.kind !== 'shop' && !x.owner && (
                      <button
                        className="btn danger small"
                        aria-label={`ปลดชื่อ ${x.name}`}
                        onClick={() => {
                          if (!window.confirm(`ปลดชื่อ "${x.name}" ? ร้านทั่วไปจะขอใช้ชื่อนี้ได้`)) return;
                          setErr('');
                          api.deleteLinkName(x.name).then(() => {
                            notify(`ปลดชื่อ ${x.name} แล้ว`);
                            load();
                          }, fail);
                        }}
                      >
                        ปลด
                      </button>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
          {!found.length && <p className="muted none">ไม่พบชื่อนี้ ยังไม่มีใครใช้และไม่ได้กันไว้</p>}
        </div>
      )}
    </>
  );
}

function RenameShop({
  shop,
  close,
  saved,
  onAuthError,
}: {
  shop: LinkName;
  close: () => void;
  saved: () => Promise<void>;
  onAuthError: (e: unknown) => boolean;
}) {
  const [name, setName] = useState('');
  const [proven, setProven] = useState(false);
  const [err, setErr] = useState('');
  const [busy, setBusy] = useState(false);
  const check = useLinkCheck(name, shop.shopId);
  return (
    <form
      className="form"
      aria-label={`เปลี่ยนชื่อลิงก์ของ ${shop.owner}`}
      onSubmit={async (e) => {
        e.preventDefault();
        setErr('');
        setBusy(true);
        try {
          await api.setShopLink(shop.shopId, name, proven && check?.state === 'brand');
          await saved();
        } catch (x) {
          if (!onAuthError(x)) setErr((x as Error).message);
          setBusy(false);
        }
      }}
    >
      <strong>{shop.owner}</strong>
      <LinkField value={name} onChange={setName} check={check} proven={proven} setProven={setProven} />
      <p className="muted small">เปลี่ยนได้ปีละ 1 ครั้ง ชื่อเก่ายังเป็นของร้านนี้</p>
      {err && (
        <p className="err" role="alert">
          {err}
        </p>
      )}
      <div className="row">
        <button className="btn small" disabled={busy || !name}>
          บันทึก
        </button>
        <button type="button" className="btn ghost small" onClick={close}>
          ยกเลิก
        </button>
      </div>
    </form>
  );
}
