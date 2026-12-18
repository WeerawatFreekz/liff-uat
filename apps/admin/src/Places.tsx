// Where customers live and where coupons are used, by province, and choosing
// the provinces a coupon works in.
import { useEffect, useState } from 'react';
import { api, type CustomerProvinces, type ProvinceDetail, type Region, type ShopCoupon } from './api';
import { CategorySelect, SeriesSelect, inGroup, useAllCoupons } from './CouponGroups';
import { downloadCSV } from './Codes';
import { PlaceReport } from './Branches';

const num = (n: number) => n.toLocaleString('th-TH');

export function useRegions(): Region[] {
  const [regions, setRegions] = useState<Region[]>([]);
  useEffect(() => {
    let on = true;
    api.regions().then(
      (r) => on && setRegions(r),
      () => {}, // the choices stay empty; everything else on the page works
    );
    return () => {
      on = false;
    };
  }, []);
  return regions;
}

// The districts of a province; null = none chosen, or still loading.
export function useProvince(province: string): ProvinceDetail | null {
  const [detail, setDetail] = useState<ProvinceDetail | null>(null);
  useEffect(() => {
    let on = true;
    if (province)
      api.provinceDetail(province).then(
        (d) => on && setDetail(d),
        () => {}, // only what is chosen already shows
      );
    return () => {
      on = false;
    };
  }, [province]);
  return detail?.province === province ? detail : null;
}

export function DistrictField({
  of,
  value,
  onChange,
  optional,
}: {
  of: ProvinceDetail | null;
  value: string;
  onChange: (d: string) => void;
  optional?: boolean;
}) {
  return (
    <label className="field">
      {of?.unit ?? 'เขตหรืออำเภอ'}
      <select value={value} onChange={(e) => onChange(e.target.value)} disabled={!of}>
        <option value="">{optional ? 'ยังไม่ระบุ' : `เลือก${of?.unit ?? 'เขตหรืออำเภอ'}`}</option>
        {!of && value && <option>{value}</option>}
        {of?.districts.map((d) => (
          <option key={d.name}>{d.name}</option>
        ))}
      </select>
    </label>
  );
}

export const ProvinceOptions = ({ regions, without = [] }: { regions: Region[]; without?: string[] }) =>
  regions.map((r) => (
    <optgroup key={r.name} label={r.name}>
      {r.provinces
        .filter((p) => !without.includes(p))
        .map((p) => (
          <option key={p}>{p}</option>
        ))}
    </optgroup>
  ));

export function ProvincesField({ value, onChange }: { value: string[]; onChange: (p: string[]) => void }) {
  const regions = useRegions();
  return (
    <div className="field">
      <label htmlFor="provinces">
        จังหวัดที่ใช้ได้ <span className="hint">ไม่เลือก = ใช้ได้ทั่วประเทศ ลูกค้าเห็นจังหวัดเหล่านี้ในหน้าคูปอง</span>
      </label>
      <select id="provinces" value="" onChange={(e) => e.target.value && onChange([...value, e.target.value])}>
        <option value="">{value.length ? 'เพิ่มจังหวัด' : 'ทั่วประเทศ (เลือกเพื่อจำกัดจังหวัด)'}</option>
        <ProvinceOptions regions={regions} without={value} />
      </select>
      {value.length > 0 && (
        <div className="chips">
          {value.map((p) => (
            <button type="button" key={p} aria-label={`เอา ${p} ออก`} onClick={() => onChange(value.filter((x) => x !== p))}>
              {p} <span aria-hidden>×</span>
            </button>
          ))}
        </div>
      )}
    </div>
  );
}

const sumBy = (list: ShopCoupon[], key: 'takenBy' | 'usedIn') => {
  const m = new Map<string, number>();
  for (const c of list) for (const [p, n] of Object.entries(c[key])) m.set(p, (m.get(p) ?? 0) + n);
  return m;
};

export function Places({ onAuthError }: { onAuthError: (e: unknown) => boolean }) {
  const regions = useRegions();
  const { data, err } = useAllCoupons(onAuthError);
  const [people, setPeople] = useState<CustomerProvinces | null>(null);
  const [failed, setFailed] = useState('');
  const [category, setCategory] = useState('');
  const [series, setSeries] = useState('');

  useEffect(() => {
    let on = true;
    api.customerProvinces().then(
      (d) => on && setPeople(d),
      (e: Error) => on && !onAuthError(e) && setFailed(e.message),
    );
    return () => {
      on = false;
    };
  }, [onAuthError]);

  if (err || failed) return <p className="err">{err || failed}</p>;
  if (!data || !people) return <p className="muted">กำลังโหลด…</p>;

  const list = data.coupons.filter((c) => inGroup(c, 'category', category) && inGroup(c, 'series', series));
  const takenBy = sumBy(list, 'takenBy');
  const usedIn = sumBy(list, 'usedIn');
  const living = new Map(people.provinces.map((p) => [p.province, p]));
  const region = new Map(regions.flatMap((r) => r.provinces.map((p) => [p, r.name])));
  const rows = [...new Set([...living.keys(), ...takenBy.keys(), ...usedIn.keys()])]
    .map((p) => ({
      province: p,
      region: region.get(p) ?? '',
      people: living.get(p)?.people ?? 0,
      agreed: living.get(p)?.agreed ?? 0,
      taken: takenBy.get(p) ?? 0,
      used: usedIn.get(p) ?? 0,
    }))
    .sort((a, b) => b.people - a.people || b.used - a.used || a.province.localeCompare(b.province, 'th'));
  const told = people.provinces.reduce((a, p) => a + p.people, 0);
  const used = list.reduce((a, c) => a + c.used, 0);
  const placed = [...usedIn.values()].reduce((a, n) => a + n, 0);

  return (
    <>
      <div className="stats">
        <div className="stat">
          <p className="muted small">ลูกค้าที่บอกจังหวัดแล้ว</p>
          <p className="v">{num(told)}</p>
          <p className="muted small">จาก {num(people.customers)} คน</p>
        </div>
        <div className="stat">
          <p className="muted small">ยินยอมรับข่าวทาง LINE</p>
          <p className="v">{num(people.agreed)}</p>
          <p className="muted small">ส่งข่าวตามสถานที่ได้เฉพาะกลุ่มนี้</p>
        </div>
        <div className="stat">
          <p className="muted small">คูปองที่รู้จังหวัดที่ใช้</p>
          <p className="v">{num(placed)}</p>
          <p className="muted small">จาก {num(used)} ใบที่ใช้แล้ว</p>
        </div>
      </div>
      <PlaceReport onAuthError={onAuthError} />
      <section className="stack-lg">
        <div className="head">
          <div>
            <h2>แยกตามจังหวัด</h2>
            <p className="muted small">ตัวกรองมีผลกับจำนวนคูปองเท่านั้น จำนวนลูกค้านับทุกคนที่ยืนยันเบอร์แล้ว</p>
          </div>
          <button
            className="btn"
            disabled={!rows.length}
            onClick={() =>
              downloadCSV(`provinces-${new Date().toLocaleDateString('sv-SE')}.csv`, [
                ['จังหวัด', 'ภาค', 'ลูกค้าที่อยู่จังหวัดนี้', 'ยินยอมรับข่าวทาง LINE', 'คูปองที่คนจังหวัดนี้รับ', 'คูปองที่ใช้ในจังหวัดนี้'],
                ...rows.map((r) => [r.province, r.region, r.people, r.agreed, r.taken, r.used]),
              ])
            }
          >
            ดาวน์โหลด CSV
          </button>
        </div>
        <div className="row filters">
          <CategorySelect list={data.coupons} value={category} onChange={setCategory} />
          <SeriesSelect list={data.coupons} value={series} onChange={setSeries} />
        </div>
        <div className="card table-card">
          {rows.length > 0 ? (
            <table>
              <thead>
                <tr>
                  <th>จังหวัด</th>
                  <th className="right">ลูกค้าที่อยู่ (คน)</th>
                  <th className="right">ยินยอมรับข่าว (คน)</th>
                  <th className="right">คูปองที่คนจังหวัดนี้รับ</th>
                  <th className="right">คูปองที่ใช้ในจังหวัดนี้</th>
                </tr>
              </thead>
              <tbody>
                {rows.map((r) => (
                  <tr key={r.province}>
                    <td>
                      <strong>{r.province}</strong>
                      <p className="muted small">{r.region}</p>
                    </td>
                    <td className="num right">{num(r.people)}</td>
                    <td className="num right">{num(r.agreed)}</td>
                    <td className="num right">{num(r.taken)}</td>
                    <td className="num right">{num(r.used)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          ) : (
            <p className="muted none">ยังไม่มีข้อมูลจังหวัด จะเริ่มมีเมื่อลูกค้าบอกจังหวัดหลังรับสิทธิ์หรือที่ปุ่มตั้งค่า และเมื่อมีการใช้คูปองที่ระบุจังหวัด</p>
          )}
        </div>
      </section>
    </>
  );
}
