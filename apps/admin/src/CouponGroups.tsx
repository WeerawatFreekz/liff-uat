// Every shop's coupons added up by category or by promotion (series).
import { useEffect, useState } from 'react';
import { api, categories, type ShopCoupon } from './api';

export type GroupBy = 'category' | 'series';
export const NONE = '-'; // coupons without one

const num = (n: number) => n.toLocaleString('th-TH');
const keyOf = (c: ShopCoupon, by: GroupBy) => c[by] || NONE;
const nameOf = (by: GroupBy, key: string) =>
  key === NONE
    ? by === 'category'
      ? 'ไม่ระบุหมวด'
      : 'ไม่อยู่ในชุดแคมเปญ'
    : by === 'category'
      ? (categories.find(([id]) => id === key)?.[1] ?? key)
      : key;
export const inGroup = (c: ShopCoupon, by: GroupBy, key: string) => !key || keyOf(c, by) === key;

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
function groups(list: ShopCoupon[], by: GroupBy) {
  const m = new Map<string, ShopCoupon[]>();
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
  <select aria-label={by === 'category' ? 'หมวดหมู่' : 'ชุดแคมเปญ'} value={value} onChange={(e) => onChange(e.target.value)}>
    <option value="">{all}</option>
    {groups(list, by).map((g) => (
      <option key={g.key} value={g.key}>
        {g.name}
      </option>
    ))}
  </select>
);
export const CategorySelect = (p: Pick) => <GroupSelect {...p} by="category" all="ทุกหมวด" />;
export const SeriesSelect = (p: Pick) => <GroupSelect {...p} by="series" all="ทุกชุดแคมเปญ" />;

export function CouponGroups({
  by,
  open,
  onAuthError,
}: {
  by: GroupBy;
  open: (key: string) => void; // the group's coupons
  onAuthError: (e: unknown) => boolean;
}) {
  const { data, err } = useAllCoupons(onAuthError);
  if (err) return <p className="err">{err}</p>;
  if (!data) return <p className="muted">กำลังโหลด…</p>;
  const rows = groups(data.coupons, by).map((g) => {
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
      <div>
        <h2>{by === 'category' ? 'แยกตามหมวดหมู่' : 'แยกตามชุดแคมเปญ'}</h2>
        <p className="muted small">
          {by === 'category'
            ? 'รวมคูปองทุกร้าน ตั้งหมวดของคูปองได้ที่เมนูแคมเปญ ปุ่มแก้ไข'
            : 'ชุดแคมเปญคือคูปองหลายร้านที่อยู่ในโปรโมชั่นเดียวกัน ตั้งชื่อชุดได้ที่เมนูแคมเปญ ปุ่มแก้ไข'}
        </p>
      </div>
      <div className="card table-card">
        {rows.length > 0 ? (
          <table>
            <thead>
              <tr>
                <th>{by === 'category' ? 'หมวดหมู่' : 'ชุดแคมเปญ'}</th>
                <th className="right">คูปอง</th>
                <th className="right">รับ / ทั้งหมด</th>
                <th className="right">ใช้แล้ว</th>
                <th className="right">รอมาใช้</th>
                <th className="right">หมดใน {data.soonDays} วัน</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {rows.map((g) => (
                <tr key={g.key}>
                  <td className="wide">
                    <strong>{g.name}</strong>
                    <p className="muted small">{num(g.shops)} ร้าน</p>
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
                    <button className="btn ghost small" onClick={() => open(g.key)}>
                      ดูคูปอง
                    </button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        ) : (
          <p className="muted none">ยังไม่มีคูปอง</p>
        )}
      </div>
    </section>
  );
}
