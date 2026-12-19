// Shops in their free time (apps/api/internal/httpapi/trial.go): how long and
// how many claims they have left, which package fits what they used, and the
// message that offers it. Seven days before the end is the time to send it.
import { useCallback, useEffect, useState, type ReactNode } from 'react';
import { accountLink, api, type Trial } from './api';

interface PageProps {
  notify: (m: string) => void;
  onAuthError: (e: unknown) => boolean;
}

type Group = 'offer' | 'running' | 'ended';
const GROUPS: [Group, string, string][] = [
  ['offer', 'รอเสนอแพ็ก', 'draft'],
  ['running', 'กำลังใช้ฟรี', 'open'],
  ['ended', 'หมดแล้ว', 'closed'],
];
const groupOf = (t: Trial): Group => (t.state === 'ended' ? 'ended' : t.state === 'soon' && !t.offeredAt ? 'offer' : 'running');
/** Shops to send an offer to: the number at the menu. */
export const toOffer = (list: Trial[]) => list.filter((t) => groupOf(t) === 'offer').length;

const num = (n: number) => n.toLocaleString('th-TH');
const fmt = (iso: string) => new Intl.DateTimeFormat('th-TH', { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(iso));
const day = (d: string) =>
  new Date(`${d}T00:00:00Z`).toLocaleDateString('th-TH', { day: 'numeric', month: 'short', year: 'numeric', timeZone: 'UTC' });
const today = () => new Date(Date.now() + 7 * 3600_000).toISOString().slice(0, 10); // Thai time
const left = (t: Trial) =>
  t.daysLeft === null
    ? 'ไม่จำกัดวัน'
    : t.daysLeft < 0
      ? `หมดเมื่อ ${day(t.lastDay!)}`
      : t.daysLeft === 0
        ? 'วันนี้วันสุดท้าย'
        : `เหลือ ${num(t.daysLeft)} วัน`;
const outOfClaims = (t: Trial) => t.cap !== null && t.taken >= t.cap;

/** What the team sends the shop: its own numbers, the package, and no surprise about money. */
function offerText(t: Trial): string {
  const p = t.plan;
  const when = outOfClaims(t)
    ? `ร้าน ${t.shop} ใช้สิทธิ์ฟรี ${num(t.cap!)} สิทธิ์ครบแล้ว`
    : t.daysLeft === null
      ? `สรุปการใช้งาน SLUXPOP ของร้าน ${t.shop}`
      : t.daysLeft < 0
        ? `ช่วงใช้ฟรีของร้าน ${t.shop} ครบเมื่อ ${day(t.lastDay!)}`
        : `ช่วงใช้ฟรีของร้าน ${t.shop} ${t.daysLeft === 0 ? 'ครบวันนี้' : `เหลืออีก ${num(t.daysLeft)} วัน`} (ถึง ${day(t.lastDay!)})`;
  return [
    when,
    `${num(t.days)} วันที่ผ่านมา มีลูกค้ากดรับ ${num(t.claimed)} สิทธิ์ ใช้ที่ร้านแล้ว ${num(t.used)} สิทธิ์`,
    `ถ้าใช้เท่านี้ต่อ จะอยู่ที่ราว ${num(t.monthly)} สิทธิ์ต่อเดือน`,
    p
      ? `แพ็กที่เหมาะกับร้านคือ ${p.name} ฿${num(p.price)} ต่อเดือน (ยังไม่รวม VAT) ได้ ${num(p.quota)} สิทธิ์`
      : 'ยอดนี้มากกว่าแพ็กมาตรฐาน ทีมงานจะเสนอราคาให้',
    ...(p && p.total > p.price ? [`รวมส่วนที่เกินโควตาแล้วราว ฿${num(Math.round(p.total))} ต่อเดือน`] : []),
    `ดูยอดใช้ทั้งหมดที่ ${accountLink()}`,
    'ไม่มีการเก็บเงินจนกว่าร้านจะเลือกแพ็ก อยากใช้ต่อ ตอบกลับข้อความนี้ได้เลย',
  ].join('\n');
}

export function Trials({ canEdit, changed, notify, onAuthError }: { canEdit: boolean; changed: () => void } & PageProps) {
  const [list, setList] = useState<Trial[] | null>(null);
  const [group, setGroup] = useState<Group | ''>('');
  const [chosen, setChosen] = useState('');
  const [err, setErr] = useState('');

  const load = useCallback(async () => {
    try {
      setList(await api.trials());
      setErr('');
    } catch (e) {
      if (!onAuthError(e)) setErr((e as Error).message);
    }
  }, [onAuthError]);
  useEffect(() => {
    load();
  }, [load]);

  // On a phone the details are below the list: go there.
  function choose(id: string) {
    setChosen(id);
    if (window.matchMedia('(max-width: 900px)').matches)
      requestAnimationFrame(() => document.querySelector('.desk-one')?.scrollIntoView({ block: 'start' }));
  }

  const shown = (list ?? [])
    .filter((t) => !group || groupOf(t) === group)
    .sort(
      (a, b) =>
        Number(groupOf(b) === 'offer') - Number(groupOf(a) === 'offer') || Number(groupOf(a) === 'ended') - Number(groupOf(b) === 'ended'),
    );
  const one = shown.find((t) => t.shopId === chosen) ?? shown[0];
  return (
    <main className="page">
      <div className="head">
        <div>
          <h1>ช่วงใช้ฟรี</h1>
          <p className="muted small">ร้านที่เหลือไม่เกิน 7 วัน หรือใช้สิทธิ์ไปแล้ว 80% จะขึ้นที่รอเสนอแพ็ก พร้อมแพ็กที่เหมาะจากยอดใช้จริง</p>
        </div>
      </div>
      {err && (
        <p className="err" role="alert">
          {err}
        </p>
      )}
      {!list && !err && <p className="muted">กำลังโหลด…</p>}
      {list?.length === 0 && (
        <div className="card empty">
          <h2>ยังไม่มีร้านในช่วงใช้ฟรี</h2>
          <p className="muted">ร้านที่อนุมัติจากหน้าใบสมัครจะมาอยู่ที่นี่ นับวันตั้งแต่วันที่อนุมัติ</p>
        </div>
      )}
      {!!list?.length && (
        <>
          <div className="card campaign-filters">
            <div className="chips" role="group" aria-label="สถานะ">
              <button type="button" aria-pressed={!group} onClick={() => setGroup('')}>
                ทั้งหมด <span>{num(list.length)}</span>
              </button>
              {GROUPS.map(([k, label]) => (
                <button key={k} type="button" aria-pressed={group === k} onClick={() => setGroup(k)}>
                  {label} <span>{num(list.filter((t) => groupOf(t) === k).length)}</span>
                </button>
              ))}
            </div>
          </div>
          {!one ? (
            <div className="card empty">
              <h2>ไม่มีร้านในสถานะนี้</h2>
              <p className="muted">เลือกสถานะอื่นด้านบนเพื่อดูร้านที่เหลือ</p>
            </div>
          ) : (
            <div className="desk">
              <ul className="desk-list" aria-label="ร้านในช่วงใช้ฟรี">
                {shown.map((t) => (
                  <li key={t.shopId}>
                    <button type="button" aria-current={t === one ? 'true' : undefined} onClick={() => choose(t.shopId)}>
                      <b>{t.shop}</b>
                      <Pill t={t} />
                      <span className="muted small">
                        {left(t)} · ใช้ {num(t.taken)}
                        {t.cap !== null && ` จาก ${num(t.cap)}`} สิทธิ์
                      </span>
                    </button>
                  </li>
                ))}
              </ul>
              <One
                key={`${one.shopId} ${one.lastDay} ${one.cap}`}
                t={one}
                canEdit={canEdit}
                notify={notify}
                onAuthError={onAuthError}
                done={async (msg) => {
                  notify(msg);
                  changed();
                  await load();
                }}
              />
            </div>
          )}
        </>
      )}
    </main>
  );
}

const Pill = ({ t }: { t: Trial }) => {
  const g = GROUPS.find(([k]) => k === groupOf(t))!;
  return <span className={`pill ${g[2]}`}>{g[1]}</span>;
};

function One({
  t,
  canEdit,
  done,
  notify,
  onAuthError,
}: {
  t: Trial;
  canEdit: boolean;
  done: (msg: string) => Promise<void>;
} & PageProps) {
  const [last, setLast] = useState(t.lastDay ?? '');
  const [cap, setCap] = useState(t.cap === null ? '' : String(t.cap));
  const [lifting, setLifting] = useState(false);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState('');

  const advised = t.days > 0;
  const text = advised ? offerText(t) : '';
  const newLast = last && last !== t.lastDay ? last : undefined;
  const newCap = cap !== '' && Number(cap) !== t.cap ? Number(cap) : undefined;

  async function save(body: Parameters<typeof api.updateWorkspace>[1], msg: string) {
    setErr('');
    setBusy(true);
    try {
      await api.updateWorkspace(t.shopId, body);
      await done(msg);
    } catch (e) {
      if (!onAuthError(e)) setErr((e as Error).message);
    } finally {
      setBusy(false);
    }
  }
  async function copy() {
    try {
      await navigator.clipboard.writeText(text);
      notify('คัดลอกข้อความแล้ว');
    } catch {
      window.prompt('คัดลอกข้อความนี้', text);
    }
  }

  const time: [string, ReactNode][] = [
    ...(t.startedAt ? [['อนุมัติเมื่อ', fmt(t.startedAt)] as [string, ReactNode]] : []),
    ['วันสุดท้าย', t.lastDay ? `${day(t.lastDay)} (${left(t)})` : 'ไม่จำกัดวัน'],
    ['สิทธิ์ฟรี', t.cap === null ? `ใช้ ${num(t.taken)} ไม่จำกัด` : `ใช้ ${num(t.taken)} จาก ${num(t.cap)}`],
    ...(t.offeredAt ? [['ติดต่อร้านเมื่อ', fmt(t.offeredAt)] as [string, ReactNode]] : []),
  ];
  const use: [string, ReactNode][] = [
    ['กดรับ', `${num(t.claimed)} สิทธิ์ ใน ${num(t.days)} วัน`],
    ['ใช้ที่ร้านแล้ว', `${num(t.used)} (${Math.round((t.used / Math.max(t.claimed, 1)) * 100)}%)`],
    ['ต่อเดือน', `ราว ${num(t.monthly)} สิทธิ์`],
    ['แพ็กที่เหมาะ', t.plan ? <b>{`${t.plan.name} ฿${num(t.plan.price)}`}</b> : 'มากกว่าแพ็กมาตรฐาน คุยราคาเอง'],
    ...(t.plan && t.plan.total > t.plan.price
      ? [['รวมส่วนเกิน', `ราว ฿${num(Math.round(t.plan.total))} ต่อเดือน`] as [string, ReactNode]]
      : []),
  ];

  return (
    <section className="card form desk-one" aria-label={t.shop}>
      <div className="head">
        <h2>{t.shop}</h2>
        <Pill t={t} />
      </div>
      <div className="desk-cols">
        <Facts title="ช่วงใช้ฟรี" rows={time} />
        {advised ? (
          <Facts title="ยอดใช้จริง" rows={use} />
        ) : (
          <div className="stack-lg">
            <h3>ยอดใช้จริง</h3>
            <p className="muted">ยังไม่มีลูกค้ากดรับคูปอง เช็กว่าร้านเปิดคูปองแรกแล้วหรือยัง</p>
          </div>
        )}
      </div>
      {!advised && canEdit && groupOf(t) === 'offer' && (
        <div className="row">
          <button type="button" className="btn" disabled={busy} onClick={() => save({ trialOffered: true }, `บันทึกว่าติดต่อ ${t.shop} แล้ว`)}>
            บันทึกว่าติดต่อร้านแล้ว
          </button>
        </div>
      )}
      {advised && t.days < 7 && <p className="notice">มียอดใช้แค่ {num(t.days)} วัน ตัวเลขต่อเดือนยังคลาดเคลื่อนได้มาก</p>}

      {advised && (
        <>
          <label className="field">
            <span>
              ข้อความเสนอแพ็ก <span className="hint">ส่งให้ร้านทาง LINE ระบบยังไม่ส่งให้เอง</span>
            </span>
            <textarea readOnly value={text} rows={8} onFocus={(e) => e.target.select()} />
          </label>
          <div className="row">
            <button type="button" className="btn" onClick={copy}>
              คัดลอกข้อความ
            </button>
            {canEdit && !t.offeredAt && (
              <button
                type="button"
                className="btn ghost"
                disabled={busy}
                onClick={() => save({ trialOffered: true }, `บันทึกว่าเสนอแพ็กให้ ${t.shop} แล้ว`)}
              >
                บันทึกว่าเสนอแล้ว
              </button>
            )}
          </div>
        </>
      )}

      {canEdit && (
        <>
          <h3>ปรับช่วงใช้ฟรี</h3>
          <div className="desk-cols">
            <label className="field">
              วันสุดท้าย
              <input type="date" min={today()} value={last} onChange={(e) => setLast(e.target.value)} />
            </label>
            <label className="field">
              สิทธิ์ฟรีทั้งหมด
              <input type="number" inputMode="numeric" min={0} value={cap} onChange={(e) => setCap(e.target.value)} />
            </label>
          </div>
        </>
      )}
      {err && (
        <p className="err" role="alert">
          {err}
        </p>
      )}
      {canEdit && (
        <div className="row">
          {lifting ? (
            <>
              <button type="button" className="btn" disabled={busy} onClick={() => save({ noCap: true }, `เปิดให้ ${t.shop} ใช้ไม่จำกัดแล้ว`)}>
                {busy ? 'กำลังบันทึก…' : 'ยืนยันเปิดไม่จำกัด'}
              </button>
              <button type="button" className="btn ghost" onClick={() => setLifting(false)}>
                ยกเลิก
              </button>
              <span className="muted small">ร้านแจกได้ไม่จำกัดวันและสิทธิ์ และออกจากหน้านี้</span>
            </>
          ) : (
            <>
              <button
                type="button"
                className="btn"
                disabled={busy || (newLast === undefined && newCap === undefined)}
                onClick={() => save({ trialLastDay: newLast, claimCap: newCap }, 'บันทึกช่วงใช้ฟรีแล้ว')}
              >
                บันทึก
              </button>
              <button type="button" className="btn ghost" disabled={busy} onClick={() => setLifting(true)}>
                เปิดไม่จำกัด
              </button>
            </>
          )}
        </div>
      )}
    </section>
  );
}

const Facts = ({ title, rows }: { title: string; rows: [string, ReactNode][] }) => (
  <div className="stack-lg">
    <h3>{title}</h3>
    <dl className="desk-facts">
      {rows.map(([k, v]) => (
        <div key={k}>
          <dt>{k}</dt>
          <dd>{v}</dd>
        </div>
      ))}
    </dl>
  </div>
);
