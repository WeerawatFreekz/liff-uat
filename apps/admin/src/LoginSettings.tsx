// How long a customer's sign-in lasts, the youngest age, the links next to
// the consent box, and how many SMS were sent a day. Owners only
// (admin_login.go); every save is in the audit log.
import { useEffect, useState, type FormEvent } from 'react';
import { api, type LoginSettings as Settings, type LoginSettingsView } from './api';

const fmt = (iso: string) => new Intl.DateTimeFormat('th-TH', { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(iso));
const day = (d: string) =>
  new Intl.DateTimeFormat('th-TH', { weekday: 'short', day: 'numeric', month: 'short' }).format(new Date(`${d}T00:00:00+07:00`));

function NumberField({
  label,
  hint,
  value,
  set,
  min,
  max,
  unit,
}: {
  label: string;
  hint?: string;
  value: number;
  set: (n: number) => void;
  min: number;
  max: number;
  unit: string;
}) {
  return (
    <label>
      {label}
      <span className="row" style={{ alignItems: 'center', gap: 8 }}>
        <input
          type="number"
          min={min}
          max={max}
          value={value}
          onChange={(e) => set(Number(e.target.value))}
          style={{ width: 120 }}
          required
        />
        <span className="muted small">{unit}</span>
      </span>
      {hint && <span className="muted small">{hint}</span>}
    </label>
  );
}

export function LoginSettings({ notify, onAuthError }: { notify: (m: string) => void; onAuthError: (e: unknown) => boolean }) {
  const [view, setView] = useState<LoginSettingsView | null>(null);
  const [form, setForm] = useState<Settings | null>(null);
  const [err, setErr] = useState('');
  const [busy, setBusy] = useState(false);

  const show = (v: LoginSettingsView) => {
    setView(v);
    setForm({
      webIdleMinutes: v.webIdleMinutes,
      webMaxDays: v.webMaxDays,
      webShortMinutes: v.webShortMinutes,
      lineMaxDays: v.lineMaxDays,
      minAge: v.minAge,
      termsUrl: v.termsUrl,
      privacyUrl: v.privacyUrl,
    });
  };

  useEffect(() => {
    api
      .loginSettings()
      .then(show)
      .catch((e) => !onAuthError(e) && setErr((e as Error).message));
  }, [onAuthError]);

  if (!form || !view) {
    return <main className="page narrow">{err ? <p className="err">{err}</p> : <p className="muted">กำลังโหลด…</p>}</main>;
  }
  const set = (patch: Partial<Settings>) => setForm({ ...form, ...patch });
  const idleDays = form.webIdleMinutes / 1440;

  async function save(e: FormEvent) {
    e.preventDefault();
    if (!form) return;
    setBusy(true);
    setErr('');
    try {
      show(await api.saveLoginSettings(form));
      notify('บันทึกการตั้งค่าการเข้าสู่ระบบแล้ว');
    } catch (x) {
      if (!onAuthError(x)) setErr((x as Error).message);
    } finally {
      setBusy(false);
    }
  }

  const sent = view.sms.reduce((n, d) => n + d.sent, 0);
  return (
    <main className="page narrow">
      <form className="card form" onSubmit={save}>
        <h2>ระยะเวลาเข้าสู่ระบบของลูกค้า</h2>
        <p className="muted small">
          ลูกค้าเข้าสู่ระบบด้วยเบอร์และรหัส OTP ทั้งใน LINE และบนเว็บ เมื่อหมดเวลาต้องขอ OTP ใหม่ (เสียค่า SMS ทุกครั้ง) ค่าเริ่มต้นอิงมาตรฐาน NIST SP 800-63B ระดับ
          AAL1 คือยืนยันตัวตนใหม่อย่างน้อยทุก 30 วัน การเปลี่ยนค่ามีผลกับการเข้าสู่ระบบครั้งถัดไป
        </p>
        <h3>บนเว็บ (app.sluxpop.com)</h3>
        <div className="grid2">
          <NumberField
            label="ติ๊ก “จดจำเครื่องนี้”: ไม่ได้ใช้งานติดต่อกัน"
            hint={`= ${idleDays >= 1 ? `${Math.round(idleDays * 10) / 10} วัน` : `${form.webIdleMinutes} นาที`}`}
            value={form.webIdleMinutes}
            set={(n) => set({ webIdleMinutes: n })}
            min={5}
            max={43200}
            unit="นาที"
          />
          <NumberField
            label="อายุสูงสุดนับจาก OTP"
            hint="หมดแม้ใช้งานทุกวัน"
            value={form.webMaxDays}
            set={(n) => set({ webMaxDays: n })}
            min={1}
            max={365}
            unit="วัน"
          />
          <NumberField
            label="ไม่ติ๊ก “จดจำเครื่องนี้”: ไม่ได้ใช้งานติดต่อกัน"
            hint="และหมดเมื่อปิด browser (เครื่องที่ใช้ร่วมกับผู้อื่น)"
            value={form.webShortMinutes}
            set={(n) => set({ webShortMinutes: n })}
            min={5}
            max={1440}
            unit="นาที"
          />
        </div>
        <h3>ใน LINE</h3>
        <div className="grid2">
          <NumberField
            label="อายุสูงสุดนับจาก OTP"
            hint="ถ้าเปิดด้วยบัญชี LINE อื่นที่ไม่ได้ผูกกับเบอร์ จะขอ OTP ทันที"
            value={form.lineMaxDays}
            set={(n) => set({ lineMaxDays: n })}
            min={1}
            max={365}
            unit="วัน"
          />
        </div>
        <h3>ผู้ใช้และความยินยอม</h3>
        <div className="grid2">
          <NumberField
            label="อายุขั้นต่ำของผู้ใช้"
            hint="0 = ไม่จำกัด ควรให้ DPO เป็นผู้กำหนด (PDPA: อายุต่ำกว่า 10 ปีต้องได้รับความยินยอมจากผู้ปกครองเสมอ)"
            value={form.minAge}
            set={(n) => set({ minAge: n })}
            min={0}
            max={25}
            unit="ปี"
          />
        </div>
        <label>
          ลิงก์ข้อกำหนดการใช้งาน
          <input type="url" placeholder="https://" value={form.termsUrl} onChange={(e) => set({ termsUrl: e.target.value })} />
        </label>
        <label>
          ลิงก์นโยบายความเป็นส่วนตัว
          <input type="url" placeholder="https://" value={form.privacyUrl} onChange={(e) => set({ privacyUrl: e.target.value })} />
        </label>
        <p className="muted small">แสดงใต้ช่องยอมรับในหน้าเข้าสู่ระบบ ว่างไว้ = ไม่แสดงลิงก์</p>
        {err && <p className="err">{err}</p>}
        <div className="row" style={{ alignItems: 'center' }}>
          <button className="btn" disabled={busy}>
            {busy ? 'กำลังบันทึก…' : 'บันทึก'}
          </button>
          {view.updatedBy && (
            <span className="muted small">
              แก้ไขล่าสุดโดย {view.updatedBy} เมื่อ {fmt(view.updatedAt)}
            </span>
          )}
        </div>
      </form>

      <section className="card form">
        <h2>SMS ที่ส่ง (14 วันล่าสุด)</h2>
        <p className="muted small">นับเฉพาะ SMS รหัส OTP ที่ผู้ให้บริการรับไปส่งสำเร็จ รวม {sent.toLocaleString('th-TH')} ข้อความ</p>
        <table className="plain-list small">
          <tbody>
            {view.sms.map((d) => (
              <tr key={d.day}>
                <td>{day(d.day)}</td>
                <td style={{ textAlign: 'right' }}>{d.sent.toLocaleString('th-TH')}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </section>
    </main>
  );
}
