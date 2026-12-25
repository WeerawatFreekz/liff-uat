import { useEffect, useMemo, useRef, useState } from 'react';
import { ApiError, vendor, type CouponList, type MyShop } from './api';
import { Crop, openPicture } from './Crop';
import { Chip, DayChips, Fold, NumberBox, NumberPick, StepPage, Tile, nf, whole } from './Steps';
import { ARTS, drawArt } from './couponArt';
import { begin, drop, keep, read, say, type Draft } from './couponDraft';
import {
  BYS,
  CONDS,
  KINDS,
  LANGS,
  USES,
  addDays,
  answered,
  condShown,
  condsOf,
  description,
  firstOpen,
  net,
  offer,
  on,
  pickedDays,
  priceFault,
  priced,
  sayDay,
  terms,
  title,
  titles,
  toInput,
  today,
  within,
  type Answers,
  type CondKey,
  type Kind,
  type Lang,
} from './couponText';

// Making a coupon by answering five questions; the usual answers are chosen
// already. Then the picture and the coupon as customers see it.
const leave = () => (location.hash = '#/coupons');
const SEATS = [50, 100, 200];
const LASTS = [14, 30, 90];

export function CouponSteps({ shop }: { shop: MyShop }) {
  const [d, setD] = useState<Draft>(() => {
    if (!read(shop.id)) begin(shop.id);
    return read(shop.id)!;
  });
  const [info, setInfo] = useState<CouponList | null>(null);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const [before, setBefore] = useState<Draft | null>(null); // came from the last page to change one answer
  const { a, step } = d;

  useEffect(() => keep(d), [d]);
  useEffect(() => {
    vendor.coupons(shop.id).then(
      (x) => {
        setInfo(x);
        // A branch closed since is no longer an answer.
        setD((o) => ({ ...o, a: { ...o.a, branches: o.a.branches.filter((b) => x.branches.some((y) => y.id === b)) } }));
      },
      (e: ApiError) => setError(e.message),
    );
  }, [shop.id]);

  const set = (part: Partial<Answers>) => {
    setError('');
    setD((o) => {
      const next = { ...o.a, ...part };
      return { ...o, a: next, t: o.named ? o.t : titles(next) };
    });
  };
  const go = (n: number) => {
    setError('');
    setD((o) => ({ ...o, step: n }));
  };
  const next = () => {
    if (!before) return go(step + 1);
    const open = firstOpen(a); // another kind of offer can leave the second question open
    if (open) return go(open);
    // Another offer: the name the shop wrote for the old one is no longer true.
    if (d.named && title(a, 'th') !== title(before.a, 'th')) setD((o) => ({ ...o, named: false, t: titles(o.a) }));
    setBefore(null);
    go(7);
  };
  const back = () => {
    if (before) {
      setD(before);
      setBefore(null);
      return;
    }
    if (step === 1 || (step === 7 && d.id)) return void leave();
    go(step - 1);
  };
  const change = (n: number) => {
    setBefore(d);
    go(n);
  };

  const save = async () => {
    setBusy(true);
    setError('');
    try {
      let url = d.picture;
      if (!url && !d.locked && info?.upload && a.art !== null) {
        const art = await drawArt(a.art, offer(a), on(a), info.name, 1000);
        url = (await vendor.uploadCouponPicture(shop.id, art.split(',')[1])).url;
      }
      if (d.locked)
        await vendor.changeCoupon(shop.id, d.id, { title: d.t.th, titles: { en: d.t.en, zh: d.t.zh }, imageUrl: url || undefined });
      else await vendor.saveCoupon(shop.id, d.id, toInput(a, d.t, url));
      say(d.id ? 'บันทึกแล้ว' : a.from > today() ? `ตั้งไว้แล้ว เริ่มแจก ${sayDay(a.from)}` : 'เริ่มแจกแล้ว ลูกค้ากดรับได้เลย');
      drop();
      leave();
    } catch (e) {
      setError((e as ApiError).message);
      setBusy(false);
    }
  };

  const fault =
    step === 1 && a.n !== '' && (a.kind === 'pct' || a.kind === 'baht') && !answered[1](a)
      ? a.kind === 'pct'
        ? 'ใส่เลขเต็ม 1 ถึง 100'
        : 'ใส่เลขเต็มตั้งแต่ 1 ขึ้นไป'
      : step === 2
        ? priceFault(a)
        : '';
  const sofar = [offer(a), answered[2](a) && on(a), whole(a.seats, 1e6) && `${nf(a.seats)} สิทธิ์`, a.until && `ถึง ${sayDay(a.until)}`]
    .filter(Boolean)
    .join(', ');
  const alert = (fault || error) && (
    <p className="alert bad" role="alert">
      {fault || error}
    </p>
  );
  const picture = d.locked || d.picture || a.art !== null || !info?.upload;
  const foot =
    step === 7 ? (
      <>
        {alert}
        <button className="btn" disabled={busy || !info || !d.t.th.trim() || !picture} onClick={() => void save()}>
          {busy ? 'กำลังบันทึก…' : d.id ? 'บันทึก' : a.from > today() ? 'ตั้งเวลาแจก' : 'เริ่มแจกคูปอง'}
        </button>
      </>
    ) : (
      <>
        {alert || (step < 6 && a.kind && <p className="sofar">{sofar}</p>)}
        <button className="btn" disabled={step === 6 ? !picture : !answered[step](a)} onClick={next}>
          {before ? 'ใช้คำตอบนี้' : step === 6 ? 'ดูคูปอง' : 'ถัดไป'}
        </button>
      </>
    );

  return (
    <StepPage
      name={String(step)}
      back={before ? 'กลับไปตรวจ' : step === 1 || (step === 7 && d.id) ? 'คูปองของร้าน' : 'ย้อนกลับ'}
      step={step < 6 ? `ข้อ ${step} จาก 5` : step === 6 ? 'รูปคูปอง' : 'ตรวจก่อนแจก'}
      of={[Math.min(step, 5), 5]}
      onBack={back}
      foot={foot}
    >
      {step === 1 && <AskOffer a={a} set={set} />}
      {step === 2 && <AskWhat a={a} set={set} branches={info?.branches ?? []} />}
      {step === 3 && <AskHowMany a={a} set={set} />}
      {step === 4 && <AskUse a={a} set={set} />}
      {step === 5 && <AskConds a={a} set={set} />}
      {step === 6 && (
        <AskPicture
          shop={shop}
          d={d}
          name={info?.name ?? shop.name}
          upload={!!info?.upload}
          onChange={(art, url) => setD((o) => ({ ...o, picture: url, a: { ...o.a, art } }))}
        />
      )}
      {step === 7 && (
        <Check
          d={d}
          info={info}
          name={info?.name ?? shop.name}
          onChange={change}
          onTitle={(l, v) => setD((o) => ({ ...o, named: true, t: { ...o.t, [l]: v } }))}
        />
      )}
    </StepPage>
  );
}

type Ask = { a: Answers; set: (part: Partial<Answers>) => void };

function AskOffer({ a, set }: Ask) {
  const [own, setOwn] = useState(a.n !== '' && ![10, 20, 30, 50, 100, 200, 500].includes(+a.n));
  const pick = (kind: Kind) => {
    if (kind === a.kind) return;
    setOwn(false);
    set({ kind, n: '', scope: kind === 'bogo' ? 'some' : '' });
  };
  return (
    <>
      <h1 tabIndex={-1}>อยากให้อะไรลูกค้า</h1>
      <div className="tiles">
        {(Object.keys(KINDS) as Kind[]).map((k) => (
          <Tile key={k} on={a.kind === k} title={KINDS[k][0]} note={KINDS[k][1]} pick={() => pick(k)} wide={k === 'other'} />
        ))}
      </div>
      {(a.kind === 'pct' || a.kind === 'baht') && (
        <div className="ask" key={a.kind}>
          <h2>ลดเท่าไร</h2>
          <NumberPick
            label="ส่วนลด"
            unit={a.kind === 'pct' ? '%' : 'บาท'}
            choices={a.kind === 'pct' ? [10, 20, 30, 50] : [50, 100, 200, 500]}
            say={(n) => (a.kind === 'pct' ? `${n}%` : `${n} บาท`)}
            value={a.n}
            own={own}
            onChange={(n, o) => {
              setOwn(o);
              set({ n });
            }}
          />
        </div>
      )}
      {a.kind === 'free' && (
        <label className="field">
          แถมอะไร
          <input
            autoFocus
            value={a.gift}
            maxLength={40}
            placeholder="เช่น ของขวัญชิ้นเล็ก หรือบริการเสริม"
            onChange={(e) => set({ gift: e.target.value })}
          />
        </label>
      )}
      {a.kind === 'other' && (
        <label className="field">
          ลูกค้าจะได้อะไร
          <input
            autoFocus
            value={a.other}
            maxLength={60}
            placeholder="เช่น มา 2 คน จ่าย 1 คน"
            onChange={(e) => set({ other: e.target.value })}
          />
          <span className="muted small plain">พิมพ์สั้นๆ แบบที่อยากให้ลูกค้าเห็น</span>
        </label>
      )}
    </>
  );
}

function AskWhat({ a, set, branches }: Ask & { branches: { id: string; name: string }[] }) {
  const free = a.kind === 'free';
  const left = net(a);
  return (
    <>
      <h1 tabIndex={-1}>
        {a.kind === 'bogo' ? 'ซื้อ 1 แถม 1 อะไร' : free ? 'ลูกค้าต้องซื้ออะไรก่อนไหม' : a.kind === 'other' ? 'ใช้กับอะไรได้บ้าง' : 'ลดอะไรบ้าง'}
      </h1>
      {a.kind !== 'bogo' && (
        <div className="tiles">
          <Tile
            on={a.scope === 'all'}
            title={free ? 'ไม่ต้องซื้อ' : 'ทุกรายการ'}
            note={free ? 'รับได้เลย' : 'ไม่จำกัด'}
            pick={() => set({ scope: 'all' })}
          />
          <Tile on={a.scope === 'some'} title={free ? 'ต้องซื้อก่อน' : 'เฉพาะบางอย่าง'} note="ระบุว่าอะไร" pick={() => set({ scope: 'some' })} />
        </div>
      )}
      {a.scope === 'some' && (
        <label className="field">
          สินค้าหรือบริการ
          <input autoFocus value={a.item} maxLength={50} placeholder="พิมพ์ชื่อสินค้าหรือบริการ" onChange={(e) => set({ item: e.target.value })} />
        </label>
      )}
      {priced(a) && (
        <div className="ask">
          <h2>
            ราคาปกติเท่าไร <span className="muted plain">ไม่ใส่ก็ได้</span>
          </h2>
          <NumberBox label="ราคาปกติ" unit="บาท" value={a.price} onChange={(price) => set({ price })} />
          <p className="muted">{left ? `ลูกค้าจะเห็นว่า ปกติ ${nf(a.price)} บาท เหลือ ${nf(left)} บาท` : 'ใส่แล้วลูกค้าเห็นราคาที่เหลือทันที'}</p>
        </div>
      )}
      {a.scope && branches.length > 1 && (
        <div className="ask">
          <h2>ใช้ได้ที่สาขาไหน</h2>
          <div className="row">
            <Chip on={!a.branches.length} pick={() => set({ branches: [] })}>
              ทุกสาขา
            </Chip>
            {branches.map((b) => (
              <Chip
                key={b.id}
                on={a.branches.includes(b.id)}
                pick={() => set({ branches: a.branches.includes(b.id) ? a.branches.filter((x) => x !== b.id) : [...a.branches, b.id] })}
              >
                {b.name}
              </Chip>
            ))}
          </div>
          {!a.branches.length && <p className="muted">รวมสาขาที่จะเปิดเพิ่มด้วย</p>}
        </div>
      )}
    </>
  );
}

function AskHowMany({ a, set }: Ask) {
  const [own, setOwn] = useState(!SEATS.includes(+a.seats));
  const [later, setLater] = useState(a.from > today());
  const from = (day: string) => set({ from: day, ...(a.days ? { until: addDays(day, +a.days) } : {}) });
  const wrong = !a.until || a.until < a.from ? 'วันสุดท้ายต้องไม่อยู่ก่อนวันเริ่ม' : a.until > addDays(a.from, 365) ? 'แจกได้ไม่เกิน 1 ปี' : '';
  return (
    <>
      <h1 tabIndex={-1}>แจกเท่าไร ถึงเมื่อไร</h1>
      <p className="muted">เลือกแบบที่ใช้บ่อยไว้ให้แล้ว ถ้าโอเคกดถัดไปได้เลย</p>
      <div className="ask">
        <h2>จำนวนสิทธิ์</h2>
        <NumberPick
          label="จำนวนสิทธิ์"
          unit="สิทธิ์"
          choices={SEATS}
          value={a.seats}
          own={own}
          onChange={(seats, o) => {
            setOwn(o);
            set({ seats });
          }}
        />
        {+a.seats > 100_000 && <p className="bad-text">ใส่ได้ไม่เกิน 100,000 สิทธิ์</p>}
      </div>
      <div className="ask">
        <h2>แจกนานแค่ไหน</h2>
        <div className="row">
          {LASTS.map((n) => (
            <Chip key={n} on={a.days === String(n)} pick={() => set({ days: String(n), until: addDays(a.from, n) })}>
              {n} วัน
            </Chip>
          ))}
          <Chip on={!a.days} pick={() => set({ days: '' })}>
            เลือกวันสิ้นสุด
          </Chip>
        </div>
        {!a.days && (
          <label className="field">
            วันสุดท้ายที่รับและใช้ได้
            <input type="date" min={a.from} max={addDays(a.from, 365)} value={a.until} onChange={(e) => set({ until: e.target.value })} />
          </label>
        )}
        {wrong ? <p className="bad-text">{wrong}</p> : <p className="muted">รับและใช้ได้ถึง {sayDay(a.until)} คนละ 1 สิทธิ์</p>}
      </div>
      <Fold label="เริ่มแจก" value="เริ่มเลย" open={later} onOpen={() => setLater(true)}>
        <div className="ask">
          <h2>เริ่มแจก</h2>
          <div className="row">
            <Chip
              on={a.from === today()}
              pick={() => {
                from(today());
                setLater(false);
              }}
            >
              เริ่มเลย
            </Chip>
            <Chip on={a.from > today()} pick={() => from(addDays(today(), 1))}>
              เลือกวันเริ่ม
            </Chip>
          </div>
          {a.from !== today() && (
            <label className="field">
              วันที่เริ่มแจก
              <input
                type="date"
                min={today()}
                max={addDays(today(), 365)}
                value={a.from}
                onChange={(e) => e.target.value && from(e.target.value)}
              />
            </label>
          )}
        </div>
      </Fold>
    </>
  );
}

function AskUse({ a, set }: Ask) {
  const now = a.use === 'now';
  const times = now ? [15, 30, 60] : [1, 3, 7];
  const [own, setOwn] = useState(a.use !== 'end' && !times.includes(+a.within));
  const [open, setOpen] = useState(a.by !== 'staff');
  const [ownTimer, setOwnTimer] = useState(![5, 15, 30].includes(+a.timer));
  return (
    <>
      <h1 tabIndex={-1}>กดรับแล้ว ใช้เมื่อไร</h1>
      <p className="muted">เลือกแบบที่แนะนำไว้ให้แล้ว เปลี่ยนได้</p>
      <div className="tiles long">
        {(Object.keys(USES) as Answers['use'][]).map((k) => (
          <Tile
            key={k}
            on={a.use === k}
            title={USES[k][0]}
            note={USES[k][1]}
            pick={() => {
              if (k === a.use) return;
              setOwn(false);
              set({ use: k, within: k === 'now' ? '30' : '7' });
            }}
          />
        ))}
      </div>
      {a.use !== 'end' && (
        <div className="ask" key={a.use}>
          <h2>{now ? 'ต้องใช้ภายในกี่นาที' : 'เก็บได้กี่วัน'}</h2>
          <NumberPick
            label="เวลาหลังกดรับ"
            unit={now ? 'นาที' : 'วัน'}
            choices={times}
            say={(n) => `${n} ${now ? 'นาที' : 'วัน'}`}
            value={a.within}
            own={own}
            onChange={(v, o) => {
              setOwn(o);
              set({ within: v });
            }}
          />
          <p className="muted">ใช้ไม่ทัน คูปองหมดเวลา และสิทธิ์กลับไปให้คนอื่น</p>
        </div>
      )}
      <Fold label="ตอนใช้" value={BYS[a.by][0]} open={open} onOpen={() => setOpen(true)}>
        <div className="ask">
          <h2>ตอนใช้ ทำอย่างไร</h2>
          <div className="tiles long">
            {(Object.keys(BYS) as Answers['by'][]).map((k) => (
              <Tile key={k} on={a.by === k} title={BYS[k][0]} note={BYS[k][1]} pick={() => set({ by: k })} />
            ))}
          </div>
        </div>
      </Fold>
      {a.by === 'self' && (
        <div className="ask">
          <h2>กดใช้แล้วมีเวลากี่นาที</h2>
          <NumberPick
            label="เวลาหลังกดใช้"
            unit="นาที"
            choices={[5, 15, 30]}
            say={(n) => `${n} นาที`}
            value={a.timer}
            own={ownTimer}
            onChange={(v, o) => {
              setOwnTimer(o);
              set({ timer: v });
            }}
          />
          <p className="muted">หมดเวลาแล้วนับเป็นใช้แล้ว ใช้ซ้ำไม่ได้</p>
        </div>
      )}
      {a.by === 'web' && (
        <label className="field">
          ลิงก์เว็บไซต์ของร้าน
          <input
            type="url"
            inputMode="url"
            value={a.url}
            maxLength={500}
            placeholder="https://"
            onChange={(e) => set({ url: e.target.value })}
          />
          <span className="muted small plain">ครั้งแรก ทีมงาน SLUXPOP ต้องอนุมัติเว็บไซต์นี้ก่อน</span>
        </label>
      )}
    </>
  );
}

const USUAL: CondKey[] = ['min', 'day', 'book', 'mix'];
const HINTS: Partial<Record<CondKey, string>> = { book: 'เช่น โทร หรือ LINE ของร้าน', exc: 'เช่น สินค้าลดราคาแล้ว', oth: 'พิมพ์เงื่อนไขที่อยากบอกลูกค้า' };
const AMOUNTS: Partial<Record<CondKey, number[]>> = { min: [200, 300, 500, 1000], cap: [50, 100, 200, 500] };

function AskConds({ a, set }: Ask) {
  const [all, setAll] = useState(false);
  const chosen = condsOf(a);
  const put = (k: CondKey, v: string | undefined) => {
    const conds = { ...a.conds };
    if (v === undefined) delete conds[k];
    else conds[k] = v;
    set({ conds });
  };
  return (
    <>
      <h1 tabIndex={-1}>มีเงื่อนไขอะไรไหม</h1>
      <p className="muted">แตะได้หลายข้อ ลูกค้าเห็นก่อนกดรับ</p>
      <div className="row">
        <Chip on={!chosen.length} pick={() => set({ conds: {} })}>
          ไม่มีเงื่อนไข
        </Chip>
        {(Object.keys(CONDS) as CondKey[])
          .filter((k) => condShown(a, k) && (all || chosen.includes(k) || USUAL.includes(k)))
          .map((k) => (
            <Chip key={k} on={chosen.includes(k)} pick={() => put(k, chosen.includes(k) ? undefined : '')}>
              {CONDS[k].label}
            </Chip>
          ))}
        {!all && (
          <Chip more pick={() => setAll(true)}>
            ดูเงื่อนไขอื่น
          </Chip>
        )}
      </div>
      {chosen
        .filter((k) => CONDS[k].ask)
        .map((k) => {
          const v = a.conds[k] ?? '';
          const [from, to] = [v.split('-')[0] ?? '', v.split('-')[1] ?? ''];
          return (
            <div className="ask" key={k}>
              <h2>{CONDS[k].ask}</h2>
              {AMOUNTS[k] ? (
                <>
                  <div className="row">
                    {AMOUNTS[k].map((n) => (
                      <Chip key={n} on={v === String(n)} pick={() => put(k, String(n))}>
                        {nf(n)}
                      </Chip>
                    ))}
                  </div>
                  <NumberBox label={CONDS[k].ask} unit="บาท" hint="หรือพิมพ์เอง" value={v} onChange={(x) => put(k, x)} />
                </>
              ) : k === 'day' ? (
                <DayChips value={pickedDays(v)} onChange={(x) => put(k, x.join(','))} />
              ) : k === 'time' ? (
                <div className="pair">
                  <label className="field">
                    ตั้งแต่
                    <input type="time" value={from} onChange={(e) => put(k, `${e.target.value}-${to}`)} />
                  </label>
                  <label className="field">
                    ถึง
                    <input type="time" value={to} onChange={(e) => put(k, `${from}-${e.target.value}`)} />
                  </label>
                </div>
              ) : (
                <div className="field">
                  <input
                    aria-label={CONDS[k].ask}
                    value={v}
                    maxLength={100}
                    placeholder={HINTS[k]}
                    onChange={(e) => put(k, e.target.value)}
                  />
                </div>
              )}
            </div>
          );
        })}
      {chosen.length > 0 && <p className="muted">เงื่อนไขเป็นข้อความบอกลูกค้า พนักงานเช็กตอนใช้คูปอง</p>}
    </>
  );
}

// useArt draws the ready-made picture for the screen; "" until it is there.
function useArt(i: number | null, a: Answers, name: string, side: number) {
  const [src, setSrc] = useState('');
  const [big, small] = [offer(a), on(a)];
  useEffect(() => {
    if (i === null) return setSrc('');
    let gone = false;
    void drawArt(i, big, small, name, side).then((x) => gone || setSrc(x));
    return () => {
      gone = true;
    };
  }, [i, big, small, name, side]);
  return src;
}
function Art({ i, a, name, side }: { i: number | null; a: Answers; name: string; side: number }) {
  const src = useArt(i, a, name, side);
  return src ? <img src={src} alt="" /> : <span className="none" />;
}

function AskPicture({
  shop,
  d,
  name,
  upload,
  onChange,
}: {
  shop: MyShop;
  d: Draft;
  name: string;
  upload: boolean;
  onChange: (art: number | null, url: string) => void;
}) {
  const file = useRef<HTMLInputElement>(null);
  const [im, setIm] = useState<HTMLImageElement | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const pick = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const f = e.target.files?.[0];
    e.target.value = '';
    if (!f) return;
    setError('');
    try {
      setIm(await openPicture(f));
    } catch {
      setError('เปิดรูปนี้ไม่ได้ ลองใช้ไฟล์ JPG หรือ PNG');
    }
  };
  const send = async (jpeg: string) => {
    setIm(null);
    setBusy(true);
    try {
      onChange(null, (await vendor.uploadCouponPicture(shop.id, jpeg)).url);
    } catch (e) {
      setError((e as ApiError).message);
    } finally {
      setBusy(false);
    }
  };
  return (
    <>
      <h1 tabIndex={-1}>ใช้รูปไหนดี</h1>
      <div className="coupon-pic">
        {d.picture ? <img src={d.picture} alt="รูปที่เลือก" /> : <Art i={d.a.art} a={d.a} name={name} side={600} />}
      </div>
      {!d.locked && (
        <div className="ask">
          <h2>รูปพร้อมใช้ ฟรี</h2>
          <div className="thumbs">
            {Array.from({ length: ARTS }, (_, i) => (
              <button
                key={i}
                type="button"
                aria-label={`รูปพร้อมใช้ ${i + 1}`}
                aria-pressed={!d.picture && d.a.art === i}
                onClick={() => onChange(i, '')}
              >
                <Art i={i} a={d.a} name={name} side={240} />
              </button>
            ))}
          </div>
        </div>
      )}
      {upload ? (
        <button className="btn ghost" type="button" disabled={busy} onClick={() => file.current?.click()}>
          {busy ? 'กำลังอัปโหลด…' : d.picture ? 'เปลี่ยนรูปของร้าน' : 'ใส่รูปของร้านเอง'}
        </button>
      ) : (
        <p className="muted">ตอนนี้อัปโหลดรูปไม่ได้ แจกคูปองได้โดยไม่มีรูป</p>
      )}
      <p className="muted">รูปจริงของสินค้าหรือร้าน ช่วยให้ลูกค้ากดรับมากกว่า</p>
      <input ref={file} type="file" accept="image/*" hidden onChange={(e) => void pick(e)} />
      {error && (
        <p className="alert bad" role="alert">
          {error}
        </p>
      )}
      {im && <Crop im={im} ratio={1} out={1200} use={(j) => void send(j)} close={() => setIm(null)} />}
    </>
  );
}

function Check({
  d,
  info,
  name,
  onChange,
  onTitle,
}: {
  d: Draft;
  info: CouponList | null;
  name: string;
  onChange: (step: number) => void;
  onTitle: (l: Lang, v: string) => void;
}) {
  const { a } = d;
  const [lang, setLang] = useState<Lang>('th');
  const [words, setWords] = useState(d.locked);
  const where = useMemo(() => {
    if (!info || info.branches.length < 2) return '';
    return a.branches.length
      ? info.branches
          .filter((b) => a.branches.includes(b.id))
          .map((b) => b.name)
          .join(', ')
      : 'ทุกสาขา';
  }, [info, a.branches]);
  const say = {
    th: [`${nf(a.seats)} สิทธิ์`, 'ใช้ได้ถึง'],
    en: [`${nf(a.seats)} available`, 'Valid until'],
    zh: [`共${nf(a.seats)}份`, '有效期至'],
  }[lang];
  const rows: [number, string, string][] = [
    [1, 'ลูกค้าได้', offer(a)],
    [2, a.kind === 'free' ? 'ต้องซื้อก่อน' : 'ใช้กับ', on(a) + (where ? ` (${where})` : '')],
    [3, 'จำนวนและช่วงเวลา', `${nf(a.seats)} สิทธิ์, ${a.from <= today() ? 'เริ่มเลย' : `เริ่ม ${sayDay(a.from)}`} ถึง ${sayDay(a.until)}`],
    [4, 'หลังกดรับ', within(a)],
    [4, 'ตอนใช้', a.by === 'self' ? `ลูกค้ากดใช้เอง มีเวลา ${nf(a.timer)} นาที` : BYS[a.by][0]],
    [5, 'เงื่อนไข', terms(a, 'th').replaceAll('\n', ', ') || 'ไม่มี'],
  ];
  const typed = /[ก-๙]/.test(d.t.en + d.t.zh);
  return (
    <>
      <h1 tabIndex={-1}>{d.id ? 'แก้คูปอง' : 'คูปองพร้อมแล้ว'}</h1>
      <p className="muted">
        {d.locked ? 'แก้ได้เฉพาะชื่อและรูป ถ้าจะเปลี่ยนข้อเสนอหรือเงื่อนไข ให้กด “ใช้เป็นต้นแบบ” แล้วทำใบใหม่' : 'ลูกค้าจะเห็นแบบนี้ แตะ “แก้” ตรงที่ยังไม่ใช่'}
      </p>
      <div className="check-cols">
        <div className="stack">
          <div className="seg" role="group" aria-label="ภาษา">
            {LANGS.map(([k, n]) => (
              <button key={k} type="button" aria-pressed={lang === k} onClick={() => setLang(k)}>
                {n}
              </button>
            ))}
          </div>
          <div className="ticket" lang={lang}>
            <div className="coupon-pic">
              {d.picture ? <img src={d.picture} alt="รูปคูปอง" /> : <Art i={a.art} a={a} name={name} side={600} />}
            </div>
            <div className="ticket-in">
              <h3>{d.t[lang].trim() || d.t.th}</h3>
              {!d.locked && (
                <>
                  <p>{description(a, lang)}</p>
                  {terms(a, lang) && <p className="muted">{terms(a, lang)}</p>}
                  <p>
                    <b>{within(a, lang)}</b>
                  </p>
                  <p className="muted">
                    {say[0]}
                    {'\n'}
                    {say[1]} {sayDay(a.until, lang)}
                  </p>
                </>
              )}
            </div>
          </div>
          <button className="btn ghost" type="button" onClick={() => onChange(6)}>
            เปลี่ยนรูป
          </button>
        </div>
        <section className="card answers">
          {!d.locked &&
            rows.map(([step, k, v]) => (
              <div key={k}>
                <span>
                  <span className="muted">{k}</span>
                  <b>{v}</b>
                </span>
                <button className="link" type="button" aria-label={`แก้${k}`} onClick={() => onChange(step)}>
                  แก้
                </button>
              </div>
            ))}
          {!d.locked && (
            <div>
              <span>
                <span className="muted">ชื่อคูปอง</span>
                <b>{d.t.th}</b>
              </span>
              <button className="link" type="button" aria-label="แก้ชื่อคูปอง" aria-expanded={words} onClick={() => setWords(!words)}>
                {words ? 'ปิด' : 'แก้'}
              </button>
            </div>
          )}
          {words &&
            LANGS.map(([k, n]) => (
              <label className="field" key={k}>
                ชื่อคูปอง ({n})
                <input
                  lang={k}
                  value={d.t[k]}
                  maxLength={120}
                  placeholder={k === 'th' ? '' : d.t.th}
                  onFocus={() => setLang(k)}
                  onChange={(e) => onTitle(k, e.target.value)}
                />
              </label>
            ))}
          {typed && <p className="muted small">อังกฤษกับจีนใช้คำที่ร้านพิมพ์เป็นไทย ถ้ามีคำแปล ใส่ได้ที่ “แก้” ชื่อคูปอง</p>}
        </section>
      </div>
    </>
  );
}
