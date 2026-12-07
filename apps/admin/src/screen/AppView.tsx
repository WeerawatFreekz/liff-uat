import { useEffect, useRef, useState, type PointerEvent } from 'react';
import { addDays, dash, dayName, fmtDay, lastWeekday, num, pc, sum, thaiDay, thaiHour, type AppData, type Metric } from './data';
import { Bar, Bars, Change, Detail, Steps } from './parts';
import { sourceName } from './NowView';

const METRICS: [Metric, string][] = [
  ['open', 'เปิดแอป'],
  ['view', 'เปิดดูคูปอง'],
  ['claim', 'รับสิทธิ์'],
  ['used', 'ใช้จริงที่ร้าน'],
];
const hh = (h: number) => `${String(h).padStart(2, '0')}:00`;

export function AppView({ onError }: { onError: (e: unknown) => void }) {
  const [data, setData] = useState<AppData | null>(null);
  const [err, setErr] = useState('');
  const [metric, setMetric] = useState<Metric>('open');
  const [open, setOpen] = useState<'table' | { place: string } | null>(null);

  useEffect(() => {
    let on = true;
    const load = () =>
      dash.app().then(
        (d) => {
          if (!on) return;
          setData(d);
          setErr('');
        },
        (e: Error) => {
          if (!on) return;
          setErr(e.message);
          onError(e);
        },
      );
    load();
    const t = window.setInterval(load, 10000);
    return () => {
      on = false;
      window.clearInterval(t);
    };
  }, [onError]);

  if (!data) return <main className="view v-app note">{err || 'กำลังโหลด…'}</main>;

  const at = Date.parse(data.now);
  const hour = thaiHour(at);
  const today = thaiDay(at);
  const than = lastWeekday(today);
  const days = `${dayName(today)} เทียบ ${dayName(addDays(today, -7))}`;
  const total = (m: Metric) => sum(data.series[m].today);
  // Last week up to the same time; 0 when that day was not counted in full.
  const soFar = (m: Metric) => (data.series[m].from ? 0 : data.series[m].soFar);
  const change = soFar('open') >= 1 ? Math.round((total('open') / soFar('open') - 1) * 100) : null;
  const name = METRICS.find((m) => m[0] === metric)![1];
  const series = data.series[metric];
  const canCompare = !series.from && sum(series.past) > 0;
  const claims = sum(data.places.map((p) => p.n));
  const place = open && open !== 'table' ? data.places.find((p) => p.source === open.place) : undefined;

  return (
    <main className="view v-app">
      <h1>
        {change === null
          ? `วันนี้คนเปิดแอป ${num(total('open'))} ครั้ง`
          : change === 0
            ? `วันนี้คนเปิดแอปเท่ากับ${than}`
            : `วันนี้คนเปิดแอป${change > 0 ? 'มาก' : 'น้อย'}กว่า${than} ${num(Math.abs(change))}%`}
      </h1>
      <div className="kpis">
        {METRICS.map(([m, label]) => (
          <button key={m} type="button" className="kpi" aria-pressed={m === metric} onClick={() => setMetric(m)}>
            <span>{label}</span>
            <strong>{num(total(m))}</strong>
            {soFar(m) >= 1 ? (
              <>
                <Change now={total(m)} was={soFar(m)} /> จาก{than}
              </>
            ) : (
              <span className="note">
                {data.series[m].from ? `เริ่มเทียบได้ ${dayName(data.series[m].from)}` : `${than}ถึงเวลานี้ยังไม่มี`}
              </span>
            )}
          </button>
        ))}
      </div>
      <div className="appmid">
        <section className="box">
          <div className="top">
            <h2>{name}รายชั่วโมง</h2>
            <span className="note">{canCompare ? days : dayName(today)}</span>
            <button className="act" type="button" onClick={() => setOpen('table')}>
              ดูเป็นตาราง
            </button>
          </div>
          <Chart now={series.today.slice(0, hour)} was={canCompare ? series.past : []} than={than} label={`${name}รายชั่วโมง ${canCompare ? days : dayName(today)}`} />
        </section>
        <section className="plain">
          <div className="top">
            <h2>รับสิทธิ์มาจากตรงไหน</h2>
            <span className="note">วันนี้</span>
          </div>
          <ol className="places">
            {data.places.map((p) => (
              <li key={p.source}>
                <button type="button" className="r" onClick={() => setOpen({ place: p.source })}>
                  <span className="name">{sourceName[p.source]}</span>
                  <span className="n">{pc(p.n, claims) || '<1'}%</span>
                  <Bar part={p.n / data.places[0].n} />
                </button>
              </li>
            ))}
            {!claims && <li className="note quiet">วันนี้ยังไม่มีคนรับสิทธิ์</li>}
          </ol>
          <h2 className="gap">เปิดดูแล้วไปต่อไหม</h2>
          <Steps rows={METRICS.slice(1).map(([m, label]) => [label, total(m)])} />
        </section>
      </div>
      {open === 'table' && (
        <Detail title={`${name}รายชั่วโมง`} lead={`${canCompare ? days : dayName(today)}, ชั่วโมง ${hh(hour)} ยังไม่จบ`} close={() => setOpen(null)}>
          <table>
            <thead>
              <tr>
                <th>ชั่วโมง</th>
                <th>วันนี้</th>
                {canCompare && (
                  <>
                    <th>{fmtDay(addDays(today, -7))}</th>
                    <th>ต่างกัน</th>
                  </>
                )}
              </tr>
            </thead>
            <tbody>
              {series.past.map((v, i) => (
                <tr key={i}>
                  <td>{hh(i)}</td>
                  <td>{i <= hour ? num(series.today[i]) : ''}</td>
                  {canCompare && (
                    <>
                      <td>{num(v)}</td>
                      <td>{i < hour && <Change now={series.today[i]} was={v} none="–" />}</td>
                    </>
                  )}
                </tr>
              ))}
            </tbody>
          </table>
        </Detail>
      )}
      {place && (
        <Detail
          title={sourceName[place.source]}
          lead={`รับสิทธิ์ ${num(place.n)} จาก ${num(claims)} สิทธิ์วันนี้`}
          close={() => setOpen(null)}
        >
          <h3>คูปองที่รับจากตรงนี้</h3>
          <Bars rows={place.coupons.map((c) => ({ name: c.title, n: c.n }))} />
        </Detail>
      )}
    </main>
  );
}

// was: last week, empty when it cannot be compared.
// now: the finished hours of today. The running hour is not drawn: it would look like a fall.
function Chart({ now, was, than, label }: { now: number[]; was: number[]; than: string; label: string }) {
  const box = useRef<HTMLDivElement>(null);
  const [size, setSize] = useState({ w: 0, h: 0, rem: 16 });
  const [hover, setHover] = useState<number | null>(null);
  useEffect(() => {
    const el = box.current!;
    const ro = new ResizeObserver(() =>
      setSize({
        w: el.clientWidth,
        h: el.clientHeight,
        rem: parseFloat(getComputedStyle(document.documentElement).fontSize),
      }),
    );
    ro.observe(el);
    return () => ro.disconnect();
  }, []);

  const { w, h, rem } = size;
  const raw = Math.max(4, ...now, ...was) * 1.05;
  const mag = 10 ** Math.floor(Math.log10(raw / 3));
  const step = Math.max(1, [1, 2, 2.5, 5, 10].map((x) => x * mag).find((x) => raw / x <= 4) ?? 10 * mag);
  const max = Math.ceil(raw / step) * step;
  const [L, R, T, B] = [rem * 3.2, rem * 1.2, rem * 1.6, rem * 2];
  const x = (i: number) => L + (i * (w - L - R)) / 23;
  const y = (v: number) => h - B - (v * (h - T - B)) / max;
  const path = (a: number[]) => a.map((v, i) => `${i ? 'L' : 'M'}${x(i).toFixed(1)} ${y(v).toFixed(1)}`).join('');
  const last = now.length - 1;
  const peak = now.indexOf(Math.max(...now));
  const hasPast = was.length > 0;
  // last week's label goes on its highest point away from today's
  const far = was.map((v, i) => (Math.abs(i - peak) > 3 || last < 0 ? v : -1));
  const pastPeak = far.indexOf(Math.max(...far));

  const move = (e: PointerEvent<HTMLDivElement>) => {
    const px = e.clientX - box.current!.getBoundingClientRect().left;
    setHover(Math.max(0, Math.min(23, Math.round(((px - L) * 23) / (w - L - R)))));
  };
  return (
    <div className="fig" ref={box} onPointerMove={move} onPointerLeave={() => setHover(null)}>
      {w > 0 && h > 0 && (
        <svg role="img" aria-label={label}>
          {Array.from({ length: Math.round(max / step) + 1 }, (_, i) => i * step).map((v) => (
            <g key={v}>
              <path d={`M${L} ${y(v)}H${w - R}`} stroke="var(--rule)" />
              <text x={L - rem * 0.5} y={y(v) + rem * 0.33} textAnchor="end">
                {num(v)}
              </text>
            </g>
          ))}
          {Array.from({ length: 24 }, (_, i) => i)
            .filter((i) => i % (w < 520 ? 6 : 3) === 0)
            .map((i) => (
              <text key={i} x={x(i)} y={h - rem * 0.4} textAnchor="middle">
                {hh(i)}
              </text>
            ))}
          {last > 0 && <path d={`${path(now)}L${x(last)} ${y(0)}L${x(0)} ${y(0)}Z`} fill="var(--ink)" opacity=".12" />}
          {hasPast && <path d={path(was)} fill="none" stroke="var(--past)" strokeWidth="2.5" strokeLinejoin="round" />}
          {last >= 0 && (
            <>
              <path d={path(now)} fill="none" stroke="var(--ink)" strokeWidth="4" strokeLinejoin="round" strokeLinecap="round" />
              <circle cx={x(last)} cy={y(now[last])} r="6" fill="var(--ink)" stroke="var(--bg)" strokeWidth="2" />
              <text
                className="now"
                x={x(peak) + (peak > 3 ? -0.8 : 0.8) * rem}
                y={y(now[peak]) + rem * (peak > 3 ? 0.2 : -0.5)}
                textAnchor={peak > 3 ? 'end' : 'start'}
              >
                วันนี้
              </text>
            </>
          )}
          {hasPast && (
            <text x={Math.min(w - rem * 3, Math.max(L + rem * 2, x(pastPeak)))} y={y(was[pastPeak]) - rem * 0.7} textAnchor="middle">
              {than}
            </text>
          )}
          {hover !== null && <path d={`M${x(hover)} ${T}V${h - B}`} stroke="var(--ink)" opacity=".5" />}
        </svg>
      )}
      {hover !== null && (
        <div className="tip" style={x(hover) > w / 2 ? { right: w - x(hover) + 12 } : { left: x(hover) + 12 }}>
          <b>
            {hh(hover)}–{hh(hover + 1)}
          </b>
          {hover <= last && <div>วันนี้ {num(now[hover])}</div>}
          {hasPast && (
            <div>
              {than} {num(was[hover])} {hover <= last && <Change now={now[hover]} was={was[hover]} none="" />}
            </div>
          )}
        </div>
      )}
    </div>
  );
}
