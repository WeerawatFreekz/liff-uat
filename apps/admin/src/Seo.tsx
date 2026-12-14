// What Google and link previews (LINE, Facebook) show of the customers' app
// on the web: seo.go puts it into the page.
import { useEffect, useState, type FormEvent } from 'react';
import { api, type SeoSettings, type SeoView } from './api';
import ownPicture from '../../liff/public/og.png';
import { ImageField } from './ImageField';

const fmt = (iso: string) => new Intl.DateTimeFormat('th-TH', { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(iso));

// How long it is against what is usually shown whole.
const Count = ({ text, good }: { text: string; good: number }) => (
  <span className="muted small">
    {[...text].length} ตัวอักษร {[...text].length > good ? `ยาวกว่าที่แนะนำ (${good}) ท้ายข้อความอาจถูกตัด` : `แนะนำไม่เกิน ${good}`}
  </span>
);

export function Seo({ notify, onAuthError }: { notify: (m: string) => void; onAuthError: (e: unknown) => boolean }) {
  const [view, setView] = useState<SeoView | null>(null);
  const [form, setForm] = useState<SeoSettings | null>(null);
  const [err, setErr] = useState('');
  const [busy, setBusy] = useState(false);

  const show = (v: SeoView) => {
    setView(v);
    setForm({
      title: v.title,
      description: v.description,
      imageUrl: v.imageUrl,
      indexed: v.indexed,
      googleVerification: v.googleVerification,
    });
  };
  useEffect(() => {
    api
      .seo()
      .then(show)
      .catch((e) => !onAuthError(e) && setErr((e as Error).message));
  }, [onAuthError]);

  if (!form || !view) return <main className="page narrow">{err ? <p className="err">{err}</p> : <p className="muted">กำลังโหลด…</p>}</main>;
  const set = (patch: Partial<SeoSettings>) => setForm({ ...form, ...patch });
  const host = view.siteUrl.replace(/^https?:\/\//, '');

  async function save(e: FormEvent) {
    e.preventDefault();
    if (!form) return;
    setBusy(true);
    setErr('');
    try {
      show(await api.saveSeo(form));
      notify('บันทึก SEO แล้ว');
    } catch (x) {
      if (!onAuthError(x)) setErr((x as Error).message);
    } finally {
      setBusy(false);
    }
  }

  return (
    <main className="page narrow">
      <div className="head">
        <div>
          <h1>SEO และการแชร์</h1>
          <p className="muted small">ข้อความและรูปที่คนเห็นเมื่อค้นเจอ {host} บน Google หรือแชร์ลิงก์ใน LINE และ Facebook</p>
        </div>
      </div>
      <form className="card form" onSubmit={save}>
        <label className="field">
          ชื่อเว็บ (Title)
          <input value={form.title} onChange={(e) => set({ title: e.target.value })} maxLength={100} required />
          <Count text={form.title} good={60} />
        </label>
        <label className="field">
          คำอธิบาย (Description)
          <textarea rows={3} value={form.description} onChange={(e) => set({ description: e.target.value })} maxLength={300} required />
          <Count text={form.description} good={155} />
        </label>
        <ImageField
          value={form.imageUrl}
          onChange={(imageUrl) => set({ imageUrl })}
          hint="1200 × 630 px สำหรับการแชร์ ไม่ใส่ = รูป SLUXPOP ที่ระบบเตรียมไว้"
          wide
        />
        <div className="field">
          <label className="check-line">
            <input type="checkbox" checked={form.indexed} onChange={(e) => set({ indexed: e.target.checked })} />
            <span>ให้ Google แสดงเว็บนี้ในผลค้นหา</span>
          </label>
          <span className="muted small">เปิดเฉพาะเว็บจริง เว็บทดสอบ (UAT) ให้ปิดไว้</span>
        </div>
        <label className="field">
          <span>
            รหัสยืนยัน Google Search Console <span className="hint">ไม่บังคับ</span>
          </span>
          <input
            value={form.googleVerification}
            onChange={(e) => set({ googleVerification: e.target.value })}
            maxLength={300}
            placeholder="วางแท็ก HTML หรือเฉพาะรหัสก็ได้"
            autoComplete="off"
            spellCheck={false}
          />
        </label>

        <h2>ตัวอย่าง</h2>
        <div className="seo-previews">
          <div className="seo-google" aria-label="ตัวอย่างบน Google">
            <span className="small">{host}</span>
            <strong>{form.title}</strong>
            <p className="small">{form.description}</p>
          </div>
          <div className="seo-share" aria-label="ตัวอย่างเมื่อแชร์ลิงก์">
            <img src={form.imageUrl || ownPicture} alt="" />
            <div>
              <strong>{form.title}</strong>
              <p className="small">{form.description}</p>
              <span className="small">{host}</span>
            </div>
          </div>
        </div>
        {err && (
          <p className="err" role="alert">
            {err}
          </p>
        )}
        <div className="row">
          <button className="btn" disabled={busy}>
            {busy ? 'กำลังบันทึก…' : 'บันทึก'}
          </button>
          {view.updatedBy && (
            <span className="muted small">
              แก้ล่าสุด {fmt(view.updatedAt)} โดย {view.updatedBy}
            </span>
          )}
        </div>
      </form>
    </main>
  );
}
