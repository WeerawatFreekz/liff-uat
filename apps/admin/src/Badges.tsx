// Badges shops earn from their numbers (apps/api/internal/httpapi/badges.go):
// who has which one, and what each shop still lacks. Customers see them in
// the app, of sample shops too: those are ranked among themselves.
import { useEffect, useState, type ReactNode } from 'react';
import { api, categories, type BadgeKind, type BadgeShop, type BadgeView } from './api';

interface PageProps {
  onAuthError: (e: unknown) => boolean;
}

const KINDS: [BadgeKind, string][] = [
  ['top', 'ที่ 1 ของหมวด'],
  ['hot', 'กำลังป๊อป'],
  ['area', 'ดังในย่าน'],
  ['love', 'ขวัญใจ'],
  ['people', 'ใช้ 100+'],
  ['new', 'ร้านใหม่'],
];
const nameOf = (k: BadgeKind) => KINDS.find(([x]) => x === k)![1];
const frontOf = (s: BadgeShop) => (s.front === 'people' ? `ใช้ ${s.used}` : s.front ? nameOf(s.front) : 'ไม่มี');

type From = 'all' | 'real' | 'sample';
type Pick = '' | BadgeKind | 'none' | 'out';

const num = (n: number) => n.toLocaleString('th-TH');
const has = (s: BadgeShop, k: BadgeKind) => s.badges.some((b) => b.kind === k && b.got);
const fits = (s: BadgeShop, p: Pick) => (p === '' ? true : p === 'out' ? !!s.out : p === 'none' ? !s.out && !s.front : has(s, p));
const month = (m: string) => new Date(`${m}-01T00:00:00Z`).toLocaleDateString('th-TH', { month: 'long', year: 'numeric', timeZone: 'UTC' });

export function Badges({ onAuthError }: PageProps) {
  const [from, setFrom] = useState<From>('all');
  const [data, setData] = useState<{ real: BadgeView; sample: BadgeView } | null>(null);
  const [pick, setPick] = useState<Pick>('');
  const [q, setQ] = useState('');
  const [chosen, setChosen] = useState('');
  const [err, setErr] = useState('');

  useEffect(() => {
    Promise.all([api.badges(false), api.badges(true)]).then(
      ([real, sample]) => setData({ real: { ...real, shops: real.shops.filter((s) => s.out !== 'sample') }, sample }),
      (e) => {
        if (!onAuthError(e)) setErr((e as Error).message);
      },
    );
  }, [onAuthError]);

  // On a phone the details are below the list: go there.
  function choose(id: string) {
    setChosen(id);
    if (window.matchMedia('(max-width: 900px)').matches)
      requestAnimationFrame(() => document.querySelector('.desk-one')?.scrollIntoView({ block: 'start' }));
  }

  const real = data?.real.shops ?? [];
  const sample = data?.sample.shops ?? [];
  const isSample = (s: BadgeShop) => sample.includes(s);
  const list = from === 'real' ? real : from === 'sample' ? sample : [...real, ...sample].sort((a, b) => b.ever - a.ever);
  const words = q.trim().toLowerCase();
  const shown = list.filter((s) => fits(s, pick) && (!words || s.name.toLowerCase().includes(words)));
  const one = shown.find((s) => s.id === chosen) ?? shown[0];
  const picks: [Pick, string][] = [['', 'ทุกป้าย'], ...KINDS, ['none', 'ยังไม่มีป้าย'], ['out', 'ร้าน Private']];
  const froms: [From, string, number][] = [
    ['all', 'ทุกร้าน', real.length + sample.length],
    ['real', 'ร้านจริง', real.length],
    ['sample', 'ร้านตัวอย่าง', sample.length],
  ];

  return (
    <main className="page">
      <div className="head">
        <div>
          <h1>ป้ายรางวัล</h1>
          <p className="muted small">ป้ายที่ลูกค้าเห็นในแอป ร้านไหนได้อะไร และได้เพราะอะไร</p>
        </div>
        {sample.length > 0 && (
          <div className="seg" role="group" aria-label="ร้านที่แสดง">
            {froms.map(([k, label, n]) => (
              <button key={k} type="button" aria-pressed={from === k} onClick={() => setFrom(k)}>
                {label} {num(n)}
              </button>
            ))}
          </div>
        )}
      </div>
      {err && (
        <p className="err" role="alert">
          {err}
        </p>
      )}
      {from !== 'real' && sample.length > 0 && (
        <p className="notice">ร้านตัวอย่างใช้ยอดสมมติและแข่งกันเอง ไม่ปนกับอันดับของร้านจริง แต่คิดด้วยกติกาเดียวกัน</p>
      )}
      {!data && !err && <p className="muted">กำลังโหลด…</p>}
      {data && list.length === 0 && (
        <div className="card empty">
          <h2>ยังไม่มีร้านในระบบ</h2>
          <p className="muted">เมื่อมีร้านและลูกค้าใช้คูปอง ป้ายจะคำนวณให้เอง</p>
        </div>
      )}
      {data && list.length > 0 && (
        <>
          <div className="card campaign-filters">
            <input type="search" value={q} onChange={(e) => setQ(e.target.value)} placeholder="ค้นหาชื่อร้าน" aria-label="ค้นหาร้าน" />
            <div className="chips" role="group" aria-label="ป้าย">
              {picks.map(([k, label]) => (
                <button key={k} type="button" aria-pressed={pick === k} onClick={() => setPick(k)}>
                  {label} <span>{num(list.filter((s) => fits(s, k)).length)}</span>
                </button>
              ))}
            </div>
          </div>
          {!one ? (
            <div className="card empty">
              <h2>ไม่มีร้านที่ตรง</h2>
              <p className="muted">เลือกป้ายอื่นหรือล้างคำค้นด้านบน</p>
            </div>
          ) : (
            <div className="desk">
              <ul className="desk-list" aria-label="ร้าน">
                {shown.map((s) => (
                  <li key={s.id}>
                    <button type="button" aria-current={s === one ? 'true' : undefined} onClick={() => choose(s.id)}>
                      <b>{s.name}</b>
                      <Pill s={s} />
                      <span className="muted small">
                        {isSample(s) ? `ร้านตัวอย่าง ยอดสมมติ ${num(s.ever)} คน` : `คนใช้จริง ${num(s.ever)} คน`}
                      </span>
                    </button>
                  </li>
                ))}
              </ul>
              <One s={one} sample={isSample(one)} month={month(data.real.month)} />
            </div>
          )}
          {from !== 'sample' && real.length > 0 && <Groups data={data.real} />}
          {from !== 'real' && sample.length > 0 && <Groups data={data.sample} />}
        </>
      )}
    </main>
  );
}

const Pill = ({ s }: { s: BadgeShop }) =>
  s.out ? (
    <span className="pill closed">ร้าน Private</span>
  ) : s.front ? (
    <span className="pill open">{frontOf(s)}</span>
  ) : (
    <span className="pill draft">ยังไม่มีป้าย</span>
  );

function One({ s, sample, month }: { s: BadgeShop; sample: boolean; month: string }) {
  const people: [string, ReactNode][] = [
    ['ทั้งหมด', `${num(s.ever)} คน`],
    [month, `${num(s.lastMonth)} คน`],
    ['เดือนนี้', `${num(s.thisMonth)} คน`],
    ['90 วัน', `${num(s.days90)} คน กลับมา ${num(s.back90)} คน`],
  ];
  const shop: [string, ReactNode][] = [
    ['หมวด', (s.category && categories.find(([k]) => k === s.category)?.[1]) || 'ยังไม่ระบุ'],
    ['ป้ายที่โชว์', frontOf(s)],
  ];
  return (
    <section className="card form desk-one" aria-label={s.name}>
      <div className="head">
        <h2>{s.name}</h2>
        <Pill s={s} />
      </div>
      <div className="desk-cols">
        <Facts title={sample ? 'คนใช้ (ยอดสมมติ)' : 'คนใช้จริง'} rows={people} />
        <Facts title="ร้าน" rows={shop} />
      </div>
      <p className="muted small">นับเมื่อพนักงานสแกนหรือใส่รหัสร้านหรือสาขา 1 คนนับครั้งเดียวต่อร้าน</p>
      {s.out ? (
        <p className="notice">ร้าน Private ไม่ได้ป้าย และไม่ถูกนับในอันดับ</p>
      ) : (
        <div>
          <h3>ป้ายแต่ละแบบ</h3>
          <ul className="lines">
            {s.badges.map((b) => (
              <li key={b.kind} className="line">
                <div className="grow">
                  <b>{b.kind === 'people' ? 'ใช้ 100+ / 500+ / 1,000+' : nameOf(b.kind)}</b>
                  <div className="muted small">{b.note}</div>
                </div>
                <span className={`pill ${b.got ? 'open' : 'closed'}`}>{b.got ? 'ได้ป้าย' : 'ยังไม่ได้'}</span>
              </li>
            ))}
          </ul>
        </div>
      )}
    </section>
  );
}

/** Categories and areas: how many shops they have, and who won. */
const Groups = ({ data }: { data: BadgeView }) => (
  <section className="card">
    <h2>หมวดและย่านที่จัดอันดับ{data.demo && ' (ร้านตัวอย่าง)'}</h2>
    <p className="muted small">
      คิดจากเดือน{month(data.month)} ต้องมีอย่างน้อย {num(data.needShops)} ร้าน {data.demo ? 'นับเฉพาะร้านตัวอย่าง' : 'ไม่นับร้านตัวอย่างและร้าน Private'}
    </p>
    <ul className="lines">
      {data.groups.map((g) => (
        <li key={g.kind + g.id + g.name} className="line">
          <div className="grow">
            <b>{g.name}</b>
            <div className="muted small">
              {num(g.shops)} ร้าน{g.got.length > 0 && ` ได้ป้าย: ${g.got.join(', ')}`}
            </div>
          </div>
          <span className={`pill ${g.got.length ? 'open' : g.shops < data.needShops ? 'closed' : 'draft'}`}>
            {g.got.length ? 'มีผู้ได้ป้าย' : g.shops < data.needShops ? `ขาดอีก ${num(data.needShops - g.shops)} ร้าน` : 'คนใช้ยังไม่ถึงเกณฑ์'}
          </span>
        </li>
      ))}
    </ul>
    {!data.groups.some((g) => g.kind === 'area') && <p className="muted small">ยังไม่มีย่านที่มีร้านร่วม ตั้งย่านให้สถานที่ได้ที่หน้าสถานที่ / ห้าง</p>}
  </section>
);

const Facts = ({ title, rows }: { title: string; rows: [string, ReactNode][] }) => (
  <div className="stack-lg">
    <h3>{title}</h3>
    <dl className="desk-facts">
      {rows.map(([k, v]) => (
        <div key={k}>
          <dt>{k}</dt>
          <dd>{v}</dd>
        </div>
      ))}
    </dl>
  </div>
);
