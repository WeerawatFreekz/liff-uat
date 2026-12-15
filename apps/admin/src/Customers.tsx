// Customer care: find a customer (a phone number's wallet, in LINE and/or on
// the web) by phone, LINE user ID or name, see their coupons, and help them. Changes ask for the admin's own
// 6-digit code and a reason, both kept in the history (customers.go).
import { useState, type FormEvent } from 'react';
import { api, can, type CareAction, type Customer, type CustomerClaim, type CustomerDetail, type Me, type RedeemEvent } from './api';
import { eventBy } from './redeemHow';
import { Confirm } from './Users';

const fmt = (iso: string) =>
  new Intl.DateTimeFormat('th-TH', {
    dateStyle: 'medium',
    timeStyle: 'short',
  }).format(new Date(iso));

const ACTIONS: Record<CareAction, { title: string; text: string; danger?: boolean }> = {
  'phone-reset': {
    title: 'ให้ยืนยันเบอร์ใหม่',
    text: 'ลบเบอร์ที่ยืนยันไว้ ลูกค้าออกจากระบบทุกเครื่อง ใช้เมื่อลูกค้าเปลี่ยนเบอร์หรือเบอร์เดิมไม่ใช่ของเขาแล้ว ถ้ากระเป๋านี้ผูกกับ LINE เมื่อลูกค้ายืนยันเบอร์ใหม่ใน LINE คูปองเดิมจะย้ายไปอยู่กับเบอร์ใหม่ ถ้าใช้บนเว็บอย่างเดียว (ไม่ได้ผูก LINE) ลูกค้าจะเข้ากระเป๋านี้ไม่ได้อีก',
  },
  block: {
    title: 'ระงับบัญชี',
    text: 'ลูกค้าออกจากระบบทุกเครื่องทันที และเข้าแอปไม่ได้จนกว่าจะปลดระงับ ใช้กับบัญชีที่ทุจริตหรือถูกขโมย',
    danger: true,
  },
  unblock: { title: 'ปลดระงับ', text: 'ลูกค้าเข้าแอปได้ตามปกติอีกครั้ง' },
  delete: {
    title: 'ลบข้อมูลลูกค้า',
    text: 'ลบชื่อ รูป LINE user ID เบอร์โทร และความยินยอมทั้งหมด ย้อนกลับไม่ได้ ประวัติคูปองยังอยู่แบบไม่มีชื่อ เพื่อให้ยอดของร้านตรง ถ้าลูกค้าเปิดแอปอีกครั้งจะเป็นลูกค้าใหม่ ใช้เมื่อลูกค้าขอลบข้อมูลตาม PDPA',
    danger: true,
  },
};

const HISTORY: Record<string, string> = {
  customer_view: 'เปิดดูข้อมูล',
  customer_phone_view: 'ดูเบอร์เต็ม',
  customer_otp_unlock: 'ปลดล็อก OTP',
  customer_logout: 'ออกจากระบบทุกเครื่อง',
  customer_line_moved: 'ผูก LINE กับเบอร์นี้ (ย้ายมาจากกระเป๋าอื่น)',
  customer_phone_reset: 'ให้ยืนยันเบอร์ใหม่',
  customer_block: 'ระงับบัญชี',
  customer_unblock: 'ปลดระงับ',
  customer_delete: 'ลบข้อมูลลูกค้า',
  customer_claim_restore: 'คืนคูปองที่ใช้แล้ว',
  customer_birth_date: 'แก้วันเกิด',
};

function claimLabel(c: CustomerClaim) {
  if (c.status === 'full') return { pill: 'full', label: 'สิทธิ์เต็ม' };
  if (c.status === 'rejected') return { pill: 'closed', label: 'ไม่ได้รับสิทธิ์' };
  if (c.state === 'used') return { pill: 'draft', label: 'ใช้แล้ว' };
  if (c.state === 'expired') return { pill: 'closed', label: c.timedOut ? 'หมดเวลา' : 'หมดอายุ' };
  return { pill: 'open', label: 'พร้อมใช้' };
}

function status(c: Customer) {
  if (c.deletedAt) return { pill: 'closed', label: 'ลบข้อมูลแล้ว' };
  if (c.blockedAt) return { pill: 'full', label: 'ระงับอยู่' };
  return { pill: 'open', label: 'ใช้งานได้' };
}

/** Confirm with the admin's code, plus why: the reason goes to the history. */
function CareConfirm({
  title,
  text,
  danger,
  run,
  cancel,
}: {
  title: string;
  text: string;
  danger?: boolean;
  run: (code: string, reason: string) => Promise<void>;
  cancel: () => void;
}) {
  const [reason, setReason] = useState('');
  return (
    <div className="subform">
      <label className="field">
        เหตุผล (เก็บในประวัติ เช่น เลขเคส หรือสิ่งที่ลูกค้าแจ้ง)
        <input value={reason} maxLength={300} onChange={(e) => setReason(e.target.value)} required />
      </label>
      <Confirm title={title} text={text} danger={danger} cancel={cancel} run={(code) => run(code, reason)} />
    </div>
  );
}

/** What this account may do for a customer (the API checks it again). */
type May = { phone: boolean; manage: boolean; delete: boolean };

export function Customers({ me, notify, onAuthError }: { me: Me; notify: (m: string) => void; onAuthError: (e: unknown) => boolean }) {
  const may: May = { phone: can(me, 'customers.phone'), manage: can(me, 'customers.manage'), delete: can(me, 'customers.delete') };
  const [q, setQ] = useState('');
  const [found, setFound] = useState<{
    customers: Customer[];
    more: boolean;
  } | null>(null);
  const [err, setErr] = useState('');
  const [busy, setBusy] = useState(false);
  const [open, setOpen] = useState<CustomerDetail | null>(null);

  const fail = (e: unknown) => {
    if (!onAuthError(e)) setErr((e as Error).message);
  };

  async function search(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setErr('');
    setOpen(null);
    try {
      const r = await api.customers(q.trim());
      setFound(r);
      if (r.customers.length === 1) setOpen(await api.customer(r.customers[0].id));
    } catch (x) {
      fail(x);
    }
    setBusy(false);
  }

  async function show(id: string) {
    setErr('');
    try {
      setOpen(await api.customer(id));
    } catch (x) {
      fail(x);
    }
  }

  return (
    <main className="page">
      <div className="head">
        <div>
          <h1>ค้นหาลูกค้า</h1>
          <p className="muted small">
            ค้นจากเบอร์มือถือ, LINE user ID หรือชื่อ LINE แล้วดูคูปองที่ลูกค้ารับและใช้ไป การแก้ไขต้องใส่รหัส 6 หลักของคุณและเหตุผล ทุกครั้ง
            รวมถึงการค้นหาและการเปิดดูจะถูกเก็บในประวัติ
          </p>
        </div>
      </div>
      <form className="card form" onSubmit={search} role="search">
        <div className="row" style={{ alignItems: 'flex-end' }}>
          <label className="field" style={{ flex: 1, minWidth: 220 }}>
            เบอร์มือถือ, LINE user ID หรือชื่อ
            <input value={q} onChange={(e) => setQ(e.target.value)} placeholder="0812345678 หรือ U1234… หรือชื่อ" autoComplete="off" />
          </label>
          <button className="btn" disabled={busy || q.trim().length < 2}>
            {busy ? 'กำลังค้นหา…' : 'ค้นหา'}
          </button>
        </div>
      </form>
      {err && (
        <p className="err" role="alert">
          {err}
        </p>
      )}
      {found && !open && (
        <section className="card table-card">
          {found.customers.length === 0 ? (
            <p className="none muted">ไม่พบลูกค้า (เบอร์ต้องเป็นเบอร์ที่ลูกค้ายืนยันด้วย OTP แล้ว)</p>
          ) : (
            <table>
              <thead>
                <tr>
                  <th>ลูกค้า</th>
                  <th>เบอร์</th>
                  <th>LINE user ID</th>
                  <th>คูปอง (ใช้แล้ว)</th>
                  <th>สถานะ</th>
                </tr>
              </thead>
              <tbody>
                {found.customers.map((c) => {
                  const st = status(c);
                  return (
                    <tr key={c.id}>
                      <td>
                        <button className="expand" onClick={() => show(c.id)}>
                          {c.name || '(ไม่มีชื่อ)'}
                        </button>
                      </td>
                      <td>{c.phone || '–'}</td>
                      <td>{c.lineId || '–'}</td>
                      <td>
                        {c.coupons} ({c.used})
                      </td>
                      <td>
                        <span className={`pill ${st.pill}`}>{st.label}</span>
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          )}
          {found.more && <p className="none muted small">แสดง 20 คนแรก พิมพ์ให้ละเอียดขึ้นเพื่อหาคนที่ต้องการ</p>}
        </section>
      )}
      {open && (
        <Detail
          key={open.id}
          c={open}
          may={may}
          back={found && found.customers.length > 1 ? () => setOpen(null) : null}
          set={setOpen}
          notify={notify}
          fail={fail}
        />
      )}
    </main>
  );
}

function Detail({
  c,
  may,
  back,
  set,
  notify,
  fail,
}: {
  c: CustomerDetail;
  may: May;
  back: (() => void) | null;
  set: (c: CustomerDetail) => void;
  notify: (m: string) => void;
  fail: (e: unknown) => void;
}) {
  const [doing, setDoing] = useState<CareAction | null>(null);
  const [restoring, setRestoring] = useState<string | null>(null);
  const [phone, setPhone] = useState('');
  // Correcting the birth date: the new date while the form is open.
  const [birth, setBirth] = useState<string | null>(null);
  const [events, setEvents] = useState<Record<string, RedeemEvent[]>>({});
  const [filter, setFilter] = useState<'all' | 'used' | 'ready'>('all');
  const st = status(c);
  const deleted = !!c.deletedAt;
  const fullName = [c.firstName, c.lastName].filter(Boolean).join(' ');
  const actions: CareAction[] = deleted
    ? []
    : [
        may.manage && c.phoneVerifiedAt ? 'phone-reset' : null,
        may.manage ? (c.blockedAt ? 'unblock' : 'block') : null,
        may.delete ? 'delete' : null,
      ].filter((a): a is CareAction => a !== null);
  const claims = c.claims.filter((x) => filter === 'all' || (filter === 'used' ? x.state === 'used' : x.state === 'ready'));

  async function history(x: CustomerClaim) {
    if (events[x.claimId]) {
      const { [x.claimId]: _, ...rest } = events;
      setEvents(rest);
      return;
    }
    try {
      setEvents({
        ...events,
        [x.claimId]: await api.redeemEvents(x.workspaceId, x.claimId),
      });
    } catch (e) {
      fail(e);
    }
  }

  return (
    <>
      {back && (
        <button className="btn ghost small" onClick={back}>
          ‹ กลับไปผลการค้นหา
        </button>
      )}
      <section className="card form">
        <div className="row" style={{ alignItems: 'center' }}>
          {c.picture ? <img src={c.picture} alt="" width={56} height={56} style={{ borderRadius: '50%' }} /> : null}
          <div style={{ flex: 1, minWidth: 0 }}>
            <div className="row">
              <span className={`pill ${st.pill}`}>{st.label}</span>
              <span className="title">{c.name || fullName || '(ไม่มีชื่อ)'}</span>
            </div>
            <p className="muted small" style={{ overflowWrap: 'anywhere' }}>
              LINE user ID: {c.lineId || 'ไม่ได้ผูก (ใช้บนเว็บ)'}
              {c.lineId && c.lineFriend !== null && ` · ${c.lineFriend ? 'เป็นเพื่อนกับ LINE OA' : 'ยังไม่เป็นเพื่อนกับ LINE OA'}`}
            </p>
          </div>
        </div>
        <dl className="grid2 small care-facts">
          <div>
            <dt className="muted">เบอร์มือถือ</dt>
            <dd>
              {phone || c.phone || 'ยังไม่ได้ยืนยัน'}{' '}
              {c.phone && !phone && may.phone && (
                <button
                  className="btn ghost small"
                  onClick={async () => {
                    try {
                      setPhone((await api.customerPhone(c.id)).phone);
                    } catch (e) {
                      fail(e);
                    }
                  }}
                >
                  แสดงเบอร์เต็ม
                </button>
              )}
              {c.phoneVerifiedAt && <span className="muted"> (ยืนยัน {fmt(c.phoneVerifiedAt)})</span>}
            </dd>
          </div>
          <div>
            <dt className="muted">ช่องทางที่เข้าใช้</dt>
            <dd className="row" style={{ gap: 6, flexWrap: 'wrap' }}>
              {c.lineSeenAt && (
                <span className="pill" title={`เข้าผ่าน LINE ล่าสุด ${fmt(c.lineSeenAt)}`}>
                  LINE{c.joinedVia === 'line' ? ' · เข้าครั้งแรก' : ''}
                </span>
              )}
              {c.webSeenAt && (
                <span className="pill" title={`เข้าผ่านเว็บล่าสุด ${fmt(c.webSeenAt)}`}>
                  Web{c.joinedVia === 'web' ? ' · เข้าครั้งแรก' : ''}
                </span>
              )}
              {!c.lineSeenAt && !c.webSeenAt && '–'}
            </dd>
          </div>
          <div>
            <dt className="muted">ชื่อ-นามสกุล / วันเกิด</dt>
            <dd>
              {fullName || '–'} /{' '}
              {c.birthDate ? new Intl.DateTimeFormat('th-TH', { dateStyle: 'medium' }).format(new Date(c.birthDate)) : '–'}
              {!c.profileAt && !deleted && <span className="muted"> (ยังไม่กรอก)</span>}
              {c.birthDate && !deleted && birth === null && may.manage && (
                <>
                  {' '}
                  <button className="btn ghost small" onClick={() => setBirth(c.birthDate ?? '')}>
                    แก้วันเกิด
                  </button>
                </>
              )}
            </dd>
          </div>
          {birth !== null && (
            <div className="subform">
              <label className="field">
                วันเกิดที่ถูกต้อง
                <input
                  type="date"
                  value={birth}
                  max={new Date().toISOString().slice(0, 10)}
                  min="1900-01-01"
                  onChange={(e) => setBirth(e.target.value)}
                />
              </label>
              <p className="muted small">ลูกค้าแก้วันเกิดเองไม่ได้ แก้ที่นี่เมื่อลูกค้าแจ้งว่ากรอกผิด และตรวจกับบัตรหรือหลักฐานแล้ว</p>
              <CareConfirm
                title="แก้วันเกิด"
                text="บันทึกวันเกิดใหม่ให้ลูกค้า? ประวัติจะเก็บว่าใครแก้และเหตุผล"
                cancel={() => setBirth(null)}
                run={async (code, reason) => {
                  set(await api.customerBirthDate(c.id, birth, code, reason));
                  notify('แก้วันเกิดแล้ว');
                  setBirth(null);
                }}
              />
            </div>
          )}
          <div>
            <dt className="muted">เริ่มใช้แอป / เข้าสู่ระบบล่าสุด</dt>
            <dd>
              {fmt(c.createdAt)} / {c.lastLoginAt ? fmt(c.lastLoginAt) : '–'}
            </dd>
          </div>
          <div>
            <dt className="muted">จังหวัด</dt>
            <dd>{c.province || '–'}</dd>
          </div>
          <div>
            <dt className="muted">ความยินยอม</dt>
            <dd>
              เก็บเบอร์ (PDPA): {c.consentAt ? fmt(c.consentAt) : 'ยังไม่ให้'}
              <br />
              รับข่าวสารและโปรโมชัน: {c.offersAt ? fmt(c.offersAt) : 'ไม่รับ'}
            </dd>
          </div>
          {c.blockedAt && (
            <div>
              <dt className="muted">ระงับตั้งแต่</dt>
              <dd>{fmt(c.blockedAt)}</dd>
            </div>
          )}
          {c.shops.length > 0 && (
            <div>
              <dt className="muted">ทีมร้าน</dt>
              <dd>{c.shops.map((s) => `${s.name} (${s.roleName}${s.onlyOwner ? ' คนเดียว' : ''})`).join(', ')}</dd>
            </div>
          )}
          {c.deletedAt && (
            <div>
              <dt className="muted">ลบข้อมูลเมื่อ</dt>
              <dd>{fmt(c.deletedAt)}</dd>
            </div>
          )}
        </dl>
        {doing ? (
          <CareConfirm
            {...ACTIONS[doing]}
            text={
              doing === 'delete' && c.shops.some((s) => s.onlyOwner)
                ? `${ACTIONS.delete.text} ระวัง: ลูกค้าคนนี้เป็น Owner Admin คนเดียวของร้าน ${c.shops
                    .filter((s) => s.onlyOwner)
                    .map((s) => s.name)
                    .join(', ')} หลังลบ ร้านจะไม่มีใครดูแลทีม ไปที่ ร้านค้า / สาขา > ทีมร้าน เพื่อส่งลิงก์ให้เจ้าของคนใหม่`
                : ACTIONS[doing].text
            }
            cancel={() => setDoing(null)}
            run={async (code, reason) => {
              set(await api.customerAction(c.id, doing, code, reason));
              notify(`${ACTIONS[doing].title} แล้ว`);
              setDoing(null);
              setPhone('');
            }}
          />
        ) : (
          actions.length > 0 && (
            <div className="row">
              {actions.map((a) => (
                <button key={a} className={`btn small ${ACTIONS[a].danger ? 'danger' : 'ghost'}`} onClick={() => setDoing(a)}>
                  {ACTIONS[a].title}
                </button>
              ))}
            </div>
          )
        )}
      </section>

      {!deleted && (
        <section className="card form">
          <h2>การเข้าสู่ระบบ</h2>
          <p className="small">{c.sessions ? `เข้าสู่ระบบอยู่ ${c.sessions} เครื่อง` : 'ไม่ได้เข้าสู่ระบบอยู่ที่เครื่องไหน'}</p>
          <div className="row">
            <button
              className="btn ghost small"
              disabled={!c.sessions || !may.manage}
              onClick={async () => {
                if (!window.confirm('ให้ลูกค้าออกจากระบบทุกเครื่อง? ลูกค้าต้องขอ OTP เข้าสู่ระบบใหม่ คูปองยังอยู่ครบ')) return;
                try {
                  set(await api.customerLogout(c.id));
                  notify('ลูกค้าออกจากระบบทุกเครื่องแล้ว');
                } catch (e) {
                  fail(e);
                }
              }}
            >
              ออกจากระบบทุกเครื่อง
            </button>
          </div>
          <p className="muted small">ใช้เมื่อลูกค้าทำมือถือหาย หรือลืมออกจากระบบบนเครื่องที่ใช้ร่วมกับผู้อื่น</p>
        </section>
      )}

      {!deleted && (
        <section className="card form">
          <h2>OTP วันนี้</h2>
          <p className="small">
            ขอรหัสแล้ว {c.otp.sentToday}/{c.otp.dailyLimit} ครั้ง, LINE ย้ายไปเบอร์อื่น {c.otp.changesToday}/{c.otp.changeLimit} ครั้ง
            {c.otp.cooldownLeft > 0 && `, ขอรหัสใหม่ได้ในอีก ${c.otp.cooldownLeft} วินาที`}
          </p>
          {c.otp.locked && <p className="err small">ลูกค้าขอรหัสหรือเปลี่ยนเบอร์ครบจำนวนของวันนี้แล้ว จะขอใหม่ได้พรุ่งนี้</p>}
          <div className="row">
            <button
              className="btn ghost small"
              disabled={!may.manage || (!c.otp.sentToday && !c.otp.changesToday && !c.otp.cooldownLeft)}
              onClick={async () => {
                try {
                  set(await api.customerOTPUnlock(c.id));
                  notify('ปลดล็อก OTP แล้ว ลูกค้าขอรหัสใหม่ได้ทันที');
                } catch (e) {
                  fail(e);
                }
              }}
            >
              ปลดล็อก OTP (เริ่มนับวันนี้ใหม่)
            </button>
          </div>
          <p className="muted small">ใช้เมื่อลูกค้าขอรหัสเกินจำนวนเพราะ SMS ไม่เข้า ควรเช็กเบอร์กับลูกค้าก่อน</p>
        </section>
      )}

      <section className="card table-card">
        <div className="row" style={{ padding: '12px 16px', alignItems: 'center' }}>
          <h2 style={{ margin: 0, flex: 1 }}>
            คูปองของลูกค้า ({c.coupons} ใบ ใช้แล้ว {c.used})
          </h2>
          <select
            value={filter}
            onChange={(e) => setFilter(e.target.value as typeof filter)}
            aria-label="แสดงคูปอง"
            style={{ width: 'auto' }}
          >
            <option value="all">ทั้งหมด</option>
            <option value="used">ใช้แล้ว</option>
            <option value="ready">พร้อมใช้</option>
          </select>
        </div>
        {claims.length === 0 ? (
          <p className="none muted">ไม่มีคูปอง</p>
        ) : (
          <table>
            <thead>
              <tr>
                <th>คูปอง</th>
                <th>รับเมื่อ</th>
                <th>สถานะ</th>
                <th>ใช้เมื่อ / หมดอายุ</th>
                <th></th>
              </tr>
            </thead>
            <tbody>
              {claims.map((x) => {
                const l = claimLabel(x);
                const canRestore = x.state === 'used' && new Date(x.expiresAt) > new Date();
                return (
                  <tr key={x.claimId}>
                    <td className="wide">
                      <b>{x.title}</b>
                      <div className="muted small">
                        {x.shopName}
                        {x.code && ` · รหัส ${x.code}`}
                      </div>
                      {events[x.claimId] && (
                        <ul className="small muted">
                          {events[x.claimId].length === 0 && <li>ยังไม่มีประวัติ</li>}
                          {events[x.claimId].map((ev, i) => (
                            <li key={i}>
                              {fmt(ev.createdAt)} {ev.action === 'used' ? 'ใช้' : 'คืนให้ใช้ได้'} โดย {eventBy(ev)}
                            </li>
                          ))}
                        </ul>
                      )}
                      {restoring === x.claimId && (
                        <CareConfirm
                          title="คืนคูปอง"
                          text={`คูปอง "${x.title}" กลับเป็นพร้อมใช้ ลูกค้าใช้ได้อีกครั้งจนถึง ${fmt(x.expiresAt)}`}
                          cancel={() => setRestoring(null)}
                          run={async (code, reason) => {
                            set(await api.customerRestore(c.id, x.claimId, code, reason));
                            notify('คืนคูปองแล้ว');
                            setRestoring(null);
                            setEvents({});
                          }}
                        />
                      )}
                    </td>
                    <td>{fmt(x.claimedAt)}</td>
                    <td>
                      <span className={`pill ${l.pill}`}>{l.label}</span>
                    </td>
                    <td className="small">
                      {x.redeemedAt ? (
                        <>
                          {fmt(x.redeemedAt)}
                          {x.usedAt && <div className="muted">ที่ {x.usedAt}</div>}
                        </>
                      ) : x.status === 'granted' ? (
                        <span className="muted">หมด {fmt(x.expiresAt)}</span>
                      ) : (
                        '–'
                      )}
                    </td>
                    <td>
                      <div className="row">
                        {x.status === 'granted' && (
                          <button className="btn ghost small" onClick={() => history(x)}>
                            {events[x.claimId] ? 'ซ่อนประวัติ' : 'ประวัติ'}
                          </button>
                        )}
                        {canRestore && may.manage && restoring !== x.claimId && (
                          <button className="btn ghost small" onClick={() => setRestoring(x.claimId)}>
                            คืนคูปอง
                          </button>
                        )}
                      </div>
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        )}
      </section>

      <section className="card form">
        <h2>ประวัติการดูแลลูกค้า</h2>
        {c.actions.length === 0 ? (
          <p className="muted small">ยังไม่มี</p>
        ) : (
          <ul className="small">
            {c.actions.map((a, i) => (
              <li key={i}>
                {fmt(a.createdAt)} · {HISTORY[a.action] ?? a.action} · {a.actor}
                {typeof a.detail.coupon === 'string' && ` · ${a.detail.coupon}`}
                {typeof a.detail.reason === 'string' && <span className="muted"> · เหตุผล: {a.detail.reason}</span>}
              </li>
            ))}
          </ul>
        )}
      </section>
    </>
  );
}
