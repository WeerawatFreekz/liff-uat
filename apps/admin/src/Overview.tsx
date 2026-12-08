// The console's first page: how today is going, what needs the Admin, and how
// the campaigns did lately. The TV screens show the same numbers, read from the
// same endpoints, for people who only look.
import { useCallback, useEffect, useRef, useState, type PointerEvent } from 'react';
import { api, type Campaign, type WantedCoupon, type Workspace } from './api';
import { noImage, noImageOnError } from './noImage';
import { addDays, clock, dash, dayList, dayName, fmtDay, lastWeekday, num, sum, thaiDay, within } from './screen/data';
import type { AppData, Metric, Now, Ranked } from './screen/data';
import { Change, Mark, needs, type Light } from './screen/parts';

const METRICS: [Metric, string][] = [
  ['open', 'เปิดแอป'],
  ['view', 'เปิดดูคูปอง'],
  ['claim', 'รับสิทธิ์'],
  ['used', 'ใช้จริงที่ร้าน'],
];
// Whole weeks, so a period and the one before it have the same weekdays.
const PERIODS: [number, string][] = [
  [7, '7 วัน'],
  [28, '4 สัปดาห์'],
  [84, '12 สัปดาห์'],
];
const PHASES: [Campaign['phase'], string][] = [
  ['open', 'เปิดรับ'],
  ['upcoming', 'รอเปิด'],
  ['full', 'เต็มแล้ว'],
  ['draft', 'ฉบับร่าง'],
];
const SHOWN = 5;

interface Live {
  app: AppData;
  now: Now;
  campaigns: Campaign[];
  shops: Workspace[];
}
interface Todo {
  id: string;
  k: Light;
  title: string;
  what: string;
  go: () => void;
}

export function Overview({
  create,
  edit,
  claims,
  toCampaigns,
  toShops,
  toWanted,
  onAuthError,
}: {
  create: () => void;
  edit: (c: Campaign) => void;
  claims: (c: Campaign) => void;
  toCampaigns: () => void;
  toShops: () => void;
  toWanted: () => void;
  onAuthError: (e: unknown) => boolean;
}) {
  const [live, setLive] = useState<Live | null>(null);
  const [err, setErr] = useState('');
  const [wanted, setWanted] = useState<WantedCoupon[] | null>(null);
  const [wantedErr, setWantedErr] = useState('');
  const [all, setAll] = useState(false);

  const load = useCallback(async () => {
    try {
      const [app, now, campaigns, shops] = await Promise.all([dash.app(), dash.now(), api.campaigns(), api.workspaces()]);
      setLive({ app, now, campaigns, shops });
      setErr('');
    } catch (e) {
      if (!onAuthError(e)) setErr((e as Error).message);
    }
  }, [onAuthError]);
  useEffect(() => {
    load();
    const t = window.setInterval(() => document.hidden || load(), 30000);
    return () => window.clearInterval(t);
  }, [load]);
  useEffect(() => {
    api.wanted(30).then(setWanted, (e: Error) => onAuthError(e) || setWantedErr(e.message));
  }, [onAuthError]);

  const at = live ? Date.parse(live.app.now) : Date.now();
  const today = thaiDay(at);
  const than = lastWeekday(today);
  const todo = live ? todos(live, at, { edit, claims, toShops }) : [];

  return (
    <main className="page overview">
      <div className="head">
        <div>
          <h1>ภาพรวม</h1>
          <p className="muted small">
            {dayName(today)}
            {live && ` อัปเดต ${clock(at).slice(0, 5)} น.`}
          </p>
        </div>
        <button className="btn" onClick={create}>
          + สร้างแคมเปญ
        </button>
      </div>
      {err && (
        <p className="err" role="alert">
          {live ? `อัปเดตไม่ได้: ${err} ตัวเลขด้านล่างเป็นของรอบก่อน` : err}
        </p>
      )}
      {!live && !err && <p className="muted">กำลังโหลด…</p>}

      {live && (
        <section className="card today" aria-label="วันนี้">
          {METRICS.map(([m, label]) => {
            const s = live.app.series[m];
            const n = sum(s.today);
            return (
              <div key={m}>
                <span>{label}วันนี้</span>
                <strong>{num(n)}</strong>
                <small className="muted">
                  {s.from ? (
                    `เริ่มเทียบได้ ${dayName(s.from)}`
                  ) : s.soFar >= 1 ? (
                    <>
                      <Change now={n} was={s.soFar} /> จาก{than}เวลาเดียวกัน
                    </>
                  ) : (
                    `${than}ถึงเวลานี้ยังไม่มี`
                  )}
                </small>
              </div>
            );
          })}
        </section>
      )}

      <div className="cols">
        <div className="side">
          {live && (
            <section className="card">
              <h2>ต้องดูแล{todo.length > 0 && ` ${num(todo.length)} เรื่อง`}</h2>
              {!todo.length && <p className="muted">ตอนนี้ไม่มีเรื่องที่ต้องดูแล</p>}
              <ul className="todo">
                {(all ? todo : todo.slice(0, SHOWN)).map((t) => (
                  <li key={t.id}>
                    <button onClick={t.go}>
                      <span className={t.k}>
                        <Mark k={t.k} />
                      </span>
                      <span>
                        <b>{t.title}</b>
                        <small className="muted">{t.what}</small>
                      </span>
                    </button>
                  </li>
                ))}
              </ul>
              {todo.length > SHOWN && (
                <button className="more" onClick={() => setAll(!all)}>
                  {all ? 'แสดงน้อยลง' : `ดูอีก ${num(todo.length - SHOWN)} เรื่อง`}
                </button>
              )}
            </section>
          )}
          {live && (
            <section className="card">
              <h2>แคมเปญ</h2>
              <dl className="phases">
                {PHASES.map(([p, label]) => (
                  <div key={p}>
                    <dt>{label}</dt>
                    <dd>{num(live.campaigns.filter((c) => c.phase === p).length)}</dd>
                  </div>
                ))}
              </dl>
              <button className="more" onClick={toCampaigns}>
                ดูแคมเปญทั้งหมด
              </button>
            </section>
          )}
          <section className="card">
            <h2>คนค้นหา แต่ยังไม่มีคูปอง</h2>
            <p className="muted small">30 วันล่าสุด</p>
            {wantedErr && <p className="err">{wantedErr}</p>}
            {!wanted && !wantedErr && <p className="muted">กำลังโหลด…</p>}
            {wanted?.length === 0 && <p className="muted">ทุกคำที่คนค้นมีคูปองที่ตรงแล้ว</p>}
            {!!wanted?.length && (
              <>
                <ol className="wanted">
                  {wanted.slice(0, SHOWN).map((w) => (
                    <li key={w.word}>
                      <span>{w.word}</span>
                      <span className="muted">{num(w.searches)} ครั้ง</span>
                    </li>
                  ))}
                </ol>
                <button className="more" onClick={toWanted}>
                  ดูรายละเอียด
                </button>
              </>
            )}
          </section>
        </div>
        <Results today={today} campaigns={live?.campaigns ?? []} claims={claims} onAuthError={onAuthError} />
      </div>
    </main>
  );
}

/** What the Admin can do something about, most urgent first. */
function todos(
  { now, campaigns, shops }: Live,
  at: number,
  to: { edit: (c: Campaign) => void; claims: (c: Campaign) => void; toShops: () => void },
): Todo[] {
  const out: Todo[] = [];
  const running = campaigns.filter((c) => c.phase === 'open' || c.phase === 'full');
  const byID = new Map(campaigns.map((c) => [c.id, c]));

  const noCode = shops.filter((w) => !w.redeemCode && running.some((c) => c.workspaceId === w.id && !c.branches.length));
  if (noCode.length)
    out.push({
      id: 'codes',
      k: 'red',
      title: noCode.length === 1 ? `${noCode[0].name} ยังไม่ตั้งรหัสยืนยัน` : `${num(noCode.length)} ร้านยังไม่ตั้งรหัสยืนยัน`,
      what: 'มีแคมเปญเปิดอยู่ แต่ลูกค้าใช้สิทธิ์ที่ร้านไม่ได้',
      go: to.toShops,
    });

  const listed = new Set<string>();
  for (const c of now.coupons) {
    const campaign = byID.get(c.id);
    if (c.state === 'ok' || !campaign) continue;
    const z = needs(c);
    listed.add(c.id);
    out.push({
      id: c.id,
      k: z.k,
      title: c.title,
      what: `${z.what} ${z.so}`,
      go: () => (c.state === 'few_claims' ? to.edit(campaign) : to.claims(campaign)),
    });
  }
  for (const c of campaigns) {
    const hours = (Date.parse(c.closesAt) - at) / 36e5;
    if (c.phase !== 'open' || listed.has(c.id) || hours <= 0 || hours > 48) continue;
    out.push({
      id: c.id,
      k: 'yel',
      title: c.title,
      what: `ปิดรับใน ${hours < 1 ? 'ไม่ถึง 1' : num(Math.floor(hours))} ชม. เหลือ ${num(Math.max(0, c.capacity - c.granted))} สิทธิ์`,
      go: () => to.edit(c),
    });
  }
  return out.sort((a, b) => Number(b.k === 'red') - Number(a.k === 'red'));
}

// Whole days only, up to yesterday: today is not over and would look like a fall.
function Results({
  today,
  campaigns,
  claims,
  onAuthError,
}: {
  today: string;
  campaigns: Campaign[];
  claims: (c: Campaign) => void;
  onAuthError: (e: unknown) => boolean;
}) {
  const [len, setLen] = useState(28);
  const [got, setGot] = useState<{ key: string; list: Ranked[] } | null>(null);
  const [err, setErr] = useState('');

  const to = addDays(today, -1);
  const from = addDays(today, -len);
  const pfrom = addDays(from, -len);
  const pto = addDays(from, -1);
  const key = pfrom + to;
  useEffect(() => {
    let on = true;
    setErr('');
    // Both periods at once: the days tell them apart.
    dash.redeemed({ from: pfrom, to, pfrom, pto: pfrom, name: '', than: '' }).then(
      (d) => on && setGot({ key, list: d.coupons }),
      (e: Error) => on && !onAuthError(e) && setErr(e.message),
    );
    return () => {
      on = false;
    };
  }, [key, pfrom, to, onAuthError]);

  const list = got?.key === key ? got.list : null;
  const coupons = list ?? [];
  const days = dayList(from, to);
  const daily = (i: 0 | 1) => days.map((d) => sum(coupons.map((c) => c.days[d]?.[i] ?? 0)));
  const [taken, used] = [daily(0), daily(1)];
  const before = (i: 0 | 1) => sum(coupons.map((c) => within(c.days, pfrom, pto, i)));
  const top = coupons
    .map((c) => ({
      c,
      taken: within(c.days, from, to, 0),
      used: within(c.days, from, to, 1),
      was: within(c.days, pfrom, pto, 1),
    }))
    .filter((x) => x.taken + x.used > 0)
    .sort((a, b) => b.used - a.used || b.taken - a.taken)
    .slice(0, 8);

  return (
    <section className="card results">
      <div className="head">
        <div>
          <h2>รับสิทธิ์และใช้จริงรายวัน</h2>
          <p className="muted small">
            {fmtDay(from)} – {fmtDay(to)} เทียบ {fmtDay(pfrom)} – {fmtDay(pto)}
          </p>
        </div>
        <div className="seg" role="group" aria-label="ช่วงเวลา">
          {PERIODS.map(([n, label]) => (
            <button key={n} aria-pressed={n === len} onClick={() => setLen(n)}>
              {label}
            </button>
          ))}
        </div>
      </div>
      {err && <p className="err">{err}</p>}
      {!list && !err && <p className="muted chart-space">กำลังโหลด…</p>}
      {list && !top.length && <p className="muted none">ช่วงนี้ยังไม่มีคนรับหรือใช้สิทธิ์</p>}
      {top.length > 0 && (
        <>
          <div className="legend">
            <div>
              <i className="taken" />
              รับสิทธิ์ <b>{num(sum(taken))}</b> <Change now={sum(taken)} was={before(0)} none="ช่วงก่อนหน้าไม่มี" />
            </div>
            <div>
              <i className="used" />
              ใช้จริงที่ร้าน <b>{num(sum(used))}</b> <Change now={sum(used)} was={before(1)} none="ช่วงก่อนหน้าไม่มี" />
            </div>
          </div>
          <DayChart days={days} taken={taken} used={used} />
          <details>
            <summary className="small">ดูรายวันเป็นตาราง</summary>
            <div className="table-card tall">
              <table>
                <thead>
                  <tr>
                    <th>วัน</th>
                    <th className="right">รับสิทธิ์</th>
                    <th className="right">ใช้จริง</th>
                  </tr>
                </thead>
                <tbody>
                  {days
                    .map((d, i) => (
                      <tr key={d}>
                        <td>{dayName(d)}</td>
                        <td className="num right">{num(taken[i])}</td>
                        <td className="num right">{num(used[i])}</td>
                      </tr>
                    ))
                    .reverse()}
                </tbody>
              </table>
            </div>
          </details>
          <h2 className="gap">คูปองที่ใช้จริงมากสุด</h2>
          <div className="table-card top-coupons">
            <table>
              <thead>
                <tr>
                  <th>คูปอง</th>
                  <th className="right">รับสิทธิ์</th>
                  <th className="right">ใช้จริง</th>
                  <th className="right">เทียบช่วงก่อน</th>
                </tr>
              </thead>
              <tbody>
                {top.map(({ c, taken, used, was }) => {
                  const campaign = campaigns.find((x) => x.id === c.id);
                  return (
                    <tr key={c.id}>
                      <td>
                        <div className="coupon-cell">
                          <img className="thumb" src={c.imageUrl || noImage} alt="" onError={noImageOnError} />
                          <div>
                            {campaign ? (
                              <button className="name" onClick={() => claims(campaign)}>
                                {c.title}
                              </button>
                            ) : (
                              <b>{c.title}</b>
                            )}
                            <p className="muted small">
                              {c.shop}
                              {c.ended && ' (จบแล้ว)'}
                            </p>
                          </div>
                        </div>
                      </td>
                      <td className="num right">{num(taken)}</td>
                      <td className="num right">
                        <b>{num(used)}</b>
                      </td>
                      <td className="num right">
                        <Change now={used} was={was} none={used ? 'ใหม่' : '–'} />
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        </>
      )}
    </section>
  );
}

function DayChart({ days, taken, used }: { days: string[]; taken: number[]; used: number[] }) {
  const box = useRef<HTMLDivElement>(null);
  const [w, setW] = useState(0);
  const [hover, setHover] = useState<number | null>(null);
  useEffect(() => {
    const el = box.current!;
    const ro = new ResizeObserver(() => setW(el.clientWidth));
    ro.observe(el);
    return () => ro.disconnect();
  }, []);

  const h = 240;
  const [L, R, T, B] = [44, 14, 12, 28];
  const n = days.length;
  const raw = Math.max(4, ...taken, ...used);
  const mag = 10 ** Math.floor(Math.log10(raw / 4));
  const step = [1, 2, 5, 10].map((x) => x * mag).find((x) => raw / x <= 4)!;
  const max = Math.ceil(raw / step) * step;
  const x = (i: number) => L + (i * (w - L - R)) / (n - 1);
  const y = (v: number) => h - B - (v * (h - T - B)) / max;
  const path = (a: number[]) => a.map((v, i) => `${i ? 'L' : 'M'}${x(i).toFixed(1)} ${y(v).toFixed(1)}`).join('');
  // Dates are a whole number of weeks apart, unless every day fits.
  const every = n <= 7 ? 1 : Math.ceil(((n / 7) * 64) / Math.max(1, w - L - R)) * 7;
  const move = (e: PointerEvent) => {
    const px = e.clientX - box.current!.getBoundingClientRect().left;
    setHover(Math.max(0, Math.min(n - 1, Math.round(((px - L) * (n - 1)) / (w - L - R)))));
  };
  const at = hover !== null && hover < n ? hover : null;

  return (
    <div className="daychart" ref={box} onPointerMove={move} onPointerDown={move} onPointerLeave={() => setHover(null)}>
      {w > 0 && (
        <svg width={w} height={h} role="img" aria-label={`รับสิทธิ์และใช้จริงรายวัน ${fmtDay(days[0])} ถึง ${fmtDay(days[n - 1])}`}>
          {Array.from({ length: Math.round(max / step) + 1 }, (_, i) => i * step).map((v) => (
            <g key={v}>
              <path className="rule" d={`M${L} ${y(v)}H${w - R}`} />
              <text x={L - 8} y={y(v) + 4} textAnchor="end">
                {num(v)}
              </text>
            </g>
          ))}
          {days.map(
            (d, i) =>
              (n - 1 - i) % every === 0 && (
                <text key={d} x={i === n - 1 ? w : x(i)} y={h - 8} textAnchor={i === n - 1 ? 'end' : 'middle'}>
                  {fmtDay(d)}
                </text>
              ),
          )}
          {at !== null && <path className="cross" d={`M${x(at)} ${T}V${h - B}`} />}
          <path className="line taken" d={path(taken)} />
          <path className="line used" d={path(used)} />
          {at !== null && (
            <>
              <circle className="taken" cx={x(at)} cy={y(taken[at])} r="4.5" />
              <circle className="used" cx={x(at)} cy={y(used[at])} r="4.5" />
            </>
          )}
        </svg>
      )}
      {at !== null && (
        <div className="tip" style={x(at) > w / 2 ? { right: w - x(at) + 12 } : { left: x(at) + 12 }}>
          <b>{dayName(days[at])}</b>
          <div>
            <i className="taken" />
            รับสิทธิ์ {num(taken[at])}
          </div>
          <div>
            <i className="used" />
            ใช้จริง {num(used[at])}
          </div>
        </div>
      )}
    </div>
  );
}
