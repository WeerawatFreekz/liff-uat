// Every shop's coupons added up by category or by campaign (series in the code).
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
      : 'ไม่อยู่ในแคมเปญ'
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
  onAuthError,
}: {
  by: GroupBy;
  open: (key: string) => void; // the group's coupons
  add?: (key: string) => void; // a new coupon in the group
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
                    <div className="actions">
                      {add && g.key !== NONE && (
                        <button className="btn ghost small" aria-label={`เพิ่มคูปองใน ${g.name}`} onClick={() => add(g.key)}>
                          + เพิ่มคูปอง
                        </button>
                      )}
                      <button className="btn ghost small" onClick={() => open(g.key)}>
                        ดูคูปอง
                      </button>
                    </div>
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

/** The campaigns: each a name shared by coupons, usually of several shops. */
export function Campaigns({
  open,
  add,
  onAuthError,
}: {
  open: (key: string) => void;
  add: (key?: string) => void;
  onAuthError: (e: unknown) => boolean;
}) {
  return (
    <main className="page">
      <div className="head">
        <div>
          <h1>แคมเปญ</h1>
          <p className="muted small">แคมเปญรวมคูปองหลายใบจากร้านเดียวหรือหลายร้าน สร้างแคมเปญใหม่ได้โดยใส่ชื่อในช่อง "แคมเปญ" ของคูปอง</p>
        </div>
        <button className="btn" onClick={() => add()}>
          + สร้างคูปอง
        </button>
      </div>
      <CouponGroups by="series" open={open} add={add} onAuthError={onAuthError} />
    </main>
  );
}
