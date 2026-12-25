import { useEffect, useRef, useState, type FormEvent } from 'react';
import { ApiError, newLoginId, vendor, type AuthConfig } from './api';
import { withHuman } from './human';

// Sign in with the phone number and a code by SMS: the same account as in
// the SLUXPOP app.
export function Login({ joining, account, onDone }: { joining?: boolean; account?: boolean; onDone: () => Promise<void> }) {
  const [step, setStep] = useState<'phone' | 'code'>('phone');
  const [phone, setPhone] = useState('');
  const [code, setCode] = useState('');
  const [agree, setAgree] = useState(false);
  const [remember, setRemember] = useState(true);
  const [busy, setBusy] = useState(false);
  const [checking, setChecking] = useState(false); // the bot check, before the SMS: may take up to 25 s
  const [error, setError] = useState('');
  const [wait, setWait] = useState(0);
  const [config, setConfig] = useState<AuthConfig | null>(null);
  const codeRef = useRef<HTMLInputElement>(null);

  useEffect(() => {
    vendor.config().then(setConfig, () => undefined);
  }, []);
  useEffect(() => {
    if (wait <= 0) return;
    const t = setTimeout(() => setWait(wait - 1), 1000);
    return () => clearTimeout(t);
  }, [wait]);
  useEffect(() => {
    if (step === 'code') codeRef.current?.focus();
  }, [step]);

  const send = async (e?: FormEvent) => {
    e?.preventDefault();
    if (!agree) {
      setError('กรุณายอมรับข้อกำหนดการใช้งานและนโยบายความเป็นส่วนตัวก่อน');
      return;
    }
    setBusy(true);
    setError('');
    try {
      setChecking(true);
      const r = await withHuman(() => {
        setChecking(false);
        return vendor.sendCode(phone);
      });
      setWait(r.resendIn);
      setCode('');
      setStep('code');
    } catch (x) {
      const err = x as ApiError;
      if (err.code === 'otp_cooldown' && err.extra?.retryAfter) {
        setWait(err.extra.retryAfter);
        setStep('code');
      }
      setError(err.message);
    } finally {
      setChecking(false);
      setBusy(false);
    }
  };

  const verify = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError('');
    try {
      await vendor.verify(code.trim(), remember);
      await onDone();
    } catch (x) {
      const err = x as ApiError;
      if (err.code === 'otp_expired' || err.code === 'otp_too_many_tries') {
        newLoginId();
        setStep('phone');
      }
      setError(err.message);
      setBusy(false);
    }
  };

  return (
    <main className="center narrow">
      <div className="brand big">
        <span className="dot" aria-hidden="true" />
        SLUXPOP <span className="muted">{account ? 'บัญชีร้าน' : 'สำหรับร้าน'}</span>
      </div>
      <h1>{joining ? 'เข้าระบบเพื่อรับคำเชิญจากร้าน' : account ? 'เข้าระบบร้าน' : 'เข้าระบบหลังบ้านร้าน'}</h1>
      <p className="muted">
        {account
          ? 'ใช้เบอร์มือถือที่ผูกกับร้าน เข้าครั้งเดียวใช้ได้ทั้งบัญชีร้านและหลังบ้านร้าน'
          : 'ใช้เบอร์มือถือเดียวกับที่ใช้ในแอป SLUXPOP ถ้ายังไม่เคยใช้ ระบบจะสร้างบัญชีให้'}
      </p>

      {step === 'phone' ? (
        <form className="card form" onSubmit={send}>
          <label className="field">
            <span>เบอร์มือถือ</span>
            <input
              inputMode="tel"
              autoComplete="tel-national"
              placeholder="0812345678"
              maxLength={12}
              value={phone}
              onChange={(e) => setPhone(e.target.value)}
              required
            />
          </label>
          <label className="check-line">
            <input type="checkbox" checked={agree} onChange={(e) => setAgree(e.target.checked)} />
            <span>
              ยอมรับ{' '}
              {config?.termsUrl ? (
                <a href={config.termsUrl} target="_blank" rel="noopener">
                  ข้อกำหนดการใช้งาน
                </a>
              ) : (
                'ข้อกำหนดการใช้งาน'
              )}{' '}
              และ{' '}
              {config?.privacyUrl ? (
                <a href={config.privacyUrl} target="_blank" rel="noopener">
                  นโยบายความเป็นส่วนตัว
                </a>
              ) : (
                'นโยบายความเป็นส่วนตัว'
              )}
            </span>
          </label>
          {error && (
            <p className="alert bad" role="alert">
              {error}
            </p>
          )}
          <button className="btn" disabled={busy}>
            {checking ? 'กำลังตรวจว่าไม่ใช่บอท…' : busy ? 'กำลังส่ง…' : 'ส่งรหัสทาง SMS'}
          </button>
          {checking && <p className="muted small">ปกติไม่กี่วินาที ถ้าไม่ผ่านใน 25 วินาที ระบบจะบอกสาเหตุ</p>}
        </form>
      ) : (
        <form className="card form" onSubmit={verify}>
          <p>
            ส่งรหัส 6 หลักไปที่ <strong>{phone}</strong> แล้ว{' '}
            <button type="button" className="link" onClick={() => setStep('phone')}>
              เปลี่ยนเบอร์
            </button>
          </p>
          <label className="field">
            <span>รหัสจาก SMS</span>
            <input
              ref={codeRef}
              inputMode="numeric"
              autoComplete="one-time-code"
              pattern="[0-9]{4,8}"
              maxLength={8}
              value={code}
              onChange={(e) => setCode(e.target.value.replace(/\D/g, ''))}
              required
            />
          </label>
          <label className="check-line">
            <input type="checkbox" checked={remember} onChange={(e) => setRemember(e.target.checked)} />
            <span>จำการเข้าระบบในเครื่องนี้ (ไม่ต้องติ๊กถ้าเป็นเครื่องที่คนอื่นใช้ด้วย)</span>
          </label>
          {error && (
            <p className="alert bad" role="alert">
              {error}
            </p>
          )}
          <button className="btn" disabled={busy || code.length < 4}>
            {busy ? 'กำลังตรวจ…' : 'เข้าระบบ'}
          </button>
          <button type="button" className="btn ghost" disabled={busy || wait > 0} onClick={() => void send()}>
            {wait > 0 ? `ขอรหัสใหม่ได้ใน ${wait} วินาที` : 'ขอรหัสใหม่'}
          </button>
        </form>
      )}
    </main>
  );
}
