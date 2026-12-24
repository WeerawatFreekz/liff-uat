// Picture for a campaign or a banner: upload a file (stored in our R2
// bucket), or paste a link when uploads are not set up on this server.
import { useEffect, useRef, useState } from 'react';
import { api, auth } from './api';

const MAX_SIDE = 1600; // same as the API; shrinking here keeps uploads small

let uploadsOn: Promise<boolean> | null = null;
function uploadsEnabled(): Promise<boolean> {
  uploadsOn ??= auth.me().then((m) => !!m.imageUploads).catch(() => ((uploadsOn = null), false));
  return uploadsOn;
}

// Resize in the browser first: phone photos are often 5–10 MB. Drawing on a
// canvas also applies the photo's rotation, which the server cannot see once
// the file's metadata is gone. The API decodes and encodes it again anyway.
async function shrink(file: File): Promise<Blob> {
  const bmp = await createImageBitmap(file);
  const scale = Math.min(1, MAX_SIDE / Math.max(bmp.width, bmp.height));
  const canvas = document.createElement('canvas');
  canvas.width = Math.max(1, Math.round(bmp.width * scale));
  canvas.height = Math.max(1, Math.round(bmp.height * scale));
  canvas.getContext('2d')!.drawImage(bmp, 0, 0, canvas.width, canvas.height);
  bmp.close();
  const type = file.type === 'image/jpeg' ? 'image/jpeg' : 'image/png'; // PNG keeps transparency
  return new Promise((resolve, reject) =>
    canvas.toBlob((b) => (b ? resolve(b) : reject(new Error('อ่านรูปไม่ได้'))), type, 0.92),
  );
}

export function toBase64(blob: Blob): Promise<string> {
  return new Promise((resolve, reject) => {
    const r = new FileReader();
    r.onload = () => resolve(String(r.result).split(',', 2)[1] ?? '');
    r.onerror = () => reject(new Error('อ่านไฟล์ไม่ได้'));
    r.readAsDataURL(blob);
  });
}

export function ImageField({
  label = 'รูป',
  value,
  onChange,
  hint,
  wide,
}: {
  label?: string;
  value: string;
  onChange: (url: string) => void;
  hint: string;
  wide?: boolean; // banner (16:9) instead of campaign (1:1)
}) {
  const [enabled, setEnabled] = useState<boolean | null>(null);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState('');
  const input = useRef<HTMLInputElement>(null);

  useEffect(() => {
    uploadsEnabled().then(setEnabled);
  }, []);

  async function pick(e: React.ChangeEvent<HTMLInputElement>) {
    const file = e.target.files?.[0];
    e.target.value = '';
    if (!file) return;
    if (!/^image\/(jpeg|png|gif|webp)$/.test(file.type)) {
      setErr('รองรับเฉพาะไฟล์ JPG, PNG, GIF หรือ WebP');
      return;
    }
    setErr('');
    setBusy(true);
    try {
      const res = await api.uploadImage(await toBase64(await shrink(file)));
      onChange(res.url);
    } catch (x) {
      setErr((x as Error).message || 'อัปโหลดไม่สำเร็จ');
    } finally {
      setBusy(false);
    }
  }

  const showPreview = /^(https:\/\/\S+|data:image\/[\w+.-]+;base64,)/.test(value);
  return (
    <div className="field">
      <span>
        {label} <span className="hint">{hint}</span>
      </span>
      {enabled === false && (
        <input value={value} onChange={(e) => onChange(e.target.value)} placeholder="https://…" />
      )}
      {showPreview && <img className={wide ? 'preview banner-preview' : 'preview'} src={value} alt="" />}
      {enabled && (
        <div className="image-actions">
          <input ref={input} type="file" accept="image/jpeg,image/png,image/gif,image/webp" hidden onChange={pick} />
          <button type="button" className="btn ghost small" disabled={busy} onClick={() => input.current?.click()}>
            {busy ? 'กำลังอัปโหลด…' : value ? 'เปลี่ยนรูป' : 'อัปโหลดรูป'}
          </button>
          {value && !busy && (
            <button type="button" className="btn ghost small" onClick={() => onChange('')}>
              ลบรูป
            </button>
          )}
        </div>
      )}
      {err && <span className="err">{err}</span>}
    </div>
  );
}
