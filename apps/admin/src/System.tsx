// Is each part of the platform working, and the switch that stops every new
// claim. Looking is for everyone; the switch is for owners, with their code.
import { useCallback, useEffect, useState } from 'react';
import { api, type AppText, type ClaimsPause, type SystemPart, type SystemStatus } from './api';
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
  pause,
  setPause,
  notify,
  onAuthError,
}: {
  owner: boolean;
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
