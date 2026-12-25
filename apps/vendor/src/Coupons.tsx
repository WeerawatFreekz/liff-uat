import { useCallback, useEffect, useState } from 'react';
import { ApiError, can, vendor, type Coupon, type CouponChange, type CouponList, type MyShop } from './api';
import { Chip, nf } from './Steps';
import { addDays, answersOf, dayOf, endOf, sayDay, today } from './couponText';
import { begin, takeSaid } from './couponDraft';

const STATES: Record<Coupon['state'], [string, string]> = {
  on: ['กำลังแจก', 'good'],
  soon: ['รอเริ่ม', 'warn'],
  stopped: ['หยุดแจก', 'warn'],
  held: ['SLUXPOP หยุดไว้', 'warn'],
  full: ['แจกครบแล้ว', ''],
  ended: ['หมดเขต', ''],
};

export function CouponsPage({ shop }: { shop: MyShop }) {
  const [data, setData] = useState<CouponList | null>(null);
  const [error, setError] = useState('');
  const [said, setSaid] = useState(takeSaid);
  const edit = can(shop, 'shop.coupons_edit') && shop.allBranches;

  const load = useCallback(() => vendor.coupons(shop.id).then(setData, (e: ApiError) => setError(e.message)), [shop.id]);
  useEffect(() => void load(), [load]);

  const put = (c: Coupon, words: string) => {
    setData((d) => d && { ...d, coupons: d.coupons.map((x) => (x.id === c.id ? c : x)) });
    setSaid(words);
    scrollTo(0, 0);
  };
  const ready = !!data?.branches.length;

  return (
    <>
      <div className="head-row">
        <h1>คูปองของร้าน</h1>
        {edit && (
          <button
            className="btn"
            disabled={!ready}
            onClick={() => {
              begin(shop.id);
              location.hash = '#/coupons/new';
            }}
          >
            + สร้างคูปอง
          </button>
        )}
      </div>
      {error && (
        <p className="alert bad" role="alert">
          {error}
        </p>
      )}
      <p className={said ? 'alert good' : ''} role="status">
        {said}
      </p>
      {!data && !error && <p className="muted">กำลังโหลด…</p>}
      {data?.full && <p className="alert warn">ช่วงใช้ฟรีหรือสิทธิ์ในแพ็กหมดแล้ว ลูกค้ายังกดรับคูปองใหม่ไม่ได้ เลือกแพ็กได้ที่ “แพ็กและบิล”</p>}
      {data && edit && !ready && (
        <p className="alert warn">
          ต้องมีสาขาที่เปิดอยู่อย่างน้อย 1 สาขา จึงจะแจกคูปองได้ <a href="#/branches">ไปหน้าสาขา</a>
        </p>
      )}
      {data && data.coupons.length === 0 && <p className="card muted">{edit ? 'ยังไม่มีคูปอง ใบแรกตอบแค่ 5 ข้อ' : 'ร้านยังไม่มีคูปอง'}</p>}
      {data && (
        <ul className="list coupons">
          {data.coupons.map((c) => (
            <CouponCard key={c.id} shop={shop} c={c} edit={edit} ready={ready} many={data.branches.length > 1} onDone={put} />
          ))}
        </ul>
      )}
    </>
  );
}

function CouponCard({
  shop,
  c,
  edit,
  ready,
  many,
  onDone,
}: {
  shop: MyShop;
  c: Coupon;
  edit: boolean;
  ready: boolean;
  many: boolean;
  onDone: (c: Coupon, said: string) => void;
}) {
  const [menu, setMenu] = useState(false);
  const [mode, setMode] = useState<'' | 'seats' | 'until' | 'stop'>('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const live = c.state !== 'ended';
  const [word, tone] = STATES[c.state];
  const until = dayOf(c.closesAt);

  const run = async (change: CouponChange, say: (c: Coupon) => string) => {
    setBusy(true);
    setError('');
    try {
      const after = await vendor.changeCoupon(shop.id, c.id, change);
      setMode('');
      onDone(after, say(after));
    } catch (e) {
      setError((e as ApiError).message);
    } finally {
      setBusy(false);
    }
  };
  const go = (as: 'edit' | 'copy') => {
    begin(shop.id, c, as);
    location.hash = '#/coupons/new';
  };

  return (
    <li className="card stack">
      <div className="coupon-head">
        {c.imageUrl ? <img src={c.imageUrl} alt="" loading="lazy" /> : <span className="none" aria-hidden="true" />}
        <div>
          <h2>{c.title}</h2>
          <span className={`tag ${tone}`}>{word}</span>
        </div>
      </div>
      <div>
        <progress max={c.capacity} value={Math.min(c.granted, c.capacity)} aria-label="สิทธิ์ที่แจกไปแล้ว" />
        <p className="muted">
          รับแล้ว {nf(c.granted)} จาก {nf(c.capacity)} สิทธิ์, ใช้แล้ว {nf(c.redeemed)}
          <br />
          {c.state === 'soon' ? `เริ่ม ${sayDay(dayOf(c.opensAt))} ` : ''}ถึง {sayDay(until)}
          {many && (
            <>
              <br />
              {c.everyBranch || !c.branchNames.length ? 'ใช้ได้ทุกสาขา' : `ใช้ได้ที่ ${c.branchNames.join(', ')}`}
            </>
          )}
        </p>
      </div>
      {edit && (
        <div className="acts">
          {live && (
            <button
              className="btn ghost"
              aria-expanded={menu}
              onClick={() => {
                setMenu(!menu);
                setMode('');
              }}
            >
              {menu ? 'ปิด' : 'จัดการ'}
            </button>
          )}
          {answersOf(c.answers) && (
            <button className="btn ghost" disabled={!ready} onClick={() => go('copy')}>
              ใช้เป็นต้นแบบ
            </button>
          )}
        </div>
      )}
      {menu && live && (
        <div className="acts">
          {!c.seatsFixed && (
            <button className="btn ghost" aria-expanded={mode === 'seats'} onClick={() => setMode(mode === 'seats' ? '' : 'seats')}>
              เพิ่มสิทธิ์
            </button>
          )}
          <button className="btn ghost" aria-expanded={mode === 'until'} onClick={() => setMode(mode === 'until' ? '' : 'until')}>
            ขยายวัน
          </button>
          <button className="btn ghost" disabled={!ready} onClick={() => go('edit')}>
            แก้ไข
          </button>
          {c.state === 'stopped' ? (
            <button className="btn ghost" disabled={busy} onClick={() => void run({ stopped: false }, () => 'กลับมาแจกต่อแล้ว')}>
              แจกต่อ
            </button>
          ) : (
            c.state !== 'held' && (
              <button className="btn ghost" aria-expanded={mode === 'stop'} onClick={() => setMode(mode === 'stop' ? '' : 'stop')}>
                หยุดแจก
              </button>
            )
          )}
        </div>
      )}
      {error && (
        <p className="alert bad" role="alert">
          {error}
        </p>
      )}
      {mode === 'seats' && (
        <div className="ask">
          <h3>เพิ่มอีกกี่สิทธิ์</h3>
          <div className="row">
            {[20, 50, 100].map((n) => (
              <Chip key={n} pick={() => busy || void run({ addSeats: n }, (x) => `เพิ่มเป็น ${nf(x.capacity)} สิทธิ์แล้ว`)}>
                +{n}
              </Chip>
            ))}
          </div>
        </div>
      )}
      {mode === 'until' && (
        <div className="ask">
          <h3>แจกต่ออีกกี่วัน</h3>
          <div className="row">
            {[7, 14, 30].map((n) => (
              <Chip
                key={n}
                pick={() =>
                  busy ||
                  void run(
                    { closesAt: endOf(addDays(until < today() ? today() : until, n)) },
                    (x) => `แจกต่อถึง ${sayDay(dayOf(x.closesAt))} แล้ว`,
                  )
                }
              >
                +{n} วัน
              </Chip>
            ))}
          </div>
        </div>
      )}
      {mode === 'stop' && (
        <div className="ask">
          <p>คนใหม่จะกดรับไม่ได้ คนที่รับไปแล้วยังใช้ได้ตามเดิม แจกต่อเมื่อไรก็ได้</p>
          <button className="btn" disabled={busy} onClick={() => void run({ stopped: true }, () => 'หยุดแจกแล้ว คนที่รับไปแล้วยังใช้ได้ตามเดิม')}>
            หยุดแจก
          </button>
        </div>
      )}
    </li>
  );
}
