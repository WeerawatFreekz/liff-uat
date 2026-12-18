import jsQR from 'jsqr';
import { useCallback, useEffect, useRef, useState } from 'react';
import { ApiError, vendor, type MyShop, type RecentUse, type ScanResult } from './api';

// The counter: scan the QR on the customer's phone, see a full-screen result
// with what to tell the customer, and undo a use within 5 minutes.

const time = (s: string) => new Date(s).toLocaleTimeString('th-TH', { hour: '2-digit', minute: '2-digit' });

const METHOD: Record<string, string> = {
  scan: 'สแกน',
  branch_code: 'รหัสสาขา',
  shop_code: 'รหัสร้าน',
  tap: 'กดยืนยัน',
  self: 'ลูกค้ากดเอง',
  admin: 'ทีมงาน',
  auto: 'หมดเวลา (อัตโนมัติ)',
};

const TONE: Record<string, { icon: string; tone: string }> = {
  ok: { icon: '✓', tone: 'good' },
  used: { icon: '!', tone: 'warn' },
  expired: { icon: '⏱', tone: 'warn' },
  wrong_branch: { icon: '⇄', tone: 'warn' },
  other_shop: { icon: '✕', tone: 'bad' },
  not_found: { icon: '?', tone: 'bad' },
  no_scan: { icon: '⌨', tone: 'warn' },
  branch_paused: { icon: '⏸', tone: 'warn' },
  error: { icon: '✕', tone: 'bad' },
};

const branchKey = (shop: string) => `vendorBranch:${shop}`;

export function ScanPage({ shop }: { shop: MyShop }) {
  // A shop without branches is its main branch: nothing to pick.
  const [branch, setBranch] = useState(() => {
    if (shop.branches.length === 0) return '';
    const kept = localStorage.getItem(branchKey(shop.id)) ?? '';
    return shop.branches.some((b) => b.id === kept) ? kept : shop.branches[0].id;
  });
  const [result, setResult] = useState<(ScanResult & { failed?: boolean }) | null>(null);
  const [camera, setCamera] = useState<'off' | 'starting' | 'on' | 'denied'>('off');
  const [busy, setBusy] = useState(false);
  const [recent, setRecent] = useState<RecentUse[]>([]);
  const [notice, setNotice] = useState('');

  const video = useRef<HTMLVideoElement>(null);
  const canvas = useRef<HTMLCanvasElement>(null);
  const stream = useRef<MediaStream | null>(null);
  const frame = useRef(0);
  const paused = useRef(false); // a result is on screen, or a scan is being sent
  const here = useRef(branch); // read by the camera loop, which keeps its first closure

  const loadRecent = useCallback(() => {
    vendor.recent(shop.id).then(
      (r) => setRecent(r.uses),
      () => undefined,
    );
  }, [shop.id]);

  useEffect(() => loadRecent(), [loadRecent]);

  const stop = useCallback(() => {
    cancelAnimationFrame(frame.current);
    stream.current?.getTracks().forEach((t) => t.stop());
    stream.current = null;
    setCamera('off');
  }, []);

  useEffect(() => stop, [stop]); // the camera goes off when leaving the page

  const send = async (code: string) => {
    paused.current = true;
    setBusy(true);
    try {
      const r = await vendor.scan(shop.id, code, here.current);
      setResult(r);
      navigator.vibrate?.(r.result === 'ok' ? 120 : [80, 60, 80]);
      if (r.result === 'ok') loadRecent();
    } catch (e) {
      setResult({ result: 'not_found', message: 'สแกนไม่สำเร็จ', say: (e as ApiError).message, failed: true });
    } finally {
      setBusy(false);
    }
  };

  const look = () => {
    const v = video.current;
    const c = canvas.current;
    if (v && c && !paused.current && v.readyState >= 2 && v.videoWidth > 0) {
      const scale = Math.min(1, 640 / v.videoWidth);
      c.width = Math.round(v.videoWidth * scale);
      c.height = Math.round(v.videoHeight * scale);
      const ctx = c.getContext('2d', { willReadFrequently: true });
      if (ctx) {
        ctx.drawImage(v, 0, 0, c.width, c.height);
        const found = jsQR(ctx.getImageData(0, 0, c.width, c.height).data, c.width, c.height, { inversionAttempts: 'dontInvert' });
        if (found?.data) void send(found.data);
      }
    }
    frame.current = requestAnimationFrame(look);
  };

  const start = async () => {
    setNotice('');
    setCamera('starting');
    try {
      const s = await navigator.mediaDevices.getUserMedia({ video: { facingMode: { ideal: 'environment' } }, audio: false });
      stream.current = s;
      if (video.current) {
        video.current.srcObject = s;
        await video.current.play();
      }
      paused.current = false;
      setCamera('on');
      frame.current = requestAnimationFrame(look);
    } catch {
      setCamera('denied');
    }
  };

  const next = () => {
    setResult(null);
    paused.current = false;
  };

  const undo = async (claim: string, title: string) => {
    if (!confirm(`ยกเลิกการใช้คูปอง "${title}"? คูปองจะกลับไปใช้ได้อีกครั้ง`)) return;
    setBusy(true);
    try {
      await vendor.undoUse(shop.id, claim);
      setNotice(`ยกเลิกการใช้ "${title}" แล้ว คูปองกลับไปใช้ได้`);
      if (result?.claimId === claim) next();
      loadRecent();
    } catch (e) {
      setNotice((e as ApiError).message);
    } finally {
      setBusy(false);
    }
  };

  const pickBranch = (id: string) => {
    localStorage.setItem(branchKey(shop.id), id);
    here.current = id;
    setBranch(id);
  };

  const look2 = TONE[result?.failed ? 'error' : (result?.result ?? 'error')] ?? TONE.error;

  return (
    <>
      <div className="head-row">
        <h1>สแกนคูปอง</h1>
        {shop.branches.length > 1 ? (
          <label className="shop-pick">
            <span className="muted small">สาขาที่หน้าร้าน </span>
            <select value={branch} onChange={(e) => pickBranch(e.target.value)}>
              {shop.branches.map((b) => (
                <option key={b.id} value={b.id}>
                  {b.name}
                </option>
              ))}
            </select>
          </label>
        ) : (
          <span className="muted">สาขา: {shop.branches[0]?.name ?? 'สาขาหลัก'}</span>
        )}
      </div>
      <p className="muted">ให้ลูกค้าเปิดคูปองแล้วกด "ให้พนักงานกดยืนยันการใช้สิทธิ์" จากนั้นสแกน QR บนมือถือของลูกค้า</p>

      <section className="card scanner">
        <video ref={video} className={camera === 'on' ? 'cam' : 'cam hidden'} muted playsInline aria-label="ภาพจากกล้อง" />
        <canvas ref={canvas} hidden />
        {camera === 'on' && <div className="aim" aria-hidden="true" />}
        {camera !== 'on' && (
          <div className="cam-off">
            {camera === 'denied' ? (
              <p className="alert bad" role="alert">
                เปิดกล้องไม่ได้ อนุญาตให้เว็บนี้ใช้กล้องในการตั้งค่าเบราว์เซอร์ แล้วกดเปิดกล้องอีกครั้ง หรือกรอกรหัสสาขาบนมือถือลูกค้าแทน
              </p>
            ) : null}
            <button className="btn" disabled={camera === 'starting'} onClick={() => void start()}>
              {camera === 'starting' ? 'กำลังเปิดกล้อง…' : 'เปิดกล้องเพื่อสแกน'}
            </button>
          </div>
        )}
        {camera === 'on' && (
          <button className="btn ghost small-btn" onClick={stop}>
            ปิดกล้อง
          </button>
        )}
      </section>

      {notice && (
        <p className="alert" role="status">
          {notice}
        </p>
      )}

      <h2>ใช้ล่าสุด</h2>
      {recent.length === 0 ? (
        <p className="muted">ยังไม่มีคูปองที่ใช้ใน 24 ชั่วโมงที่ผ่านมา</p>
      ) : (
        <ul className="list uses">
          {recent.map((u) => (
            <li key={u.claimId} className="use">
              <div>
                <strong>{u.title}</strong>
                <div className="muted small">
                  {time(u.redeemedAt)} · {u.branch || 'สาขาหลัก'} · {METHOD[u.method] ?? 'ไม่ทราบวิธี'}
                </div>
              </div>
              {u.canUndo && (
                <button className="btn ghost" disabled={busy} onClick={() => void undo(u.claimId, u.title)}>
                  ยกเลิก
                </button>
              )}
            </li>
          ))}
        </ul>
      )}
      <p className="muted small">ยกเลิกได้ภายใน 5 นาทีหลังใช้ ถ้าเกินนั้นติดต่อทีมงาน SLUXPOP</p>

      {(result || busy) && (
        <div className={`scan-result ${result ? look2.tone : 'wait'}`} role="alertdialog" aria-live="assertive" aria-label="ผลการสแกน">
          {!result ? (
            <p className="res-msg">กำลังตรวจคูปอง…</p>
          ) : (
            <>
              <div className="res-icon" aria-hidden="true">
                {look2.icon}
              </div>
              <p className="res-msg">{result.message}</p>
              {result.title && <p className="res-title">{result.title}</p>}
              <p className="res-say">
                <span>บอกลูกค้า:</span> {result.say}
              </p>
              <div className="res-actions">
                <button className="btn big" onClick={next} autoFocus>
                  สแกนคูปองถัดไป
                </button>
                {result.result === 'ok' && result.claimId && (
                  <button className="btn ghost" disabled={busy} onClick={() => void undo(result.claimId!, result.title ?? '')}>
                    ยกเลิกการใช้ (ภายใน 5 นาที)
                  </button>
                )}
              </div>
            </>
          )}
        </div>
      )}
    </>
  );
}
