import { useEffect, useState } from 'react';
import {
  addDays,
  clock,
  dash,
  dayList,
  eta,
  fmtDay,
  num,
  pc,
  thaiDay,
  type CampaignDetail,
  type Coupon,
  type FeedEvent,
  type Now,
  type Source,
  type Word,
  type WordDetail,
} from './data';
import { Badge, Bars, Change, DayBars, Detail, Mark, needs, Pic, Steps } from './parts';

export const sourceName: Record<Source, string> = {
  banner: 'แบนเนอร์หน้าแรก',
  shelf: 'ชั้นวางหน้าแรก',
  search: 'ค้นหา',
  near: 'ใกล้ฉัน',
  shop: 'หน้าร้าน',
  link: 'ลิงก์ใน LINE',
  '': 'ไม่ทราบที่มา',
};

const eventText = (e: FeedEvent) =>
  ({
    claim: `รับสิทธิ์ ${e.title}`,
    used: `ใช้สิทธิ์ที่ร้าน ${e.shop}`,
    search: `ค้นหา “${e.word}”`,
    miss: `ค้นหา “${e.word}” ยังไม่มีคูปอง`,
  })[e.kind];

type Open = { coupon: string } | { word: Word; miss: boolean } | null;

export function NowView({ data }: { data: Now }) {
  const [open, setOpen] = useState<Open>(null);
  const [first, ...rest] = data.coupons;
  const alerts = data.coupons
    .filter((c) => c.state !== 'ok')
    .sort((a, b) => Number(b.state === 'ending') - Number(a.state === 'ending'))
    .slice(0, 3);
  const span = data.span === 'hour' ? '1 ชม. ล่าสุด' : 'วันนี้';
  const opened = open && 'coupon' in open ? data.coupons.find((c) => c.id === open.coupon) : undefined;

  const words = (list: Word[], miss: boolean) =>
    list.length ? (
      <ol>
        {list.map((w) => (
          <li key={w.word}>
            <button type="button" className="r" onClick={() => setOpen({ word: w, miss })}>
              <span className="name one">{w.word}</span>
              <span className={`n${miss ? ' yel' : ''}`}>{num(w.n)}</span>
            </button>
          </li>
        ))}
      </ol>
    ) : (
      <p className="note quiet">วันนี้ยังไม่มี</p>
    );

  return (
    <main className="view v-now">
      <ol className={`todo n${alerts.length}`} aria-label="เรื่องที่ต้องดู">
        {alerts.map((c) => {
          const z = needs(c);
          return (
            <li key={c.id} className={z.k === 'red' ? 'urgent' : undefined}>
              <button type="button" className="r" onClick={() => setOpen({ coupon: c.id })}>
                <span>
                  <span className="note one">
                    {c.shop}: {c.title}
                  </span>
                  <span className={`what ${z.k === 'yel' ? 'yel' : ''}`}>
                    <Mark k={z.k} />
                    {z.what}
                  </span>
                  <span className="note one">{z.so}</span>
                </span>
              </button>
            </li>
          );
        })}
        {!alerts.length && (
          <li className="calm">
            {first ? (
              <span className="what ok">
                <Mark k="ok" />
                ทุกคูปองปกติ ตอนนี้ไม่มีเรื่องด่วน
              </span>
            ) : (
              <span className="what">ตอนนี้ไม่มีคูปองที่เปิดอยู่</span>
            )}
          </li>
        )}
      </ol>

      <div className="lead">
        {first ? <Stage c={first} open={() => setOpen({ coupon: first.id })} /> : <div className="stage none" />}
        <section className="next box">
          <div className="top">
            <h2>{first?.claims ? 'อันดับถัดไปวันนี้' : 'วันนี้ยังไม่มีคนรับสิทธิ์'}</h2>
            <span className="note">คนรับสิทธิ์</span>
          </div>
          <ol>
            {rest.slice(0, 4).map((c, i) => (
              <li key={c.id}>
                <button type="button" className="r" onClick={() => setOpen({ coupon: c.id })}>
                  <span className="pos">{c.claims ? i + 2 : '–'}</span>
                  <Pic src={c.imageUrl} />
                  <span>
                    <span className="name two">{c.title}</span>
                    <span className="note one">
                      {c.shop}, เหลือ {num(c.left)}
                    </span>
                  </span>
                  <span className="n">
                    {num(c.claims)}
                    <small>
                      <Badge c={c} />
                    </small>
                  </span>
                </button>
              </li>
            ))}
          </ol>
        </section>
      </div>

      <div className="foot plain">
        <section>
          <div className="top">
            <h2>เพิ่งเกิดขึ้น</h2>
          </div>
          {data.feed.length ? (
            <ol className="feed">
              {data.feed.slice(0, 4).map((e, i) => (
                <li key={`${e.at}${e.kind}${i}`}>
                  <time dateTime={e.at}>{clock(Date.parse(e.at))}</time>
                  <span>{eventText(e)}</span>
                </li>
              ))}
            </ol>
          ) : (
            <p className="note quiet">ยังไม่มีความเคลื่อนไหวใน 12 ชั่วโมงที่ผ่านมา</p>
          )}
        </section>
        <section>
          <div className="top">
            <h2>คนกำลังค้นหา</h2>
            <span className="note">{span}</span>
          </div>
          {words(data.words, false)}
        </section>
        <section>
          <div className="top">
            <h2>อยากได้ แต่ยังไม่มีคูปอง</h2>
            <span className="note">{span}</span>
          </div>
          {words(data.missing, true)}
        </section>
      </div>

      {opened && <CouponDetail key={opened.id} c={opened} close={() => setOpen(null)} />}
      {open && 'word' in open && (
        <WordInfo key={open.word.word} w={open.word} miss={open.miss} span={data.span} close={() => setOpen(null)} />
      )}
    </main>
  );
}

function Stage({ c, open }: { c: Coupon; open: () => void }) {
  const z = needs(c);
  return (
    <button type="button" className="stage" onClick={open}>
      <Pic src={c.imageUrl} />
      <span className="say1">
        <span>
          <span className="note">{c.claims ? 'อันดับ 1 วันนี้' : 'คูปองที่เปิดอยู่'}</span>
          <span className="h1 two">{c.title}</span>
          <span className="note one">{c.shop}</span>
        </span>
        <span>
          <span className="big">{num(c.claims)}</span>
          <br />
          คนรับสิทธิ์วันนี้
        </span>
        <span className="pair">
          <span>
            <strong>{num(c.used)}</strong>ใช้จริงวันนี้
          </span>
          <span>
            <strong className={z.k === 'red' ? 'red' : undefined}>{num(c.left)}</strong>สิทธิ์ที่เหลือ
          </span>
        </span>
        <span className={z.k}>
          <span className="meter">
            <i style={{ width: `${pc(c.capacity - c.left, c.capacity)}%` }} />
          </span>
          <Mark k={z.k} />
          {c.state === 'ok' && c.hour > 0 ? `ปกติ พออีกประมาณ ${eta(c)}` : z.what}
        </span>
      </span>
    </button>
  );
}

function CouponDetail({ c, close }: { c: Coupon; close: () => void }) {
  const [more, setMore] = useState<CampaignDetail | null>(null);
  const [err, setErr] = useState('');
  useEffect(() => {
    dash.campaign(c.id).then(setMore, (e: Error) => setErr(e.message));
  }, [c.id]);
  const today = more ? thaiDay(Date.parse(more.now)) : '';
  const from = more ? addDays(today, -13) : '';
  const by = (Object.entries(c.by) as [Source, number][]).sort((a, b) => b[1] - a[1]);
  return (
    <Detail title={c.title} lead={`${c.shop}, ข้อมูลวันนี้`} close={close}>
      <p className="tell">
        เหลือ {num(c.left)} จาก {num(c.capacity)} สิทธิ์
        {c.left > 0 && c.hour > 0 && ` ถ้ารับเร็วเท่าชั่วโมงล่าสุด (${num(c.hour)} สิทธิ์) จะหมดในอีกประมาณ ${eta(c)}`}
      </p>
      {c.state !== 'ok' && c.state !== 'ending' && (
        <p className="tell">
          <Badge c={c} />: {needs(c).what} {needs(c).so}
        </p>
      )}
      <h3>วันนี้คนหลุดตรงไหน</h3>
      <Bars
        rows={[
          { name: 'เปิดดู', n: c.views },
          { name: 'รับสิทธิ์', n: c.claims },
          { name: 'ใช้จริงที่ร้าน', n: c.used },
        ]}
      />
      {by.length > 0 && (
        <>
          <h3>รับสิทธิ์มาจากตรงไหน</h3>
          <Bars rows={by.map(([s, n]) => ({ name: sourceName[s], n }))} />
        </>
      )}
      <h3>ใช้จริงต่อวัน</h3>
      {more ? (
        <>
          <DayBars days={dayList(from, today).map((day) => ({ day, n: more.days[day]?.[1] ?? 0 }))} />
          <div className="ends">
            <span>{fmtDay(from)}</span>
            <span>วันนี้</span>
          </div>
          {more.words.length > 0 && (
            <>
              <h3>คำค้นที่พามา (30 วัน)</h3>
              <Bars rows={more.words.map((w) => ({ name: w.word, n: w.n }))} />
            </>
          )}
        </>
      ) : (
        <p className="note">{err || 'กำลังโหลด…'}</p>
      )}
    </Detail>
  );
}

function WordInfo({ w, miss, span, close }: { w: Word; miss: boolean; span: Now['span']; close: () => void }) {
  const [d, setD] = useState<WordDetail | null>(null);
  const [err, setErr] = useState('');
  useEffect(() => {
    dash.word(w.word).then(setD, (e: Error) => setErr(e.message));
  }, [w.word]);
  const lead =
    span === 'hour' ? (
      <>
        ค้น {num(w.n)} ครั้งใน 1 ชั่วโมงล่าสุด, ชั่วโมงก่อนหน้า {num(w.was)} ครั้ง{' '}
        {w.was > 0 && <Change now={w.n} was={w.was} />}
      </>
    ) : (
      `ค้น ${num(w.n)} ครั้งวันนี้`
    );
  return (
    <Detail title={`“${w.word}”`} lead={lead} close={close}>
      {!d && <p className="note">{err || 'กำลังโหลด…'}</p>}
      {d && miss && (
        <p className="tell">
          <span className="yel">ยังไม่มีคูปองที่ตรง</span> วันนี้มีคนค้นคำนี้ {num(d.today)} ครั้ง อาจเป็นโอกาสชวนร้านแนวนี้มาลงคูปอง
        </p>
      )}
      {d && !miss && (
        <>
          <h3>วันนี้ค้นแล้วทำอะไรต่อ</h3>
          <Steps
            rows={[
              ['ค้นหา', d.today],
              ['เปิดดูคูปอง', d.opened],
              ['รับสิทธิ์', d.claimed],
            ]}
          />
        </>
      )}
      {d && d.coupons.length > 0 && (
        <>
          <h3>เปิดดูคูปองไหน</h3>
          <Bars rows={d.coupons.map((x) => ({ name: x.title, n: x.n }))} />
        </>
      )}
      {d && miss && d.next.length > 0 && (
        <>
          <h3>ไม่เจอแล้วค้นอะไรต่อ (30 วัน)</h3>
          <Bars rows={d.next.map((x) => ({ name: x.title, n: x.n }))} />
        </>
      )}
    </Detail>
  );
}
