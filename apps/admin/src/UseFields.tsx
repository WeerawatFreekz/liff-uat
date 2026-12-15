// How the customer uses a coupon: at the shop (QR, staff confirm), on the
// shop's website, or in the shop's app. Links only go to domains an owner
// allowed on สถานะระบบ; the API checks again.
import type { ConfirmBy, UseMode } from './api';

const MODES: [UseMode, string, string][] = [
  ['qr', 'แสดงที่ร้าน', 'ลูกค้าเปิด QR / บาร์โค้ด ให้พนักงานสแกน แล้วพนักงานกดยืนยัน (แบบเดิม)'],
  ['link', 'เปิดเว็บไซต์', 'เช่น ร้านค้าออนไลน์ของแบรนด์ ลูกค้าใช้รหัสที่หน้าเว็บ แล้วกด "ฉันใช้แล้ว" เอง'],
  ['app', 'เปิดแอปของร้าน', 'ลิงก์ https ที่แอปรองรับ (Universal Link / App Link) ถ้าเครื่องไม่มีแอป จะเปิดเป็นหน้าเว็บแทน'],
];

export const CODE_SLOT = '{code}';

function hostOf(url: string): string {
  try {
    const u = new URL(url.replaceAll(CODE_SLOT, 'CODE'));
    return u.protocol === 'https:' ? u.hostname : '';
  } catch {
    return '';
  }
}

const allowed = (host: string, domains: string[]) => domains.some((d) => host === d || host.endsWith('.' + d));

/** A message when the link cannot be saved; '' when it can. */
export function validateUse(mode: UseMode, url: string, domains: string[] | null): string {
  if (mode === 'qr') return '';
  const u = url.trim();
  if (!u) return 'วิธีใช้คูปอง: กรุณาใส่ลิงก์';
  const host = hostOf(u);
  if (!host) return 'วิธีใช้คูปอง: ลิงก์ต้องขึ้นต้นด้วย https:// (ไม่รับแบบ myapp://)';
  if (domains && !allowed(host, domains)) return `วิธีใช้คูปอง: โดเมน ${host} ยังไม่อยู่ในรายการที่อนุญาต`;
  return '';
}

const CONFIRMS: [ConfirmBy, string, string][] = [
  ['both', 'สแกน QR หรือกรอกรหัสสาขา', 'พนักงานสแกน QR บนมือถือลูกค้าในเว็บร้าน หรือกรอกรหัสสาขาบนมือถือลูกค้า'],
  ['code', 'กรอกรหัสสาขาเท่านั้น', 'ไม่แสดง QR ให้สแกน พนักงานกรอกรหัสสาขาบนมือถือลูกค้า'],
];

export function UseFields({
  mode,
  url,
  setMode,
  setUrl,
  domains,
  confirmBy,
  setConfirmBy,
}: {
  mode: UseMode;
  url: string;
  setMode: (m: UseMode) => void;
  setUrl: (u: string) => void;
  domains: string[] | null; // null = still loading
  confirmBy: ConfirmBy;
  setConfirmBy: (c: ConfirmBy) => void;
}) {
  const problem = validateUse(mode, url, domains);
  return (
    <>
      <div className="choices" role="radiogroup" aria-label="วิธีใช้คูปอง">
        {MODES.map(([id, label, text]) => (
          <label key={id} className={`choice${mode === id ? ' on' : ''}`}>
            <input type="radio" name="use-mode" checked={mode === id} onChange={() => setMode(id)} />
            <span>
              <b>{label}</b>
              <span className="hint">{text}</span>
            </span>
          </label>
        ))}
      </div>
      {mode === 'qr' && (
        <div className="choices" role="radiogroup" aria-label="พนักงานยืนยันการใช้อย่างไร">
          <p className="muted small">พนักงานยืนยันการใช้อย่างไร</p>
          {CONFIRMS.map(([id, label, text]) => (
            <label key={id} className={`choice${confirmBy === id ? ' on' : ''}`}>
              <input type="radio" name="confirm-by" checked={confirmBy === id} onChange={() => setConfirmBy(id)} />
              <span>
                <b>{label}</b>
                <span className="hint">{text}</span>
              </span>
            </label>
          ))}
        </div>
      )}
      {mode !== 'qr' && (
        <>
          <label className="field">
            {mode === 'app' ? 'ลิงก์เปิดแอป' : 'ลิงก์เว็บไซต์'}{' '}
            <span className="hint">
              https:// เท่านั้น · ใส่ {CODE_SLOT} ตรงที่ต้องการให้เป็นรหัสคูปองของลูกค้า เช่น https://shop.example.com/cart?promo={CODE_SLOT}
            </span>
            <input
              type="url"
              inputMode="url"
              value={url}
              onChange={(e) => setUrl(e.target.value)}
              placeholder="https://"
              maxLength={2000}
              aria-invalid={!!url && !!problem}
            />
          </label>
          {url && problem && <p className="err small">{problem.replace('วิธีใช้คูปอง: ', '')}</p>}
          <p className="muted small">
            โดเมนที่อนุญาต: {domains == null ? 'กำลังโหลด…' : domains.length ? domains.join(', ') : 'ยังไม่มี'} · เจ้าของระบบเพิ่มได้ที่เมนูสถานะระบบ
            {!url.includes(CODE_SLOT) && ' · ลิงก์นี้ไม่มี {code}: ลูกค้าคัดลอกรหัสจากหน้าคูปองไปใส่เอง'}
          </p>
        </>
      )}
    </>
  );
}
