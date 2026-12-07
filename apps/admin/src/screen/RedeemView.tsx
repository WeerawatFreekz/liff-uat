import { useEffect, useMemo, useState } from 'react';
import { categories } from '../api';
import {
  addDays,
  dash,
  dayList,
  fmtDay,
  num,
  pc,
  period,
  sum,
  within,
  type Period,
  type PeriodKind,
  type Ranked,
  type Redeemed,
} from './data';
import { Bar, Bars, Change, DayBars, Detail, Pic } from './parts';

const KINDS: [PeriodKind, string][] = [
  ['day', 'วัน'],
  ['week', 'สัปดาห์'],
  ['month', 'เดือน'],
  ['own', 'เลือกช่วงวัน'],
];
const MAX_BACK = { day: 364, week: 51, month: 11, own: 0 };
const catName = (k: string) => (k ? (categories.find((c) => c[0] === k)?.[1] ?? k) : 'ไม่ระบุหมวด');

export function RedeemView({ today, onError }: { today: string; onError: (e: unknown) => void }) {
  const [kind, setKind] = useState<PeriodKind>('week');
  const [back, setBack] = useState(0);
  const [own, setOwn] = useState<[string, string]>([addDays(today, -13), today]);
  const [cat, setCat] = useState('');
  const [byRate, setByRate] = useState(false);
  const [got, setGot] = useState<{ key: string; data: Redeemed } | null>(null);
  const [err, setErr] = useState('');
  const [open, setOpen] = useState<string | null>(null);

  const p = useMemo(() => period(kind, back, own, today), [kind, back, own, today]);
  const key = `${p.from}${p.to}${p.pfrom}${p.pto}`;

  useEffect(() => {
    let on = true;
    const load = () =>
      dash.redeemed(p).then(
        (data) => {
          if (!on) return;
          setGot({ key, data });
          setErr('');
        },
        (e: Error) => {
          if (!on) return;
          setErr(e.message);
          onError(e);
        },
      );
    load();
    const t = window.setInterval(load, 60000);
    return () => {
      on = false;
      window.clearInterval(t);
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps -- key stands for p
  }, [key, onError]);

  const data = got?.key === key ? got.data : null; // never figures of another period under this one's name
  return (
    <main className="view v-redeem">
      <div className="ctl">
        <div className="seg" role="group" aria-label="ช่วงเวลา">
          {KINDS.map(([k, label]) => (
            <button
              key={k}
              type="button"
              aria-pressed={kind === k}
              onClick={() => {
                if (k === 'own' && kind !== 'own') setOwn([p.from, p.to]);
                setKind(k);
                setBack(0);
              }}
            >
              {label}
            </button>
          ))}
        </div>
        {kind === 'own' ? (
          <div className="dates">
            {([0, 1] as const).map((i) => (
              <input
                key={i}
                type="date"
                aria-label={i ? 'ถึงวันที่' : 'ตั้งแต่วันที่'}
                value={own[i]}
                min={addDays(today, -364)}
                max={today}
                onChange={(e) => {
                  const v = e.target.value;
                  if (!v || v < addDays(today, -364) || v > today) return;
                  const next: [string, string] = i ? [own[0], v] : [v, own[1]];
                  setOwn(next[0] <= next[1] ? next : [v, v]);
                }}
              />
            ))}
          </div>
        ) : (
          <div className="dates">
            <button className="act" type="button" aria-label="ช่วงก่อนหน้า" disabled={back >= MAX_BACK[kind]} onClick={() => setBack(back + 1)}>
              ‹
            </button>
            <strong>{p.name}</strong>
            <button className="act" type="button" aria-label="ช่วงถัดไป" disabled={back === 0} onClick={() => setBack(back - 1)}>
              ›
            </button>
          </div>
        )}
        <select aria-label="หมวด" value={cat} onChange={(e) => setCat(e.target.value)}>
          <option value="">ทุกหมวด</option>
          {categories.slice(1).map(([k, label]) => (
            <option key={k} value={k}>
              {label}
            </option>
          ))}
        </select>
        <select aria-label="เรียงตาม" value={byRate ? 'rate' : 'used'} onChange={(e) => setByRate(e.target.value === 'rate')}>
          <option value="used">เรียงตามจำนวนที่ใช้จริง</option>
          <option value="rate">เรียงตาม % ที่ใช้จากที่รับ</option>
        </select>
      </div>
      {data ? (
        <Ranking data={data} p={p} today={today} cat={cat} byRate={byRate} open={setOpen} />
      ) : (
        <p className="note">{err || 'กำลังโหลด…'}</p>
      )}
      {data && open && <RankDetail c={data.coupons.find((c) => c.id === open)} p={p} today={today} close={() => setOpen(null)} />}
    </main>
  );
}

// Coupons taken in an earlier period can be used in this one, so more can be
// used than taken: the share stops at 100%.
const rate = (used: number, got: number) => (got ? Math.min(100, pc(used, got)) : 100);

function Ranking({
  data,
  p,
  today,
  cat,
  byRate,
  open,
}: {
  data: Redeemed;
  p: Period;
  today: string;
  cat: string;
  byRate: boolean;
  open: (id: string) => void;
}) {
  const pool = data.coupons.filter((c) => !cat || c.category === cat);
  const list = pool.map((c) => ({ c, got: within(c.days, p.from, p.to, 0), used: within(c.days, p.from, p.to, 1) }));
  const value = (x: (typeof list)[number]) => (byRate ? rate(x.used, x.got) : x.used);
  const ranked = list.filter((x) => x.used).sort((a, b) => value(b) - value(a) || b.used - a.used);
  const best = ranked[0];
  const max = best ? value(best) : 1;
  const used = sum(list.map((x) => x.used));
  const got = sum(list.map((x) => x.got));

  const one = p.from === p.to;
  const from = one ? addDays(p.to, -6) : p.from;
  const days = dayList(from, p.to).map((day) => ({ day, n: sum(pool.map((c) => c.days[day]?.[1] ?? 0)) }));
  const top = days.reduce((a, b) => (b.n > a.n ? b : a));
  const cats = new Map<string, number>();
  ranked.forEach((x) => cats.set(x.c.category, (cats.get(x.c.category) ?? 0) + x.used));

  return (
    <div className="split">
      <section className="box">
        <h1 className="one">
          {!best
            ? 'ไม่มีการใช้สิทธิ์ในช่วงนี้'
            : byRate
              ? `${best.c.shop} ใช้จริง ${rate(best.used, best.got)}% ของที่รับ`
              : `${best.c.shop} ใช้สิทธิ์มากสุด ${num(best.used)} ครั้ง`}
        </h1>
        <p className="note">
          {p.name} เทียบกับ {p.than}
          {p.to === today && ' ถึงเวลาเดียวกัน'}
        </p>
        <ol className="rank">
          {ranked.map((x, i) => (
            <li key={x.c.id}>
              <button type="button" className="r" onClick={() => open(x.c.id)}>
                <span className="pos">{i + 1}</span>
                <Pic src={x.c.imageUrl} />
                <span>
                  <span className="name one">{x.c.title}</span>
                  <span className="note one">
                    {x.c.shop}
                    {x.c.ended && ' (จบแล้ว)'}
                  </span>
                  <Bar part={value(x) / max} />
                </span>
                <span className="n">
                  {byRate ? `${rate(x.used, x.got)}%` : num(x.used)}
                  <small>{byRate ? `ใช้ ${num(x.used)}` : `${rate(x.used, x.got)}% ของที่รับ`}</small>
                  <small>
                    <Change now={x.used} was={x.c.old} />
                  </small>
                </span>
              </button>
            </li>
          ))}
          {!best && <li className="empty">ลองเลือกช่วงเวลาหรือหมวดอื่น</li>}
        </ol>
      </section>
      <section className="side">
        <div className="tot">
          <span>
            <strong>{num(used)}</strong>ใช้จริงรวม
          </span>
          <span>
            <strong>{used || got ? `${rate(used, got)}%` : '–'}</strong>ของที่รับไป
          </span>
          <span>
            <strong>
              <Change now={used} was={sum(pool.map((c) => c.old))} none="–" />
            </strong>
            จากช่วงก่อน
          </span>
        </div>
        <h2>{one ? 'ใช้จริงต่อวัน ย้อนหลัง 7 วัน' : 'ใช้จริงต่อวัน'}</h2>
        <DayBars days={days} />
        <div className="ends">
          <span>{fmtDay(from)}</span>
          {top.n > 0 && (
            <span>
              สูงสุด {num(top.n)} ({fmtDay(top.day)})
            </span>
          )}
          <span>{p.to === today ? 'วันนี้' : fmtDay(p.to)}</span>
        </div>
        {cats.size > 0 && (
          <>
            <h2>แยกตามหมวด</h2>
            <div className="cats">
              <Bars
                rows={[...cats]
                  .sort((a, b) => b[1] - a[1])
                  .slice(0, 6)
                  .map(([k, n]) => ({ name: catName(k), n }))}
              />
            </div>
          </>
        )}
      </section>
    </div>
  );
}

function RankDetail({ c, p, today, close }: { c: Ranked | undefined; p: Period; today: string; close: () => void }) {
  if (!c) return null;
  const week = addDays(p.to, -6);
  const from = p.from < week ? p.from : week;
  return (
    <Detail title={c.title} lead={`${c.shop}, ${p.name}`} close={close}>
      <h3>รับแล้วมาใช้ไหม</h3>
      <Bars
        rows={[
          { name: 'รับสิทธิ์', n: within(c.days, p.from, p.to, 0) },
          { name: 'ใช้จริงที่ร้าน', n: within(c.days, p.from, p.to, 1) },
        ]}
      />
      <h3>ใช้จริงต่อวัน</h3>
      <DayBars days={dayList(from, p.to).map((day) => ({ day, n: c.days[day]?.[1] ?? 0 }))} />
      <div className="ends">
        <span>{fmtDay(from)}</span>
        <span>{p.to === today ? 'วันนี้' : fmtDay(p.to)}</span>
      </div>
      {c.ended && <p className="tell">แคมเปญนี้จบแล้ว</p>}
    </Detail>
  );
}

