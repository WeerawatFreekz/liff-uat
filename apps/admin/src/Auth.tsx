import { useEffect, useState, type FormEvent } from 'react';
import QRCode from 'qrcode';
import { ApiError, auth, type Me } from './api';

const msg = (e: unknown) => (e instanceof Error ? e.message : String(e));
const digits = (v: string) => v.replace(/\D/g, '').slice(0, 6);

// Sign-in: email + password, then the 6-digit code (or a recovery code).
export function Login({ onDone }: { onDone: (me: Me) => void }) {
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [mfaToken, setMfaToken] = useState('');
  const [code, setCode] = useState('');
  const [useRecovery, setUseRecovery] = useState(false);
  const [err, setErr] = useState('');
  const [busy, setBusy] = useState(false);

  async function submitPassword(e: FormEvent) {
    e.preventDefault();
    setErr('');
    setBusy(true);
    try {
      const r = await auth.login(email, password);
      setPassword(''); // not kept in memory longer than needed
      setMfaToken(r.mfaToken);
    } catch (x) {
      setErr(msg(x));
    } finally {
      setBusy(false);
    }
  }

  async function submitCode(e: FormEvent) {
    e.preventDefault();
    setErr('');
    setBusy(true);
    try {
      await auth.mfa(mfaToken, code.trim());
      onDone(await auth.me());
    } catch (x) {
      setCode('');
      if (x instanceof ApiError && x.code === 'mfa_expired') {
        setMfaToken('');
      }
      setErr(msg(x));
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="login">
      {!mfaToken ? (
        <form className="card form" onSubmit={submitPassword}>
          <div>
            <h1>Admin Console</h1>
            <p className="muted small">เข้าสู่ระบบด้วยอีเมลและรหัสผ่าน</p>
          </div>
          <label className="field">
            อีเมล
            <input type="email" autoComplete="username" value={email} onChange={(e) => setEmail(e.target.value)} autoFocus />
          </label>
          <label className="field">
            รหัสผ่าน
            <input
              type="password"
              autoComplete="current-password"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
            />
          </label>
          {err && <p className="err">{err}</p>}
          <button className="btn" disabled={busy || !email || !password}>
            {busy ? 'กำลังตรวจสอบ…' : 'ถัดไป'}
          </button>
        </form>
      ) : (
        <form className="card form" onSubmit={submitCode}>
          <div>
            <h1>ยืนยันตัวตน</h1>
            <p className="muted small">
              {useRecovery
                ? 'กรอก recovery code 1 ชุด (ใช้ได้ครั้งเดียว)'
                : 'กรอกรหัส 6 หลักจากแอป Authenticator'}
            </p>
          </div>
          {useRecovery ? (
            <input
              key="recovery"
              autoComplete="off"
              placeholder="XXXXX-XXXXX"
              value={code}
              onChange={(e) => setCode(e.target.value.toUpperCase().slice(0, 11))}
              autoFocus
            />
          ) : (
            <CodeInput key="totp" value={code} onChange={setCode} />
          )}
          {err && <p className="err">{err}</p>}
          <button className="btn" disabled={busy || (useRecovery ? code.length < 10 : code.length !== 6)}>
            {busy ? 'กำลังตรวจสอบ…' : 'เข้าสู่ระบบ'}
          </button>
          <div className="row" style={{ justifyContent: 'space-between' }}>
            <button
              type="button"
              className="btn link small"
              onClick={() => {
                setUseRecovery(!useRecovery);
                setCode('');
                setErr('');
              }}
            >
              {useRecovery ? 'ใช้รหัสจากแอปแทน' : 'ไม่มีมือถือ? ใช้ recovery code'}
            </button>
            <button
              type="button"
              className="btn link small"
              onClick={() => {
                setMfaToken('');
                setCode('');
                setErr('');
              }}
            >
              ‹ กลับ
            </button>
          </div>
          {useRecovery && (
            <p className="muted small">ไม่มีทั้งมือถือและ recovery code? ให้ผู้ดูแลระบบกด Reset MFA ที่หน้า "ผู้ใช้งาน" แล้วส่งลิงก์ตั้งค่าให้คุณ</p>
          )}
        </form>
      )}
    </div>
  );
}

/** The 6-digit code of the authenticator app. */
export function CodeInput({ value, onChange }: { value: string; onChange: (v: string) => void }) {
  return (
    <input
      className="code"
      inputMode="numeric"
      autoComplete="one-time-code"
      placeholder="000000"
      value={value}
      onChange={(e) => onChange(digits(e.target.value))}
      autoFocus
    />
  );
}

export function RecoveryCodes({ email, codes }: { email: string; codes: string[] }) {
  function downloadCodes() {
    const text = `Admin Console recovery codes for ${email}\nEach code works once.\n\n${codes.join('\n')}\n`;
    const a = document.createElement('a');
    a.href = URL.createObjectURL(new Blob([text], { type: 'text/plain' }));
    a.download = 'admin-recovery-codes.txt';
    a.click();
    URL.revokeObjectURL(a.href);
  }
  return (
    <>
      <div className="codes">
        {codes.map((c) => (
          <code key={c}>{c}</code>
        ))}
      </div>
      <div className="row">
        <button type="button" className="btn ghost small" onClick={() => navigator.clipboard.writeText(codes.join('\n'))}>
          คัดลอก
        </button>
        <button type="button" className="btn ghost small" onClick={downloadCodes}>
          ดาวน์โหลด .txt
        </button>
      </div>
    </>
  );
}

// First-time setup (or reset) from the link an owner makes in the console, or
// `api -admin-invite` prints. Link kind mfa: the password stays, only the authenticator is replaced.
export function Setup({ token, onDone }: { token: string; onDone: () => void }) {
  const [email, setEmail] = useState('');
  const [minPw, setMinPw] = useState(12);
  const [mfaOnly, setMfaOnly] = useState(false);
  const [step, setStep] = useState<'loading' | 'invalid' | 'password' | 'pair' | 'codes'>('loading');
  const [pw, setPw] = useState('');
  const [pw2, setPw2] = useState('');
  const [secret, setSecret] = useState('');
  const [qr, setQr] = useState('');
  const [code, setCode] = useState('');
  const [codes, setCodes] = useState<string[]>([]);
  const [saved, setSaved] = useState(false);
  const [err, setErr] = useState('');
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    auth
      .setupCheck(token)
      .then((r) => {
        setEmail(r.email);
        setMinPw(r.minPassword);
        setMfaOnly(r.kind === 'mfa');
        setStep('password');
      })
      .catch((x) => {
        setErr(msg(x));
        setStep('invalid');
      });
  }, [token]);

  async function submitPassword(e: FormEvent) {
    e.preventDefault();
    setErr('');
    if (!mfaOnly && pw.length < minPw) return setErr(`รหัสผ่านต้องยาวอย่างน้อย ${minPw} ตัวอักษร`);
    if (!mfaOnly && pw !== pw2) return setErr('รหัสผ่านทั้งสองช่องไม่ตรงกัน');
    setBusy(true);
    try {
      const r = await auth.setupStart(token, pw);
      setPw('');
      setPw2('');
      setSecret(r.secret);
      // Drawn in the browser: the secret is never sent to a QR service.
      setQr(await QRCode.toDataURL(r.otpauthUri, { margin: 1, width: 220 }));
      setStep('pair');
    } catch (x) {
      setErr(msg(x));
    } finally {
      setBusy(false);
    }
  }

  async function submitCode(e: FormEvent) {
    e.preventDefault();
    setErr('');
    setBusy(true);
    try {
      const r = await auth.setupFinish(token, code);
      setSecret('');
      setQr('');
      setCodes(r.recoveryCodes);
      setStep('codes');
    } catch (x) {
      setCode('');
      setErr(msg(x));
      if (x instanceof ApiError && x.code === 'setup_expired') setStep('password');
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="login">
      <div className="card form" style={{ maxWidth: 440 }}>
        <div>
          <h1>{mfaOnly ? 'ตั้งค่า MFA ใหม่' : 'ตั้งค่าบัญชี Admin'}</h1>
          {email && <p className="muted small">{email}</p>}
        </div>

        {step === 'loading' && <p className="muted">กำลังตรวจสอบลิงก์…</p>}
        {step === 'invalid' && <p className="err">{err}</p>}

        {step === 'password' && (
          <form className="form" onSubmit={submitPassword}>
            <p className="small">
              {mfaOnly
                ? 'ขั้นที่ 1/3: ยืนยันด้วยรหัสผ่านเดิมของคุณ'
                : `ขั้นที่ 1/3: ตั้งรหัสผ่าน (อย่างน้อย ${minPw} ตัวอักษร ใช้วลียาวๆ จำง่ายได้)`}
            </p>
            <input type="email" autoComplete="username" value={email} readOnly hidden />
            <label className="field">
              {mfaOnly ? 'รหัสผ่านเดิม' : 'รหัสผ่านใหม่'}
              <input type="password" autoComplete={mfaOnly ? 'current-password' : 'new-password'} value={pw} onChange={(e) => setPw(e.target.value)} autoFocus />
            </label>
            {!mfaOnly && (
              <label className="field">
                ยืนยันรหัสผ่าน
                <input type="password" autoComplete="new-password" value={pw2} onChange={(e) => setPw2(e.target.value)} />
              </label>
            )}
            {err && <p className="err">{err}</p>}
            <button className="btn" disabled={busy || !pw || (!mfaOnly && !pw2)}>
              {busy ? 'กำลังตรวจสอบ…' : 'ถัดไป'}
            </button>
          </form>
        )}

        {step === 'pair' && (
          <form className="form" onSubmit={submitCode}>
            <p className="small">
              ขั้นที่ 2/3: เปิดแอป Authenticator (Google Authenticator, Microsoft Authenticator, 1Password ฯลฯ)
              แล้วสแกน QR นี้
            </p>
            {qr && <img src={qr} alt="QR สำหรับแอป Authenticator" width={220} height={220} style={{ alignSelf: 'center' }} />}
            <details>
              <summary className="small muted">สแกนไม่ได้? ใส่รหัสเอง</summary>
              <code style={{ wordBreak: 'break-all', fontSize: '0.9rem' }}>{secret}</code>
            </details>
            <label className="field">
              รหัส 6 หลักที่แอปแสดง
              <CodeInput value={code} onChange={setCode} />
            </label>
            {err && <p className="err">{err}</p>}
            <button className="btn" disabled={busy || code.length !== 6}>
              {busy ? 'กำลังตรวจสอบ…' : 'ยืนยัน'}
            </button>
          </form>
        )}

        {step === 'codes' && (
          <div className="form">
            <p className="small">
              ขั้นที่ 3/3: เก็บ <b>recovery codes</b> ไว้ที่ปลอดภัย (เช่น password manager)
              ใช้แทนรหัส 6 หลักได้เมื่อมือถือหาย แต่ละชุดใช้ได้ครั้งเดียว และจะไม่แสดงอีก
            </p>
            <RecoveryCodes email={email} codes={codes} />
            <label className="row small" style={{ fontWeight: 400 }}>
              <input type="checkbox" checked={saved} onChange={(e) => setSaved(e.target.checked)} style={{ width: 'auto' }} />
              ฉันเก็บ recovery codes ไว้แล้ว
            </label>
            <button className="btn" disabled={!saved} onClick={onDone}>
              ไปหน้าเข้าสู่ระบบ
            </button>
          </div>
        )}
      </div>
    </div>
  );
}
