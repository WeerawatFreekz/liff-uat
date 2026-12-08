// Every coupon of every shop in one table, and below it what customers look
// for that no shop has.
import { useState } from 'react';
import { categories, type Phase, type ShopCoupon } from './api';
import { CategorySelect, inGroup, SeriesSelect, useAllCoupons, type GroupBy } from './CouponGroups';
import { ProvinceOptions, useRegions } from './Places';
import { downloadCSV, plain } from './Codes';
import { phaseLabel } from './ShopCoupons';
import { Wanted } from './Wanted';

const num = (n: number) => n.toLocaleString('th-TH');
const share = (c: ShopCoupon) => (c.taken ? Math.round((c.used * 100) / c.taken) : 0);
const day = (iso: string) => new Intl.DateTimeFormat('th-TH', { dateStyle: 'medium' }).format(new Date(iso));
const isoDay = (iso: string) => new Date(iso).toLocaleDateString('sv-SE');
const category = (id: string) => (id ? (categories.find(([c]) => c === id)?.[1] ?? id) : '');

const PHASES: Phase[] = ['open', 'upcoming', 'full', 'closed', 'draft'];
const SORTS = {
  taken: ['รับมากสุด', (a: ShopCoupon, b: ShopCoupon) => b.taken - a.taken],
  used: ['ใช้มากสุด', (a: ShopCoupon, b: ShopCoupon) => b.used - a.used],
  low: ['% ใช้น้อยสุด', (a: ShopCoupon, b: ShopCoupon) => Number(!a.taken) - Number(!b.taken) || share(a) - share(b)],
  soon: ['ใกล้หมดอายุมากสุด', (a: ShopCoupon, b: ShopCoupon) => b.soon - a.soon],
  newest: ['เปิดล่าสุด', (a: ShopCoupon, b: ShopCoupon) => b.opensAt.localeCompare(a.opensAt)],
} as const;
type Sort = keyof typeof SORTS;

export function AllCoupons({
  group,
  open,
  onAuthError,
}: {
  group?: { by: GroupBy; key: string }; // show only this category or promotion at first
  open: (c: ShopCoupon) => void;
  onAuthError: (e: unknown) => boolean;
}) {
  const { data, err } = useAllCoupons(onAuthError);
  const regions = useRegions();
  const [inCategory, setCategory] = useState(group?.by === 'category' ? group.key : '');
  const [series, setSeries] = useState(group?.by === 'series' ? group.key : '');
  const [province, setProvince] = useState('');
  const [text, setText] = useState('');
  const [phase, setPhase] = useState<Phase | ''>('');
  const [sort, setSort] = useState<Sort>('taken');

  const q = text.trim().toLowerCase();
  const list = (data?.coupons ?? [])
    .filter((c) => inGroup(c, 'category', inCategory) && inGroup(c, 'series', series))
    .filter((c) => !province || !c.provinces.length || c.provinces.includes(province))
    .filter((c) => (!phase || c.phase === phase) && (!q || `${c.title} ${c.shop}`.toLowerCase().includes(q)))
    .sort(SORTS[sort][1]);
  const soon = data?.soonDays ?? 3;
  const total = (k: 'taken' | 'used' | 'waiting' | 'soon' | 'lapsed') => num(list.reduce((a, c) => a + c[k], 0));

  const download = () =>
    downloadCSV(`coupons-${new Date().toLocaleDateString('sv-SE')}.csv`, [
      [
        'คูปอง',
        'ร้าน',
        'หมวด',
        'ชุดแคมเปญ',
        'จังหวัดที่ใช้ได้',
        'สถานะ',
        'เปิด',
        'ปิด',
        'สิทธิ์ทั้งหมด',
        'รับแล้ว',
        'ใช้แล้ว',
        '% ใช้จากที่รับ',
        'รอมาใช้',
        `หมดอายุใน ${soon} วัน`,
        'หมดอายุไม่ได้ใช้',
        'คำที่เพิ่มเอง',
        'คำที่พามา 30 วัน',
      ],
      ...list.map((c) => [
        plain(c.title),
        plain(c.shop),
        category(c.category),
        plain(c.series),
        c.provinces.join(', ') || 'ทั่วประเทศ',
        phaseLabel[c.phase],
        isoDay(c.opensAt),
        isoDay(c.closesAt),
        c.capacity,
        c.taken,
        c.used,
        c.taken ? share(c) : '',
        c.waiting,
        c.soon,
        c.lapsed,
        plain(c.tags.join(', ')),
        plain(c.words.map((w) => `${w.word} (${w.opened})`).join(', ')),
      ]),
    ]);

  return (
    <>
      <section className="stack-lg">
        <div className="head">
          <div>
            <h2>คูปองทุกร้าน</h2>
            <p className="muted small">รวมฉบับร่างและที่ปิดแล้ว ร้านละไม่เกิน 200 ใบ ยอดนับตั้งแต่เปิดคูปอง</p>
          </div>
          <button className="btn" onClick={download} disabled={!list.length}>
            ดาวน์โหลด CSV
          </button>
        </div>
        <div className="row filters">
          <input aria-label="ค้นหาคูปองหรือร้าน" placeholder="ชื่อคูปองหรือร้าน" value={text} onChange={(e) => setText(e.target.value)} />
          <CategorySelect list={data?.coupons ?? []} value={inCategory} onChange={setCategory} />
          <SeriesSelect list={data?.coupons ?? []} value={series} onChange={setSeries} />
          <select aria-label="ใช้ได้ในจังหวัด" value={province} onChange={(e) => setProvince(e.target.value)}>
            <option value="">จังหวัดไหนก็ได้</option>
            <ProvinceOptions regions={regions} />
          </select>
          <select aria-label="สถานะ" value={phase} onChange={(e) => setPhase(e.target.value as Phase | '')}>
            <option value="">ทุกสถานะ</option>
            {PHASES.map((p) => (
              <option key={p} value={p}>
                {phaseLabel[p]}
              </option>
            ))}
          </select>
          <select aria-label="เรียงตาม" value={sort} onChange={(e) => setSort(e.target.value as Sort)}>
            {(Object.keys(SORTS) as Sort[]).map((k) => (
              <option key={k} value={k}>
                {SORTS[k][0]}
              </option>
            ))}
          </select>
        </div>
        {err && <p className="err">{err}</p>}
        {!data && !err && <p className="muted">กำลังโหลด…</p>}
        {data && (
          <div className="card table-card tall">
            <table>
              <thead>
                <tr>
                  <th>คูปอง</th>
                  <th className="right">รับ / ทั้งหมด</th>
                  <th className="right">ใช้แล้ว</th>
                  <th className="right">รอมาใช้</th>
                  <th className="right">หมดใน {soon} วัน</th>
                  <th className="right">หมดอายุไม่ได้ใช้</th>
                  <th>คำที่พามา (30 วัน)</th>
                  <th />
                </tr>
              </thead>
              <tbody>
                {list.length > 0 && (
                  <tr className="sum">
                    <td>รวม {num(list.length)} คูปอง</td>
                    <td className="num right">{total('taken')}</td>
                    <td className="num right">{total('used')}</td>
                    <td className="num right">{total('waiting')}</td>
                    <td className="num right">{total('soon')}</td>
                    <td className="num right">{total('lapsed')}</td>
                    <td />
                    <td />
                  </tr>
                )}
                {list.map((c) => (
                  <tr key={c.id}>
                    <td className="wide">
                      <strong>{c.title}</strong>
                      <p className="muted small">{c.shop}</p>
                      <p className="muted small">
                        {[category(c.category), c.series, c.provinces.join(', ') || 'ทั่วประเทศ'].filter(Boolean).join(' · ')}
                      </p>
                      <p className="muted small">
                        <span className={`pill ${c.phase}`}>{phaseLabel[c.phase]}</span> {day(c.opensAt)} – {day(c.closesAt)}
                      </p>
                    </td>
                    <td className="num right">
                      {num(c.taken)} / {num(c.capacity)}
                    </td>
                    <td className="num right">
                      {num(c.used)} {c.taken > 0 && <span className="muted small">({share(c)}%)</span>}
                    </td>
                    <td className="num right">{num(c.waiting)}</td>
                    <td className="num right">{num(c.soon)}</td>
                    <td className="num right">{num(c.lapsed)}</td>
                    <td className="small">{c.words.map((w) => w.word).join(', ') || '–'}</td>
                    <td className="right">
                      <button className="btn ghost small" onClick={() => open(c)}>
                        ดูคำค้น
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
            {!list.length && <p className="muted none">ไม่มีคูปองที่ตรงกับตัวกรอง</p>}
          </div>
        )}
      </section>
      <Wanted onAuthError={onAuthError} />
    </>
  );
}
