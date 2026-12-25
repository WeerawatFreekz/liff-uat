import { useEffect, useState } from 'react';
import { ApiError, can, vendor, type Mall, type MyShop, type OwnBranch, type ShopRole } from './api';
import { HOURS, HoursAsk, StepPage, Tile, hoursOk, hoursText } from './Steps';
import { InviteForm } from './Team';
import { begin } from './couponDraft';

// Opening a branch in three questions. It is open for customers at once.
const leave = () => (location.hash = '#/branches');

export function NewBranchPage({ shop, onOpened }: { shop: MyShop; onOpened: () => Promise<void> }) {
  const [step, setStep] = useState(1);
  const [have, setHave] = useState<{ hours: string; names: string[] }>({ hours: '', names: [] });
  const [malls, setMalls] = useState<Mall[]>([]);
  const [regions, setRegions] = useState<{ name: string; provinces: string[] }[]>([]);
  const [local, setLocal] = useState<{ province: string; unit: string; names: string[] } | null>(null);
  const [kind, setKind] = useState<'' | 'mall' | 'road'>('');
  const [q, setQ] = useState('');
  const [mall, setMall] = useState<Mall | null>(null);
  const [other, setOther] = useState(''); // the name of a mall that is not in the list
  const [floor, setFloor] = useState('');
  const [province, setProvince] = useState('');
  const [district, setDistrict] = useState('');
  const [pin, setPin] = useState<{ lat: number; lng: number } | null>(null);
  const [pinSaid, setPinSaid] = useState('');
  const [name, setName] = useState('');
  const [named, setNamed] = useState(false); // typed by hand: not filled in for them any more
  const [same, setSame] = useState(true);
  const [hours, setHours] = useState(HOURS);
  const [invite, setInvite] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [done, setDone] = useState<OwnBranch | null>(null);
  const [roles, setRoles] = useState<ShopRole[] | null>(null);
  const mayInvite = can(shop, 'shop.team');

  useEffect(() => {
    const bad = (e: ApiError) => setError(e.message);
    vendor.branches(shop.id).then((d) => setHave({ hours: d.hours, names: d.branches.map((b) => b.name) }), bad);
    vendor.malls(shop.id).then((d) => setMalls(d.places), bad);
    vendor.provinces().then(setRegions, bad);
  }, [shop.id]);
  useEffect(() => {
    if (!province) return;
    let gone = false;
    vendor.districts(province).then(
      (d) => gone || setLocal({ province, unit: d.unit, names: d.districts.map((x) => x.name) }),
      (e: ApiError) => gone || setError(e.message),
    );
    return () => {
      gone = true;
    };
  }, [province]);

  const suggest = (v: string) => named || setName(v.trim().slice(0, 80));
  const unit = local?.province === province ? local.unit : 'เขตหรืออำเภอ';
  const taken = have.names.includes(name.trim().replace(/^สาขา\s*/, '') || name.trim());
  const address = !!province && !!district;
  const located = kind === 'mall' ? !!mall || (!!other && address) : kind === 'road' && address;
  const ok = step === 1 ? located && !!name.trim() && !taken : step === 2 ? same || hoursOk(hours) : true;

  const here = () => {
    if (!navigator.geolocation) return setPinSaid('เครื่องนี้บอกตำแหน่งไม่ได้ ข้ามไปได้เลย');
    setPinSaid('กำลังหาตำแหน่ง…');
    navigator.geolocation.getCurrentPosition(
      ({ coords }) => {
        setPin({ lat: +coords.latitude.toFixed(6), lng: +coords.longitude.toFixed(6) });
        setPinSaid('');
      },
      () => setPinSaid('หาตำแหน่งไม่ได้ ข้ามไปได้เลย'),
      { enableHighAccuracy: true, timeout: 15_000 },
    );
  };

  const open = async () => {
    setBusy(true);
    setError('');
    try {
      const b = await vendor.openBranch(shop.id, {
        name,
        placeId: kind === 'mall' && mall ? mall.id : '',
        mall: kind === 'mall' && !mall ? other : '',
        floor: kind === 'mall' ? floor : '',
        province: kind === 'mall' && mall ? '' : province,
        district: kind === 'mall' && mall ? '' : district,
        lat: kind === 'road' && pin ? pin.lat : null,
        lng: kind === 'road' && pin ? pin.lng : null,
        hours: same ? '' : hoursText(hours),
      });
      if (invite)
        setRoles(
          await vendor.team(shop.id).then(
            (t) => t.roles,
            () => [],
          ),
        );
      setDone(b);
    } catch (e) {
      setError((e as ApiError).message);
    } finally {
      setBusy(false);
    }
  };
  const finish = async () => {
    await onOpened(); // the shop's list of branches elsewhere in the page
    leave();
  };

  if (done)
    return (
      <StepPage name="done" back="สาขาทั้งหมด" onBack={() => void finish()}>
        <h1 tabIndex={-1}>เปิดสาขา{done.name}แล้ว</h1>
        <p>ลูกค้าใช้คูปองที่ใช้ได้ทุกสาขาที่นี่ได้เลย</p>
        <section className="card stack">
          <p className="big-code">
            <span className="muted small">รหัสสาขา</span>
            {done.code}
          </p>
          <p className="muted">ให้พนักงานสาขานี้กรอกบนมือถือลูกค้าตอนใช้คูปอง อย่าบอกลูกค้า ดูอีกครั้งได้ที่หน้าสาขา</p>
        </section>
        {invite && roles && roles.length > 0 ? (
          <InviteForm shop={shop} roles={roles} branches={[done]} onClose={() => void finish()} onMade={async () => undefined} />
        ) : (
          <div className="acts">
            <a
              className="btn"
              href="#/coupons/new"
              onClick={() => {
                begin(shop.id);
                void onOpened();
              }}
            >
              สร้างคูปอง
            </a>
            <button className="btn ghost" onClick={() => void finish()}>
              ดูสาขาทั้งหมด
            </button>
          </div>
        )}
      </StepPage>
    );

  const where = (
    <>
      <label className="field">
        จังหวัด
        <select
          value={province}
          onChange={(e) => {
            setProvince(e.target.value);
            setDistrict('');
          }}
        >
          <option value="">เลือกจังหวัด</option>
          {regions.map((r) => (
            <optgroup key={r.name} label={r.name}>
              {r.provinces.map((p) => (
                <option key={p}>{p}</option>
              ))}
            </optgroup>
          ))}
        </select>
      </label>
      {province && (
        <label className="field">
          {unit}
          <select
            value={district}
            disabled={local?.province !== province}
            onChange={(e) => {
              setDistrict(e.target.value);
              if (kind === 'road') suggest(e.target.value);
            }}
          >
            <option value="">{local?.province === province ? `เลือก${unit}` : 'กำลังโหลด…'}</option>
            {local?.province === province && local.names.map((d) => <option key={d}>{d}</option>)}
          </select>
        </label>
      )}
    </>
  );
  const typed = q.trim();
  const found = typed ? malls.filter((m) => m.name.toLowerCase().includes(typed.toLowerCase())).slice(0, 8) : [];

  return (
    <StepPage
      name={String(step)}
      back={step === 1 ? 'สาขา' : 'ย้อนกลับ'}
      step={`ข้อ ${step} จาก 3`}
      of={[step, 3]}
      onBack={() => (step === 1 ? leave() : setStep(step - 1))}
      foot={
        <>
          {error && (
            <p className="alert bad" role="alert">
              {error}
            </p>
          )}
          <button className="btn" disabled={!ok || busy} onClick={() => (step < 3 ? setStep(step + 1) : void open())}>
            {step < 3 ? 'ถัดไป' : busy ? 'กำลังเปิดสาขา…' : 'เปิดสาขา'}
          </button>
        </>
      }
    >
      {step === 1 && (
        <>
          <h1 tabIndex={-1}>สาขาใหม่อยู่ที่ไหน</h1>
          <div className="tiles">
            <Tile on={kind === 'mall'} title="ในห้างหรือตลาด" note="ค้นหาชื่อได้" pick={() => setKind('mall')} />
            <Tile on={kind === 'road'} title="ที่ตั้งของตัวเอง" note="ริมถนน อาคาร หรือซอย" pick={() => setKind('road')} />
          </div>
          {kind === 'mall' && !mall && !other && (
            <div className="ask">
              <label className="field">
                ชื่อห้างหรือตลาด
                <input type="search" value={q} maxLength={80} placeholder="พิมพ์เพื่อค้นหา" onChange={(e) => setQ(e.target.value)} />
              </label>
              {typed && (
                <div className="hits">
                  {found.map((m) => (
                    <button
                      key={m.id}
                      type="button"
                      onClick={() => {
                        setMall(m);
                        suggest(m.name);
                      }}
                    >
                      <b>{m.name}</b>
                      <span className="muted">{m.province}</span>
                    </button>
                  ))}
                  {!found.some((m) => m.name === typed) && (
                    <button
                      type="button"
                      onClick={() => {
                        setOther(typed);
                        suggest(typed);
                      }}
                    >
                      <b>ใช้ชื่อ “{typed}”</b>
                      <span className="muted">ไม่มีในรายการ บอกจังหวัดเพิ่มอีกนิด</span>
                    </button>
                  )}
                </div>
              )}
            </div>
          )}
          {kind === 'mall' && (mall || other) && (
            <>
              <div className="fold">
                <span>
                  <span className="muted">สถานที่</span>
                  <b>{mall?.name ?? other}</b>
                </span>
                <button
                  className="link"
                  type="button"
                  onClick={() => {
                    setMall(null);
                    setOther('');
                  }}
                >
                  เปลี่ยน
                </button>
              </div>
              {!mall && where}
              <label className="field">
                ชั้นหรือล็อก (ไม่ใส่ก็ได้)
                <input value={floor} maxLength={40} placeholder="เช่น ชั้น 3" onChange={(e) => setFloor(e.target.value)} />
              </label>
            </>
          )}
          {kind === 'road' && (
            <>
              {where}
              <div className="fold">
                <span>
                  <span className="muted">หมุดบนแผนที่ (ไม่ใส่ก็ได้)</span>
                  <b>{pin ? 'ปักหมุดแล้ว' : 'ยังไม่ได้ปัก'}</b>
                  {pin ? (
                    <a
                      href={`https://www.google.com/maps/search/?api=1&query=${pin.lat},${pin.lng}`}
                      target="_blank"
                      rel="noopener noreferrer"
                    >
                      ดูว่าตรงร้านไหม
                    </a>
                  ) : (
                    <span className="muted small" role="status">
                      {pinSaid || 'ปักแล้วลูกค้าหาเจอที่คูปองใกล้คุณ'}
                    </span>
                  )}
                </span>
                <button className="link" type="button" onClick={() => (pin ? setPin(null) : here())}>
                  {pin ? 'ลบหมุด' : 'ฉันอยู่ที่สาขานี้'}
                </button>
              </div>
            </>
          )}
          {located && (
            <label className="field">
              ชื่อสาขา
              <input
                value={name}
                maxLength={80}
                aria-invalid={taken || undefined}
                onChange={(e) => {
                  setName(e.target.value);
                  setNamed(true);
                }}
              />
              {taken ? (
                <span className="bad-text plain" role="alert">
                  มีสาขาชื่อนี้แล้ว ใช้ชื่ออื่น
                </span>
              ) : (
                <span className="muted small plain">ลูกค้าเห็นว่า “สาขา{name.trim().replace(/^สาขา\s*/, '')}”</span>
              )}
            </label>
          )}
        </>
      )}
      {step === 2 && (
        <>
          <h1 tabIndex={-1}>เปิดเวลาไหน</h1>
          <div className="tiles">
            <Tile on={same} title="เหมือนร้าน" note={have.hours || 'ใช้เวลาเดียวกับร้าน'} pick={() => setSame(true)} />
            <Tile on={!same} title="เวลาอื่น" note="ตั้งเอง" pick={() => setSame(false)} />
          </div>
          {!same && <HoursAsk value={hours} onChange={setHours} />}
        </>
      )}
      {step === 3 && (
        <>
          <h1 tabIndex={-1}>ใครดูแลสาขานี้</h1>
          <div className="tiles long">
            <Tile on={!invite} title="ฉันดูแลเองก่อน" note="เพิ่มพนักงานทีหลังได้ที่หน้าทีม" pick={() => setInvite(false)} />
            {mayInvite && <Tile on={invite} title="เชิญพนักงาน" note="เปิดสาขาแล้วได้ลิงก์เชิญส่งให้พนักงาน" pick={() => setInvite(true)} />}
          </div>
          <section className="card">
            <dl className="facts">
              <dt>สาขา</dt>
              <dd>{name}</dd>
              <dt>ที่ตั้ง</dt>
              <dd>
                {(kind === 'mall' ? [mall?.name ?? other, floor, mall?.province ?? province] : [district, province])
                  .filter(Boolean)
                  .join(', ')}
              </dd>
              <dt>เวลา</dt>
              <dd>{same ? have.hours || 'เหมือนร้าน' : hoursText(hours)}</dd>
            </dl>
            <p className="muted small">กดแล้วเปิดให้ลูกค้าเห็นทันที คูปองที่ใช้ได้ทุกสาขาจะใช้ที่นี่ได้ด้วย</p>
          </section>
        </>
      )}
    </StepPage>
  );
}
