// One shop's coupons, the way its owner looks at them: are people taking and
// using them, which words bring people, and which words miss the shop.
import { useCallback, useEffect, useRef, useState } from 'react';
import {
  api,
  type MissedWord,
  type ShopCoupon,
  type ShopCouponsData,
  type TriedWord,
  type WordPlace,
  type Workspace,
} from './api';
import { CouponGroups, type GroupBy } from './CouponGroups';
import { Places } from './Places';
import { AllCoupons } from './AllCoupons';
import { noImage, noImageOnError } from './noImage';

const num = (n: number) => n.toLocaleString('th-TH');
const pct = (a: number, b: number) => (b ? `${Math.round((a * 100) / b)}%` : '–');
const day = (iso: string) => new Intl.DateTimeFormat('th-TH', { dateStyle: 'medium' }).format(new Date(iso));
const where = (p: WordPlace) => (p.pos ? (p.related ? `ที่ใกล้เคียง อันดับ ${p.pos}` : `อันดับ ${p.pos}`) : 'ไม่แสดง');

export const phaseLabel: Record<ShopCoupon['phase'], string> = {
  draft: 'ฉบับร่าง',
  upcoming: 'รอเปิด',
  open: 'เปิดรับ',
  full: 'เต็มแล้ว',
  closed: 'ปิดแล้ว',
};
const hidden = (c: ShopCoupon) =>
  c.phase === 'draft'
    ? 'คูปองนี้ยังเป็นฉบับร่าง ลูกค้าจึงค้นไม่เจอ'
    : c.phase === 'closed'
      ? 'คูปองนี้ปิดแล้ว ลูกค้าจึงค้นไม่เจอ'
      : c.phase === 'full'
        ? 'สิทธิ์หมดแล้ว ลูกค้าจึงค้นไม่เจอ'
        : !c.showOnHome
          ? 'คูปองนี้ตั้งไว้ไม่ให้แสดงบน Homepage ลูกค้าจึงค้นไม่เจอ'
          : 'คูปองนี้ยังไม่ขึ้นในการค้นหา รอสักครู่แล้วลองใหม่';

type Tab = 'shop' | 'category' | 'series' | 'places' | 'all';
const TABS: [Tab, string][] = [
  ['shop', 'แยกตามร้าน'],
  ['category', 'แยกตามหมวดหมู่'],
  ['series', 'แยกตามชุดแคมเปญ'],
  ['places', 'แยกตามสถานที่'],
  ['all', 'ข้อมูลคูปองทั้งหมด'],
];

export function ShopCoupons({
  first = 'shop',
  notify,
  onAuthError,
}: {
  first?: 'shop' | 'all'; // tab shown first
  notify: (m: string) => void;
  onAuthError: (e: unknown) => boolean;
}) {
  const [shops, setShops] = useState<Workspace[] | null>(null);
  const [shop, setShop] = useState('');
  const [got, setGot] = useState<{ shop: string; data: ShopCouponsData } | null>(null);
  const [picked, setPicked] = useState('');
  const [adding, setAdding] = useState<{ word: string; coupon: string } | null>(null);
  const [own, setOwn] = useState('');
  const [others, setOthers] = useState(false);
  const [all, setAll] = useState(false); // also drafts and long closed ones
  const [tab, setTab] = useState<Tab>(first);
  const [group, setGroup] = useState<{ by: GroupBy; key: string }>(); // whose coupons the last tab shows
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState('');
  const current = useRef('');
  const wordsAt = useRef<HTMLElement>(null);
  const [show, setShow] = useState<{ id: string } | null>(null); // asked to see this coupon's words

  const fail = useCallback((e: unknown) => void (onAuthError(e) || setErr((e as Error).message)), [onAuthError]);
  const load = useCallback(
    (id: string, all: boolean) => {
      const ask = (current.current = id + all);
      return api.shopCoupons(id, all).then(
        (data) => {
          if (current.current === ask) setGot({ shop: id, data });
        },
        (e) => {
          if (current.current === ask) fail(e);
        },
      );
    },
    [fail],
  );
  const choose = useCallback(
    (id: string, all: boolean) => {
      setShop(id);
      setAll(all);
      setPicked('');
      setShow(null);
      setAdding(null);
      setOwn('');
      setOthers(false);
      setErr('');
      load(id, all);
    },
    [load],
  );
  useEffect(() => {
    api
      .workspaces()
      .then((list) => {
        setShops(list);
        if (list[0]) choose(list[0].id, false);
      })
      .catch(fail);
  }, [choose, fail]);

  const data = got?.shop === shop ? got.data : null;
  const coupons = data?.coupons ?? [];
  const coupon = coupons.find((c) => c.id === picked) ?? coupons[0];

  // The words are below the table, often off the screen: go there.
  const ready = !!show && coupon?.id === show.id && tab === 'shop';
  useEffect(() => {
    const el = wordsAt.current;
    if (!ready || !el) return;
    const calm = window.matchMedia('(prefers-reduced-motion: reduce)').matches;
    el.scrollIntoView({ behavior: calm ? 'auto' : 'smooth', block: 'start' });
    el.focus({ preventScroll: true });
    el.classList.remove('flash');
    void el.offsetWidth; // start the highlight again on a second press
    el.classList.add('flash');
  }, [show, ready]);

  const total = (k: 'taken' | 'used' | 'waiting' | 'soon' | 'lapsed') => coupons.reduce((a, c) => a + c[k], 0);
  const likely = data?.missed.filter((m) => m.campaignId) ?? [];
  const other = data?.missed.filter((m) => !m.campaignId) ?? [];

  async function change(c: ShopCoupon, word: string, remove: boolean) {
    setBusy(true);
    setErr('');
    try {
      await api.changeWord(shop, c.id, word, remove);
      notify(remove ? `เอา “${word}” ออกแล้ว อันดับจะนิ่งในไม่กี่นาที` : `เพิ่ม “${word}” แล้ว`);
      setAdding(null);
      setOwn('');
      setPicked(c.id);
      await load(shop, all);
    } catch (e) {
      fail(e);
    } finally {
      setBusy(false);
    }
  }

  const missedRows = (list: MissedWord[]) =>
    list.map((m) => (
      <tr key={m.word}>
        <td>
          {m.word}
          {m.nobody && <span className="muted small"> ยังไม่มีร้านไหนมี</span>}
        </td>
        <td className="num right">{num(m.searches)}</td>
        <td className="right">
          <button className="btn ghost small" onClick={() => setAdding({ word: m.word, coupon: m.campaignId || coupon.id })}>
            เพิ่มให้คูปอง
          </button>
        </td>
      </tr>
    ));

  return (
    <main className="page">
      <div className="head">
        <h1>คูปองของร้าน</h1>
      </div>
      <div className="row" role="group" aria-label="มุมมอง">
        {TABS.map(([t, label]) => (
          <button
            key={t}
            className={`btn ${tab === t ? '' : 'ghost'}`}
            aria-pressed={tab === t}
            onClick={() => {
              if (t !== tab) setGroup(undefined);
              setTab(t);
            }}
          >
            {label}
          </button>
        ))}
      </div>
      {tab === 'places' ? (
        <Places onAuthError={onAuthError} />
      ) : tab === 'category' || tab === 'series' ? (
        <CouponGroups
          key={tab}
          by={tab}
          open={(key) => {
            setGroup({ by: tab, key });
            setTab('all');
            window.scrollTo(0, 0);
          }}
          onAuthError={onAuthError}
        />
      ) : tab === 'all' ? (
        <AllCoupons
          group={group}
          onAuthError={onAuthError}
          open={(c) => {
            choose(c.shopId, all || c.phase === 'draft' || c.phase === 'closed');
            setPicked(c.id);
            setShow({ id: c.id });
            setTab('shop');
          }}
        />
      ) : (
        shopView()
      )}
    </main>
  );

  function shopView() {
    return (
      <>
        {shops && shops.length > 0 && (
          <div className="row">
            <label className="field shop-pick grow">
              ร้าน
              <select value={shop} onChange={(e) => choose(e.target.value, all)} disabled={busy}>
                {shops.map((w) => (
                  <option key={w.id} value={w.id}>
                    {w.name}
                  </option>
                ))}
              </select>
            </label>
            <label className="check-line">
              <input type="checkbox" checked={all} onChange={(e) => choose(shop, e.target.checked)} disabled={busy} />
              รวมฉบับร่างและที่ปิดเกิน 30 วัน
            </label>
          </div>
        )}
        {err && <p className="err">{err}</p>}
        {!data && !err && shops?.length !== 0 && <p className="muted">กำลังโหลด…</p>}
        {(shops?.length === 0 || (data && !coupon)) && (
          <div className="card empty">
            <p>{shops?.length === 0 ? 'ยังไม่มีร้าน' : all ? 'ร้านนี้ยังไม่มีคูปอง' : 'ร้านนี้ยังไม่มีคูปองที่เปิดอยู่ หรือเพิ่งปิดใน 30 วัน'}</p>
          </div>
        )}
        {data && coupon && (
          <>
            <div className="stats">
              <Stat label="รับไปแล้ว" n={total('taken')} />
              <Stat label="ใช้แล้ว" n={total('used')} note={`${pct(total('used'), total('taken'))} ของที่รับ`} />
              <Stat label="รับแล้ว รอมาใช้" n={total('waiting')} />
              <Stat label={`ในนั้นหมดอายุใน ${data.soonDays} วัน`} n={total('soon')} />
              <Stat label="หมดอายุโดยไม่ได้ใช้" n={total('lapsed')} />
            </div>

            <section className="stack-lg">
              <h2>คูปอง</h2>
              <div className="card table-card">
                <table>
                  <thead>
                    <tr>
                      <th>คูปอง</th>
                      <th className="right">รับ / ทั้งหมด</th>
                      <th className="right">ใช้แล้ว</th>
                      <th className="right">รอมาใช้</th>
                      <th className="right">หมดใน {data.soonDays} วัน</th>
                      <th />
                    </tr>
                  </thead>
                  <tbody>
                    {coupons.map((c) => (
                      <tr key={c.id} className={c.id === coupon.id ? 'on' : undefined}>
                        <td>
                          <div className="coupon-cell">
                            <img className="thumb" src={c.imageUrl || noImage} alt="" onError={noImageOnError} />
                            <div>
                              <strong>{c.title}</strong>
                              <p className="muted small">
                                <span className={`pill ${c.phase}`}>{phaseLabel[c.phase]}</span> ถึง {day(c.closesAt)}
                              </p>
                            </div>
                          </div>
                        </td>
                        <td className="num right">
                          {num(c.taken)} / {num(c.capacity)}
                        </td>
                        <td className="num right">
                          {num(c.used)} <span className="muted small">({pct(c.used, c.taken)})</span>
                        </td>
                        <td className="num right">{num(c.waiting)}</td>
                        <td className="num right">{num(c.soon)}</td>
                        <td className="right">
                          <button
                            className="btn ghost small"
                            aria-pressed={c.id === coupon.id}
                            onClick={() => {
                              setPicked(c.id);
                              setShow({ id: c.id });
                            }}
                          >
                            ดูคำค้น
                          </button>
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </section>

            <section className="stack-lg words" ref={wordsAt} tabIndex={-1} aria-label={`คำค้นของ ${coupon.title}`}>
              <div className="head">
                <div>
                  <h2>คำที่ค้นแล้วเจอ “{coupon.title}”</h2>
                  <p className="muted small">
                    ยอด 30 วัน อันดับคือตอนนี้ ลูกค้าแต่ละคนอาจเห็นต่างกันเล็กน้อย เพิ่มคำเองแล้ว {coupon.tags.length} จาก {data.maxTags} คำ
                  </p>
                </div>
                <form
                  className="row"
                  onSubmit={(e) => {
                    e.preventDefault();
                    if (own.trim()) setAdding({ word: own.trim(), coupon: coupon.id });
                  }}
                >
                  <input
                    className="word-input"
                    aria-label="คำที่จะเพิ่ม"
                    placeholder="คำที่ลูกค้าน่าจะพิมพ์"
                    maxLength={30}
                    value={own}
                    onChange={(e) => setOwn(e.target.value)}
                  />
                  <button className="btn" disabled={!own.trim()}>
                    ลองคำนี้
                  </button>
                </form>
              </div>
              {!coupon.searchable && <p className="notice">{hidden(coupon)}</p>}
              <div className="card table-card">
                <table>
                  <thead>
                    <tr>
                      <th>คำ</th>
                      <th className="right">ค้น</th>
                      <th className="right">เปิดคูปองนี้</th>
                      <th className="right">รับสิทธิ์</th>
                      <th className="right">อันดับ</th>
                      <th />
                    </tr>
                  </thead>
                  <tbody>
                    {coupon.words.map((w) => (
                      <tr key={w.word}>
                        <td>
                          {w.word} {w.tag && <span className="pill upcoming">เพิ่มเอง</span>}
                        </td>
                        <td className="num right">{num(w.searches)}</td>
                        <td className="num right">{num(w.opened)}</td>
                        <td className="num right">{num(w.claimed)}</td>
                        <td className="num right">{w.pos ? where(w) : '–'}</td>
                        <td className="right">
                          {w.tag && (
                            <button
                              className="btn danger small"
                              disabled={busy}
                              onClick={() => {
                                if (window.confirm(`เอาคำ “${w.word}” ออกจาก “${coupon.title}”?`)) change(coupon, w.word, true);
                              }}
                            >
                              เอาออก
                            </button>
                          )}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
                {!coupon.words.length && <p className="muted none">ยังไม่มีคำที่คนค้นแล้วเจอคูปองนี้ใน 30 วัน</p>}
              </div>
            </section>

            <section className="stack-lg">
              <div>
                <h2>คำที่คนค้น แต่ไม่เจอคูปองของร้านนี้</h2>
                <p className="muted small">ค้นอย่างน้อย 2 ครั้งใน 30 วัน เพิ่มเฉพาะคำที่ตรงกับคูปองจริง ไม่อย่างนั้นลูกค้าจะเจอสิ่งที่ไม่ได้ค้นหา</p>
              </div>
              <div className="card table-card">
                {likely.length > 0 ? (
                  <table>
                    <thead>
                      <tr>
                        <th>คำที่น่าจะเกี่ยวกับร้าน</th>
                        <th className="right">ค้น</th>
                        <th />
                      </tr>
                    </thead>
                    <tbody>{missedRows(likely)}</tbody>
                  </table>
                ) : (
                  <p className="muted none">ยังไม่พบคำที่น่าจะเกี่ยวกับร้านนี้</p>
                )}
              </div>
              {other.length > 0 && (
                <details open={others} onToggle={(e) => setOthers(e.currentTarget.open)}>
                  <summary>คำอื่นที่คนค้น ({num(other.length)})</summary>
                  <div className="card table-card">
                    <table>
                      <tbody>{missedRows(other)}</tbody>
                    </table>
                  </div>
                </details>
              )}
            </section>
          </>
        )}
        {data && adding && (
          <TryWord
            key={adding.word}
            shop={shop}
            word={adding.word}
            coupons={coupons.filter((c) => c.phase !== 'closed' || c.id === adding.coupon)}
            first={adding.coupon}
            maxTags={data.maxTags}
            busy={busy}
            failed={err}
            add={(c, w) => change(c, w, false)}
            close={() => {
              setErr('');
              setAdding(null);
            }}
            onAuthError={onAuthError}
          />
        )}
      </>
    );
  }
}

const Stat = ({ label, n, note }: { label: string; n: number; note?: string }) => (
  <div className="stat">
    <p className="muted small">{label}</p>
    <p className="v">{num(n)}</p>
    {note && <p className="muted small">{note}</p>}
  </div>
);

// What the word would do, before anything is changed.
function TryWord({
  shop,
  word,
  coupons,
  first,
  maxTags,
  busy,
  failed,
  add,
  close,
  onAuthError,
}: {
  shop: string;
  word: string;
  coupons: ShopCoupon[];
  first: string;
  maxTags: number;
  busy: boolean;
  failed: string;
  add: (c: ShopCoupon, word: string) => void;
  close: () => void;
  onAuthError: (e: unknown) => boolean;
}) {
  const box = useRef<HTMLDialogElement>(null);
  const [id, setId] = useState(first);
  const [got, setGot] = useState<{ id: string; r?: TriedWord; err?: string } | null>(null);
  const c = coupons.find((x) => x.id === id) ?? coupons[0];

  useEffect(() => box.current?.showModal(), []);
  useEffect(() => {
    let on = true;
    api.tryWord(shop, id, word).then(
      (r) => on && setGot({ id, r }),
      (e: Error) => on && !onAuthError(e) && setGot({ id, err: e.message }),
    );
    return () => {
      on = false;
    };
  }, [shop, id, word, onAuthError]);

  const now = got?.id === id ? got : null;
  const r = now?.r;
  const has = !!r && c.tags.includes(r.word);
  const full = !has && c.tags.length >= maxTags;
  return (
    <dialog ref={box} className="card try" aria-labelledby="try-title" onClose={close}>
      <h2 id="try-title">เพิ่มคำ “{word}”</h2>
      <label className="field">
        ให้คูปอง
        <select value={c.id} onChange={(e) => setId(e.target.value)} disabled={busy}>
          {coupons.map((x) => (
            <option key={x.id} value={x.id}>
              {x.title}
            </option>
          ))}
        </select>
      </label>
      {!now && <p className="muted">กำลังลองค้น…</p>}
      {(now?.err || failed) && <p className="err">{now?.err || failed}</p>}
      {r && !r.searchable && <p className="notice">{hidden(c)} เพิ่มคำไว้ก่อนได้</p>}
      {r?.searchable && (
        <>
          <div className="before-after">
            <div>
              <p className="muted small">ตอนนี้</p>
              <strong>{where(r.before)}</strong>
            </div>
            <div>
              <p className="muted small">ถ้าเพิ่มคำนี้</p>
              <strong>{where(r.after)}</strong>
            </div>
          </div>
          {r.top.length > 0 && (
            <div>
              <p className="muted small">ลูกค้าค้น “{r.word}” แล้วจะเห็น</p>
              <ol className="top">
                {r.top.map((t) => (
                  <li key={t.id} className={t.id === c.id ? 'me' : undefined}>
                    {t.title} <span className="muted small">{t.shop}</span>
                  </li>
                ))}
              </ol>
            </div>
          )}
        </>
      )}
      {has && <p className="notice">คูปองนี้มีคำนี้อยู่แล้ว</p>}
      {full && <p className="notice">คูปองนี้มีครบ {maxTags} คำแล้ว เอาคำที่ไม่ค่อยมีคนค้นออกก่อน</p>}
      <div className="row end">
        <button type="button" className="btn ghost" onClick={() => box.current?.close()} disabled={busy}>
          ยกเลิก
        </button>
        <button type="button" className="btn" disabled={busy || !r || has || full} onClick={() => r && add(c, r.word)}>
          เพิ่มคำนี้
        </button>
      </div>
    </dialog>
  );
}
