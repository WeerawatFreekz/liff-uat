// The time that starts when the customer taps "use this coupon", and what
// happens when it ends. Not the time after claiming (ระยะเวลาหลังกดรับ).
import type { TimerEnd } from './api';

export type Timer = { on: boolean; n: string; end: TimerEnd };

export const timerOk = (t: Timer) => !t.on || (Number.isInteger(Number(t.n)) && Number(t.n) >= 1 && Number(t.n) <= 1440);

const ENDS: [TimerEnd, string, string][] = [
  ['used', 'นับเป็นใช้แล้ว', 'ระบบประทับ "ใช้แล้ว" ให้เอง สิทธิ์ไม่กลับเข้าคูปอง'],
  ['expired_keep', 'หมดอายุ ไม่คืนสิทธิ์', 'ขึ้น "หมดเวลา" ไม่นับเป็นการใช้ สิทธิ์นั้นหมดไป คนอื่นรับแทนไม่ได้'],
  ['expired', 'หมดอายุ คืนสิทธิ์', 'ขึ้น "หมดเวลา" ไม่นับเป็นการใช้ สิทธิ์และรหัสกลับเข้าคูปองให้คนอื่นรับ'],
];

const END_TEXT: Record<TimerEnd, string> = {
  used: 'นับเป็นใช้แล้ว',
  expired_keep: 'หมดอายุ ไม่คืนสิทธิ์เข้าคูปอง',
  expired: 'หมดอายุ คืนสิทธิ์เข้าคูปอง',
};

export const timerText = (minutes: number, end: TimerEnd) => `กดใช้แล้วมีเวลา ${minutes.toLocaleString('th-TH')} นาที จากนั้น${END_TEXT[end]}`;

export function TimerFields({ value, onChange, editing }: { value: Timer; onChange: (t: Timer) => void; editing: boolean }) {
  const set = (v: Partial<Timer>) => onChange({ ...value, ...v });
  return (
    <>
      <div className="choices" role="radiogroup" aria-label="เวลาหลังกดใช้">
        <label className={`choice${value.on ? '' : ' on'}`}>
          <input type="radio" name="timer-on" checked={!value.on} onChange={() => set({ on: false })} />
          <span>
            <b>ไม่จับเวลา</b>
            <span className="hint">เปิดคูปองไว้ได้จนกว่าจะยืนยันการใช้ หรือหมดเขต</span>
          </span>
        </label>
        <label className={`choice${value.on ? ' on' : ''}`}>
          <input type="radio" name="timer-on" checked={value.on} onChange={() => set({ on: true })} />
          <span>
            <b>จับเวลาหลังกดใช้</b>
            <span className="hint">รหัสจะแสดงเมื่อลูกค้ากดใช้ แล้วเริ่มนับถอยหลัง</span>
          </span>
        </label>
      </div>
      {value.on && (
        <>
          <label className="field">
            มีเวลาใช้กี่นาที
            <input
              type="number"
              min={1}
              max={1440}
              step={1}
              value={value.n}
              onChange={(e) => set({ n: e.target.value })}
              aria-invalid={!timerOk(value)}
            />
          </label>
          <div className="quick">
            <span className="muted small">เลือกเร็ว</span>
            {[5, 10, 15, 30, 60].map((m) => (
              <button key={m} type="button" className="chip" onClick={() => set({ n: String(m) })}>
                {m} นาที
              </button>
            ))}
          </div>
          {!timerOk(value) && <p className="err small">ใส่เวลา 1 ถึง 1,440 นาที</p>}
          <p className="muted small">เมื่อหมดเวลา</p>
          <div className="choices" role="radiogroup" aria-label="เมื่อหมดเวลา">
            {ENDS.map(([id, label, text]) => (
              <label key={id} className={`choice${value.end === id ? ' on' : ''}`}>
                <input type="radio" name="timer-end" checked={value.end === id} onChange={() => set({ end: id })} />
                <span>
                  <b>{label}</b>
                  <span className="hint">{text}</span>
                </span>
              </label>
            ))}
          </div>
          {timerOk(value) && (
            <p className="sum">
              {timerText(Number(value.n), value.end)} ระหว่างนั้นพนักงานยังกดยืนยันได้ตามปกติ
              {editing && (
                <>
                  <br />
                  การแก้มีผลกับคนที่กดใช้หลังจากนี้
                </>
              )}
            </p>
          )}
        </>
      )}
    </>
  );
}
