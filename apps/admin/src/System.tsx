// Is each part of the platform working, and the switch that stops every new
// claim. Looking is for everyone; the switch is for owners, with their code.
import { useCallback, useEffect, useState } from 'react';
import { api, type AppText, type ClaimsPause, type LinkDomain, type OTPBudget, type OTPLimits, type SystemPart, type SystemStatus } from './api';
import { TextRow } from './AppTexts';
import { Confirm } from './Users';

const fmt = (iso: string) => new Intl.DateTimeFormat('th-TH', { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(iso));
const clock = (iso: string) => new Date(iso).toLocaleTimeString('th-TH');
const REFRESH = 15_000;
// What customers read while claims are paused, by our Thai (texts.json).
const PAUSE_TEXTS = ['หยุดรับชั่วคราว', 'หยุดรับคูปองชั่วคราว กรุณาลองใหม่ภายหลัง คูปองที่รับไว้แล้วยังใช้ได้ตามปกติ'];

const STATE: Record<SystemPart['state'], { pill: string; label: string; order: number }> = {
  down: { pill: 'coupon-used', label: 'มีปัญหา', order: 0 },
  warn: { pill: 'draft', label: 'ควรดู', order: 1 },
  ok: { pill: 'open', label: 'ปกติ', order: 2 },
  off: { pill: 'closed', label: 'ปิดอยู่', order: 3 },
};

export function System({
  owner,
  budgetEditor,
  pause,
  setPause,
  notify,
  onAuthError,
}: {
  owner: boolean;
  budgetEditor: boolean;
  pause: ClaimsPause | null;
  setPause: (p: ClaimsPause) => void;
  notify: (m: string) => void;
  onAuthError: (e: unknown) => boolean;
}) {
  const [status, setStatus] = useState<SystemStatus | null>(null);
  const [err, setErr] = useState('');
  const [busy, setBusy] = useState(false);

  const load = useCallback(async () => {
    setBusy(true);
    try {
      setStatus(await api.system());
      setErr('');
    } catch (e) {
      if (!onAuthError(e)) setErr((e as Error).message);
    } finally {
      setBusy(false);
    }
  }, [onAuthError]);
  useEffect(() => {
    load();
    const t = window.setInterval(() => !document.hidden && load(), REFRESH);
    return () => window.clearInterval(t);
  }, [load]);

  const parts = [...(status?.parts ?? [])].sort((a, b) => STATE[a.state].order - STATE[b.state].order);
  const count = (s: SystemPart['state']) => parts.filter((p) => p.state === s).length;
  const summary = [count('down') && `มีปัญหา ${count('down')} เรื่อง`, count('warn') && `ควรดู ${count('warn')} เรื่อง`].filter(Boolean).join(' และ');

  return (
    <main className="page narrow">
      <div className="head">
        <div>
          <h1>สถานะระบบ</h1>
          <p className="muted small">ตรวจใหม่เองทุก 15 วินาทีระหว่างเปิดหน้านี้</p>
        </div>
        <button className="btn ghost" disabled={busy} onClick={load}>
          ตรวจตอนนี้
        </button>
      </div>
      {err && (
        <p className="err" role="alert">
          ตรวจสถานะไม่ได้: {err}
          {status && ` ข้อมูลด้านล่างเป็นของเวลา ${clock(status.at)}`}
        </p>
      )}
      {pause && <PauseCard pause={pause} owner={owner} setPause={setPause} notify={notify} onAuthError={onAuthError} />}
      <OTPBudgetCard canEdit={budgetEditor} checked={status?.at} saved={load} notify={notify} onAuthError={onAuthError} />
      <LinkDomainsCard owner={owner} notify={notify} onAuthError={onAuthError} />
      {status ? (
        <section className="card form">
          <div className="line">
            <h2 className="grow">{summary || 'ทุกส่วนทำงานปกติ'}</h2>
            <span className="muted small">ตรวจเมื่อ {clock(status.at)}</span>
          </div>
          <ul className="lines parts">
            {parts.map((p) => (
              <li key={p.name}>
                <div className="line">
                  <strong className="grow">{p.name}</strong>
                  <span className={`pill ${STATE[p.state].pill}`}>{STATE[p.state].label}</span>
                </div>
                <p className="small">{p.text}</p>
                {p.todo && <p className="small muted">{p.todo}</p>}
              </li>
            ))}
          </ul>
        </section>
      ) : (
        !err && <p className="muted">กำลังตรวจ…</p>
      )}
    </main>
  );
}

function PauseCard({
  pause,
  owner,
  setPause,
  notify,
  onAuthError,
}: {
  pause: ClaimsPause;
  owner: boolean;
  setPause: (p: ClaimsPause) => void;
  notify: (m: string) => void;
  onAuthError: (e: unknown) => boolean;
}) {
  const [asking, setAsking] = useState(false);
  const [reason, setReason] = useState('');
  const on = pause.paused;
  return (
    <section className="card form">
      <div>
        <div className="line">
          <h2 className="grow">การรับคูปอง</h2>
          <span className={`pill ${on ? 'coupon-used' : 'open'}`}>{on ? 'หยุดรับชั่วคราว' : 'เปิดรับตามปกติ'}</span>
        </div>
        {on && (
          <p className="small">
            หยุดโดย {pause.changedBy} เมื่อ {fmt(pause.changedAt)}
            {pause.reason && ` เหตุผล: ${pause.reason}`}
          </p>
        )}
        <p className="muted small">
          {on
            ? 'ลูกค้ากดรับคูปองใหม่ไม่ได้ทุกร้าน คูปองที่รับไว้แล้วยังใช้ที่ร้านได้'
            : 'ใช้เมื่อระบบมีปัญหา หยุดการกดรับคูปองใหม่ทุกร้านพร้อมกัน ถ้าจะปิดแค่คูปองเดียว ใช้หน้าจัดการคูปอง'}
        </p>
      </div>
      {!owner ? (
        <p className="muted small">เฉพาะผู้ดูแลระบบเท่านั้นที่หยุดหรือเปิดรับได้</p>
      ) : asking ? (
        <>
          {!on && (
            <label className="field">
              เหตุผล (ไม่บังคับ ทีมงานเห็น ลูกค้าไม่เห็น)
              <input value={reason} maxLength={200} onChange={(e) => setReason(e.target.value)} />
            </label>
          )}
          <Confirm
            title={on ? 'เปิดรับคูปอง' : 'หยุดรับคูปองทุกร้าน'}
            text={
              on
                ? 'ลูกค้ากดรับคูปองได้อีกครั้งภายในไม่กี่วินาที'
                : 'มีผลภายในไม่กี่วินาที คนที่กดรับและอยู่ในคิวแล้วยังได้รับการจัดสรรตามลำดับ เวลาปิดของแต่ละคูปองไม่เลื่อนออกไป'
            }
            danger={!on}
            cancel={() => setAsking(false)}
            run={async (code) => {
              setPause(await api.setClaimsPause(!on, reason.trim(), code));
              setAsking(false);
              setReason('');
              notify(on ? 'เปิดรับคูปองแล้ว' : 'หยุดรับคูปองแล้ว');
            }}
          />
        </>
      ) : (
        <div className="row">
          <button className={`btn${on ? '' : ' danger'}`} onClick={() => setAsking(true)}>
            {on ? 'เปิดรับคูปอง…' : 'หยุดรับคูปองชั่วคราว…'}
          </button>
        </div>
      )}
      <PauseTexts notify={notify} onAuthError={onAuthError} />
    </section>
  );
}

function PauseTexts(page: { notify: (m: string) => void; onAuthError: (e: unknown) => boolean }) {
  const { onAuthError } = page;
  const [texts, setTexts] = useState<AppText[] | null>(null);
  const [err, setErr] = useState('');
  const [editing, setEditing] = useState('');
  const load = useCallback(
    () =>
      api.texts().then(
        (all) => {
          setTexts(all.filter((t) => PAUSE_TEXTS.includes(t.thai)));
          setErr('');
        },
        (e: Error) => {
          if (!onAuthError(e)) setErr(e.message);
        },
      ),
    [onAuthError],
  );
  return (
    <details onToggle={(e) => e.currentTarget.open && !texts && load()}>
      <summary>ข้อความที่ลูกค้าเห็นตอนหยุดรับ (แก้ได้ 3 ภาษา)</summary>
      {err && (
        <p className="err" role="alert">
          โหลดข้อความไม่ได้: {err}
        </p>
      )}
      {texts ? (
        <ul className="lines">
          {texts.map((t) => (
            <TextRow key={t.thai} text={t} editing={editing === t.thai} setEditing={(on) => setEditing(on ? t.thai : '')} reload={load} {...page} />
          ))}
        </ul>
      ) : (
        !err && <p className="muted small">กำลังโหลด…</p>
      )}
    </details>
  );
}

const SPANS: Record<keyof OTPLimits, { now: string; limit: string }> = {
  hour: { now: 'ชั่วโมงนี้', limit: 'ต่อชั่วโมง' },
  day: { now: 'วันนี้', limit: 'ต่อวัน' },
  month: { now: 'เดือนนี้', limit: 'ต่อเดือน' },
};
const num = (n: number) => n.toLocaleString('th-TH');

// The ceilings on OTP codes (the SMS bill): used and left for everyone, the
// numbers for a Super Admin. They work from the next code, without a restart.
function OTPBudgetCard({
  canEdit,
  checked,
  saved,
  notify,
  onAuthError,
}: {
  canEdit: boolean;
  checked: string | undefined; // when the page last checked: reload with it
  saved: () => void;
  notify: (m: string) => void;
  onAuthError: (e: unknown) => boolean;
}) {
  const [budget, setBudget] = useState<OTPBudget | null>(null);
  const [err, setErr] = useState('');
  const [form, setForm] = useState<Record<keyof OTPLimits, string> | null>(null);
  const [reason, setReason] = useState('');
  useEffect(() => {
    api.otpBudget().then(
      (b) => {
        setBudget(b);
        setErr('');
      },
      (e: Error) => {
        if (!onAuthError(e)) setErr(e.message);
      },
    );
  }, [checked, onAuthError]);

  const limits = form && { hour: Number(form.hour), day: Number(form.day), month: Number(form.month) };
  const valid = limits !== null && Object.values(limits).every((n) => Number.isInteger(n) && n >= 1 && n <= 10_000_000);

  return (
    <section className="card form" aria-labelledby="otp-budget-h">
      <div>
        <h2 id="otp-budget-h">งบ OTP (ค่า SMS)</h2>
        <p className="muted small">
          จำนวนรหัสที่ส่งได้ทั้งระบบ ถึงเพดานแล้วหยุดส่ง คนที่เข้าสู่ระบบอยู่ใช้ต่อได้ เตือนที่ {budget?.alerts.join('%, ') ?? '70, 90, 100'}%
          ของเพดาน
        </p>
      </div>
      {err && (
        <p className="err" role="alert">
          โหลดงบ OTP ไม่ได้: {err}
        </p>
      )}
      {budget ? (
        <ul className="lines">
          {budget.rows.map((r) => {
            const percent = r.limit ? (r.used * 100) / r.limit : 0;
            const [warn] = budget.alerts;
            return (
              <li key={r.span} className="line">
                <span className="grow">
                  <strong>{SPANS[r.span].now}</strong>
                  <span className="small" style={{ display: 'block' }}>
                    ใช้ {num(r.used)}
                    {r.limit ? ` จาก ${num(r.limit)} · เหลือ ${num(r.left)}` : ' · ไม่จำกัด'}
                  </span>
                </span>
                {r.limit > 0 && percent >= warn && (
                  <span className={`pill ${percent >= 100 ? 'coupon-used' : 'draft'}`}>
                    {percent >= 100 ? 'เต็มแล้ว' : `เกิน ${[...budget.alerts].reverse().find((a) => percent >= a)}%`}
                  </span>
                )}
                {r.limit > 0 && (
                  <span className="meter" style={{ width: 90 }} aria-hidden="true">
                    <span style={{ width: `${Math.min(percent, 100)}%` }} />
                  </span>
                )}
              </li>
            );
          })}
        </ul>
      ) : (
        !err && <p className="muted small">กำลังโหลด…</p>
      )}
      {budget && (
        <p className="muted small">
          {budget.changedAt ? `ปรับล่าสุดโดย ${budget.changedBy} เมื่อ ${fmt(budget.changedAt)}` : 'ยังใช้ค่าเริ่มต้นจากไฟล์ตั้งค่าของ server'}
        </p>
      )}
      {!canEdit ? (
        <p className="muted small">เฉพาะผู้ดูแลระบบเท่านั้นที่ปรับเพดานได้</p>
      ) : !form ? (
        budget && (
          <div className="row">
            <button
              className="btn ghost"
              onClick={() =>
                setForm({ hour: String(budget.limits.hour || ''), day: String(budget.limits.day || ''), month: String(budget.limits.month || '') })
              }
            >
              ปรับเพดาน…
            </button>
          </div>
        )
      ) : (
        <>
          <div className="row">
            {(Object.keys(SPANS) as (keyof OTPLimits)[]).map((k) => (
              <label key={k} className="field">
                เพดาน{SPANS[k].limit}
                <input type="number" inputMode="numeric" min={1} max={10_000_000} value={form[k]} onChange={(e) => setForm({ ...form, [k]: e.target.value })} />
              </label>
            ))}
          </div>
          <label className="field">
            เหตุผล (ไม่บังคับ เก็บใน Activity log)
            <input value={reason} maxLength={200} onChange={(e) => setReason(e.target.value)} />
          </label>
          {!valid && <p className="err">ใส่ตัวเลข 1 ถึง 10,000,000 ให้ครบทั้ง 3 ช่อง</p>}
          <Confirm
            title="บันทึกเพดาน"
            text="มีผลตั้งแต่รหัสถัดไป ยอดที่ใช้ไปแล้วไม่ถูกล้าง ถ้าเพดานใหม่ต่ำกว่ายอดใช้ จะหยุดส่งทันที"
            cancel={() => setForm(null)}
            run={async (code) => {
              if (!limits || !valid) throw new Error('ตัวเลขเพดานไม่ถูกต้อง');
              setBudget(await api.setOTPBudget(limits, reason.trim(), code));
              setForm(null);
              setReason('');
              notify('บันทึกเพดาน OTP แล้ว');
              saved();
            }}
          />
        </>
      )}
    </section>
  );
}

// Where coupons may link to ("วิธีใช้คูปอง": website or the shop's app). Anyone
// can look; owners change it. Removing a domain turns its coupons back into
// "show at the shop" until it is added again.
function LinkDomainsCard({
  owner,
  notify,
  onAuthError,
}: {
  owner: boolean;
  notify: (m: string) => void;
  onAuthError: (e: unknown) => boolean;
}) {
  const [list, setList] = useState<LinkDomain[] | null>(null);
  const [adding, setAdding] = useState('');
  const [err, setErr] = useState('');
  const [busy, setBusy] = useState(false);
  useEffect(() => {
    api.linkDomains().then(setList, (e: Error) => {
      if (!onAuthError(e)) setErr(e.message);
    });
  }, [onAuthError]);

  async function save(domains: string[], done: string) {
    setBusy(true);
    setErr('');
    try {
      setList(await api.setLinkDomains(domains));
      setAdding('');
      notify(done);
    } catch (e) {
      if (!onAuthError(e)) setErr((e as Error).message);
    } finally {
      setBusy(false);
    }
  }
  const names = list?.map((d) => d.domain) ?? [];

  return (
    <section className="card form" aria-labelledby="link-domains-h">
      <div>
        <h2 id="link-domains-h">ลิงก์ภายนอกที่คูปองเปิดได้</h2>
        <p className="muted small">
          คูปองที่ตั้งวิธีใช้เป็น "เปิดเว็บไซต์" หรือ "เปิดแอปของร้าน" ลิงก์ได้เฉพาะโดเมนในรายการนี้ (รวมโดเมนย่อย เช่น shop.com อนุญาต
          www.shop.com ด้วย) ถ้าลบโดเมนออก คูปองที่ลิงก์ไปที่นั่นจะกลับไปแสดง QR ที่ร้านจนกว่าจะเพิ่มกลับ
        </p>
      </div>
      {list == null ? (
        !err && <p className="muted small">กำลังโหลด…</p>
      ) : list.length === 0 ? (
        <p className="muted small">ยังไม่มีโดเมน: คูปองทุกใบใช้แบบแสดงที่ร้าน</p>
      ) : (
        <ul className="lines">
          {list.map((d) => (
            <li key={d.domain} className="line">
              <span className="grow">
                <strong>{d.domain}</strong>
                <span className="muted small">
                  {' '}
                  · คูปองที่ลิงก์อยู่ {d.coupons} ใบ · เพิ่มโดย {d.addedBy || '-'} เมื่อ {fmt(d.addedAt)}
                </span>
              </span>
              {owner && (
                <button
                  className="btn danger small"
                  disabled={busy}
                  onClick={() =>
                    (d.coupons === 0 || confirm(`มีคูปอง ${d.coupons} ใบลิงก์ไปที่ ${d.domain} ถ้าลบ คูปองเหล่านั้นจะกลับไปแสดง QR ที่ร้าน ลบต่อ?`)) &&
                    save(
                      names.filter((n) => n !== d.domain),
                      `ลบ ${d.domain} แล้ว`,
                    )
                  }
                >
                  ลบ
                </button>
              )}
            </li>
          ))}
        </ul>
      )}
      {owner ? (
        <form
          className="row"
          onSubmit={(e) => {
            e.preventDefault();
            if (adding.trim()) save([...names, adding.trim()], `เพิ่ม ${adding.trim()} แล้ว`);
          }}
        >
          <label className="field grow">
            เพิ่มโดเมน <span className="hint">ใส่แค่ชื่อ เช่น shop.example.com ไม่ต้องมี https://</span>
            <input value={adding} onChange={(e) => setAdding(e.target.value)} maxLength={253} />
          </label>
          <button className="btn" disabled={busy || !adding.trim()} style={{ alignSelf: 'flex-end' }}>
            เพิ่ม
          </button>
        </form>
      ) : (
        <p className="muted small">เฉพาะผู้ดูแลระบบเท่านั้นที่เพิ่มหรือลบโดเมนได้</p>
      )}
      {err && (
        <p className="err" role="alert">
          {err}
        </p>
      )}
    </section>
  );
}
