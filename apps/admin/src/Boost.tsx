// Ranking on the Homepage: a coupon or a campaign gets a level for a while.
// Three levels instead of a free number, few seats at the top, and every
// level ends, so nobody can outbid the others for good.
import { useCallback, useEffect, useState } from 'react';
import { api, type Boosted, type BoostKind } from './api';

export const levelName = ['ปกติ', 'แนะนำ', 'ปักหมุด'] as const;
const thaiDay = new Intl.DateTimeFormat('th-TH', { day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit', timeZone: 'Asia/Bangkok' });
export const fmtUntil = (iso: string) => thaiDay.format(new Date(iso));
const what = { coupon: 'คูปอง', series: 'แคมเปญ' } as const;

/** A small label for lists: "ปักหมุด ถึง 12 ธ.ค." */
export function BoostPill({ level, until }: { level: number; until: string }) {
  return (
    <span className={`pill boost${level === 2 ? ' pinned' : ''}`} title={`ถึง ${fmtUntil(until)}`}>
      {levelName[level]}
    </span>
  );
}

function useBoosts(onAuthError: (e: unknown) => boolean) {
  const [data, setData] = useState<{ items: Boosted[]; maxPinned: number; maxDays: number } | null>(null);
  const [err, setErr] = useState('');
  const load = useCallback(() => {
    api
      .boosts()
      .then(setData)
      .catch((e) => {
        if (!onAuthError(e)) setErr((e as Error).message);
      });
  }, [onAuthError]);
  useEffect(load, [load]);
  return { data, err, load };
}

// The end of a level: today + days, at 23:59 Thai time, as datetime-local.
const endAfter = (days: number) => {
  const d = new Date(Date.now() + days * 86400_000);
  const day = new Intl.DateTimeFormat('en-CA', { timeZone: 'Asia/Bangkok' }).format(d);
  return `${day}T23:59`;
};

/**
 * The level of one coupon (kind coupon, id, workspaceId) or campaign (kind
 * series, id = its saved name). Applied at once with its own button: it has
 * its own rules (seats, an end) and is not part of the form's save.
 */
export function BoostPanel({
  kind,
  id,
  workspaceId,
  onAuthError,
}: {
  kind: BoostKind;
  id: string;
  workspaceId?: string;
  onAuthError: (e: unknown) => boolean;
}) {
  const { data, err: loadErr, load } = useBoosts(onAuthError);
  const mine = data?.items.find((b) => b.kind === kind && b.id === id);
  const [level, setLevel] = useState<number | null>(null);
  const [until, setUntil] = useState('');
  const [busy, setBusy] = useState(false);
  const [msg, setMsg] = useState('');
  const [err, setErr] = useState('');
  const lv = level ?? mine?.level ?? 0;
  const pinned = (data?.items ?? []).filter((b) => b.kind === kind && b.level === 2);
  const others = pinned.filter((b) => b.id !== id);
  const full = !!data && others.length >= data.maxPinned;
  const maxDays = data?.maxDays ?? 30;
  const end = until || (mine ? isoToLocal(mine.until) : endAfter(7));
  const changed = lv !== (mine?.level ?? 0) || (lv > 0 && !!until);

  async function apply(lvl: number, target: Boosted | null = null) {
    setBusy(true);
    setErr('');
    setMsg('');
    try {
      await api.setBoost({
        kind,
        id: target ? target.id : id,
        workspaceId: target ? target.workspaceId : workspaceId,
        level: lvl,
        until: lvl ? new Date(`${end}:00+07:00`).toISOString() : null,
      });
      setMsg(target ? `เอาหมุดของ "${target.title}" ออกแล้ว` : lvl ? `ตั้งเป็น "${levelName[lvl]}" ถึง ${fmtUntil(new Date(`${end}:00+07:00`).toISOString())} แล้ว` : 'กลับเป็นปกติแล้ว');
      if (!target) {
        setLevel(null);
        setUntil('');
      }
      load();
    } catch (e) {
      if (!onAuthError(e)) setErr((e as Error).message);
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="boost-panel">
      <div className="field">
        ระดับ
        <div className="seg" role="group" aria-label="ระดับในหน้าแรก">
          {levelName.map((name, i) => (
            <button key={i} type="button" aria-pressed={lv === i} onClick={() => setLevel(i)}>
              {name}
            </button>
          ))}
        </div>
        <span className="hint">
          {lv === 0
            ? 'เรียงตามปกติของแต่ละแถว'
            : lv === 1
              ? 'ขึ้นก่อนรายการปกติในทุกแถวที่ระบบเรียงให้'
              : `ขึ้นบนสุดในทุกแถวที่ระบบเรียงให้ · พร้อมกันได้ ${data?.maxPinned ?? 3} ${what[kind]}`}{' '}
          · แถว "ยอดนิยม" ไม่ใช้ระดับ นับจากคนดู รับ และใช้จริง
        </span>
      </div>
      {lv > 0 && (
        <div className="field">
          ถึงวันที่ <span className="hint">ไม่เกิน {maxDays} วัน แล้วกลับเป็นปกติเอง</span>
          <div className="row">
            <input type="datetime-local" value={end} max={endAfter(maxDays)} onChange={(e) => setUntil(e.target.value)} />
            {[7, 14, 30].map((d) => (
              <button key={d} type="button" className="btn ghost small" onClick={() => setUntil(endAfter(d))}>
                {d} วัน
              </button>
            ))}
          </div>
        </div>
      )}
      {mine && !changed && (
        <p className="small">
          ตอนนี้: <BoostPill level={mine.level} until={mine.until} /> ถึง {fmtUntil(mine.until)} · ตั้งโดย {mine.by}
        </p>
      )}
      {lv === 2 && data && (
        <div className={`seats${full ? ' full' : ''}`}>
          <p className="small">
            <b>
              {what[kind]}ที่ปักหมุดอยู่ {others.length + (mine?.level === 2 ? 1 : 0)} / {data.maxPinned}
            </b>
            {full && ' · เต็มแล้ว เอาหมุดอันใดอันหนึ่งออกก่อน หรือเลือก "แนะนำ" แทน'}
          </p>
          {pinned.length > 0 && <BoostList items={pinned} busy={busy} onRemove={(b) => apply(0, b)} self={id} />}
        </div>
      )}
      <div className="row">
        <button type="button" className="btn small" disabled={busy || !changed || (lv === 2 && full && mine?.level !== 2)} onClick={() => apply(lv)}>
          {busy ? 'กำลังบันทึก…' : 'ใช้ระดับนี้'}
        </button>
        <span className="hint">มีผลทันที ไม่ต้องกดบันทึกฟอร์ม</span>
      </div>
      {(err || loadErr) && <p className="err">{err || loadErr}</p>}
      {msg && <p className="ok small">{msg}</p>}
    </div>
  );
}

function BoostList({ items, busy, onRemove, self }: { items: Boosted[]; busy: boolean; onRemove: (b: Boosted) => void; self?: string }) {
  return (
    <ul className="lines boost-list">
      {items.map((b) => (
        <li key={b.kind + b.id} className="row">
          <BoostPill level={b.level} until={b.until} />
          <span className="grow">
            <b>{b.title}</b>
            {b.id === self && ' (อันนี้)'}
            <span className="muted small">
              {b.kind === 'series' ? ' · แคมเปญ' : b.shop && ` · ${b.shop}`} · ถึง {fmtUntil(b.until)} · โดย {b.by}
            </span>
          </span>
          <button
            type="button"
            className="btn ghost small"
            disabled={busy}
            onClick={() => confirm(`เอา "${b.title}" กลับเป็นปกติ? (ตั้งโดย ${b.by})`) && onRemove(b)}
          >
            เอาออก
          </button>
        </li>
      ))}
    </ul>
  );
}

/** Homepage page: everything pushed up now, in one place. */
export function BoostOverview({ onAuthError }: { onAuthError: (e: unknown) => boolean }) {
  const { data, err, load } = useBoosts(onAuthError);
  const [busy, setBusy] = useState(false);
  const [fail, setFail] = useState('');
  if (!data) return err ? <p className="err">{err}</p> : null;
  const pins = (k: BoostKind) => data.items.filter((b) => b.kind === k && b.level === 2).length;
  async function remove(b: Boosted) {
    setBusy(true);
    setFail('');
    try {
      await api.setBoost({ kind: b.kind, id: b.id, workspaceId: b.workspaceId, level: 0, until: null });
      load();
    } catch (e) {
      if (!onAuthError(e)) setFail((e as Error).message);
    } finally {
      setBusy(false);
    }
  }
  return (
    <section className="card boost-overview">
      <h2>ลำดับที่ดันขึ้นอยู่ตอนนี้</h2>
      <p className="muted small">
        ปักหมุดคูปอง {pins('coupon')} / {data.maxPinned} · ปักหมุดแคมเปญ {pins('series')} / {data.maxPinned} · ตั้งระดับได้ในหน้าแก้ไขคูปองหรือแคมเปญ ส่วน "ลำดับในหน้าแรก" ·
        แถวยอดนิยมเรียงตามคะแนน 7 วัน (คนดู ×1 กดรับ ×3 ใช้จริง ×5) ดันขึ้นไม่ได้
      </p>
      {data.items.length ? <BoostList items={data.items} busy={busy} onRemove={remove} /> : <p className="muted small">ยังไม่มีรายการที่ดันขึ้น ทุกแถวเรียงตามปกติ</p>}
      {fail && <p className="err">{fail}</p>}
    </section>
  );
}

// An ISO time as datetime-local in Thai time.
function isoToLocal(iso: string) {
  const p = new Intl.DateTimeFormat('en-CA', { timeZone: 'Asia/Bangkok', year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hourCycle: 'h23' }).formatToParts(new Date(iso));
  const g = (t: string) => p.find((x) => x.type === t)?.value ?? '';
  return `${g('year')}-${g('month')}-${g('day')}T${g('hour')}:${g('minute')}`;
}
