// Who may use this console (Super Admin only), and the signed-in person's own
// account. Every change asks for the 6-digit code of the person making it.
import { useCallback, useEffect, useState, type FormEvent } from 'react';
import { api, auth, type AdminRole, type AdminUser, type Me, type RoleView, type SetupLink } from './api';
import { CodeInput, RecoveryCodes } from './Auth';

const fmt = (iso: string) => new Intl.DateTimeFormat('th-TH', { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(iso));

type Action = 'mfa' | 'full' | 'role' | 'disable';

/** What the action is called, and what it does, for this account. */
function describe(u: AdminUser, a: Action, roleName: (id: string) => string): { title: string; text: string; danger?: boolean } {
  switch (a) {
    case 'mfa':
      return {
        title: 'Reset MFA',
        text: 'ใช้เมื่อมือถือหายและไม่มี recovery code แอป Authenticator และ recovery code เดิมใช้ไม่ได้ทันที บัญชีนี้ออกจากระบบทุกเครื่อง รหัสผ่านเดิมยังใช้ได้ และต้องใช้ตอนเปิดลิงก์ (ลิงก์อยู่ได้ 24 ชั่วโมง)',
      };
    case 'full':
      return u.status === 'disabled'
        ? { title: 'เปิดบัญชีอีกครั้ง', text: 'ผู้ใช้ตั้งรหัสผ่านและ MFA ใหม่จากลิงก์ (ลิงก์อยู่ได้ 1 ชั่วโมง)' }
        : !u.hasPassword
          ? { title: 'ออกลิงก์ตั้งค่าใหม่', text: 'ลิงก์เดิมใช้ไม่ได้ทันที (ลิงก์ใหม่อยู่ได้ 1 ชั่วโมง)' }
          : {
              title: 'Reset รหัสผ่านและ MFA',
              text: 'ใช้เมื่อลืมรหัสผ่านด้วย ทุกอย่างของบัญชีนี้ใช้ไม่ได้ทันที ใครมีลิงก์ก็ตั้งรหัสผ่านใหม่ได้ จึงต้องส่งให้ถึงตัวเจ้าของบัญชี (ลิงก์อยู่ได้ 1 ชั่วโมง)',
            };
    case 'role':
      return {
        title: 'เปลี่ยน Role',
        text: `ตอนนี้เป็น ${roleName(u.role)} สิทธิ์ใหม่มีผลกับคำขอถัดไปของบัญชีนี้ทันที`,
      };
    case 'disable':
      return { title: 'ปิดบัญชี', text: 'ออกจากระบบทุกเครื่องทันที และเข้าอีกไม่ได้ เปิดกลับได้ภายหลังด้วยลิงก์ตั้งค่าใหม่', danger: true };
  }
}

export function Confirm({
  title,
  text,
  danger,
  run,
  cancel,
}: {
  title: string;
  text: string;
  danger?: boolean;
  run: (code: string) => Promise<void>;
  cancel: () => void;
}) {
  const [code, setCode] = useState('');
  const [err, setErr] = useState('');
  const [busy, setBusy] = useState(false);

  async function submit(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setErr('');
    try {
      await run(code);
    } catch (x) {
      setErr((x as Error).message);
      setCode('');
      setBusy(false);
    }
  }
  return (
    <form className="subform" onSubmit={submit}>
      <p className="small">{text}</p>
      <label className="field">
        รหัส 6 หลักจากแอป Authenticator ของคุณ
        <CodeInput value={code} onChange={setCode} />
      </label>
      {err && (
        <p className="err" role="alert">
          {err}
        </p>
      )}
      <div className="row">
        <button className={`btn small${danger ? ' danger' : ''}`} disabled={busy || code.length !== 6}>
          {busy ? 'กำลังบันทึก…' : title}
        </button>
        <button type="button" className="btn ghost small" onClick={cancel} disabled={busy}>
          ยกเลิก
        </button>
      </div>
    </form>
  );
}

// The link is shown once: only its hash is stored.
function NewLink({ link, close, notify }: { link: SetupLink; close: () => void; notify: (m: string) => void }) {
  const url = `${location.origin}/#/setup/${link.token}`;
  return (
    <section className="card form" role="status">
      <div>
        <h2>ลิงก์ตั้งค่าสำหรับ {link.email}</h2>
        <p className="small">
          ระบบไม่ได้ส่งอีเมลให้ คัดลอกแล้วส่งให้เจ้าของบัญชีโดยตรง ใช้ได้ครั้งเดียว ถึง {fmt(link.expiresAt)} และจะไม่แสดงอีก
        </p>
      </div>
      <input readOnly aria-label="ลิงก์ตั้งค่า" value={url} onFocus={(e) => e.target.select()} />
      <div className="row">
        <button
          className="btn"
          onClick={() =>
            navigator.clipboard.writeText(url).then(
              () => notify('คัดลอกลิงก์แล้ว'),
              () => window.prompt('คัดลอกลิงก์นี้', url),
            )
          }
        >
          คัดลอกลิงก์
        </button>
        <button className="btn ghost" onClick={close}>
          ส่งแล้ว ซ่อนลิงก์
        </button>
      </div>
    </section>
  );
}

function state(u: AdminUser) {
  if (u.status === 'disabled') return { pill: 'closed', label: 'ปิดบัญชี' };
  if (u.status === 'active') return { pill: 'open', label: 'ใช้งานได้' };
  return u.linkExpiresAt ? { pill: 'upcoming', label: 'รอตั้งค่า' } : { pill: 'draft', label: 'ลิงก์หมดอายุ' };
}

export function Users({ me, notify, onAuthError }: { me: Me; notify: (m: string) => void; onAuthError: (e: unknown) => boolean }) {
  const [users, setUsers] = useState<AdminUser[] | null>(null);
  const [err, setErr] = useState('');
  const [link, setLink] = useState<SetupLink | null>(null);
  const [doing, setDoing] = useState<{ id: string; action: Action } | null>(null);
  const [email, setEmail] = useState('');
  const [role, setRole] = useState<AdminRole>('operator');
  const [roles, setRoles] = useState<RoleView[]>([]);
  const [newRole, setNewRole] = useState<AdminRole>(''); // chosen in the "change role" form
  const roleName = (id: string) => roles.find((r) => r.id === id)?.name ?? id;
  const [inviting, setInviting] = useState(false);

  const load = useCallback(
    () =>
      api.users().then(
        (u) => {
          setUsers(u);
          setErr('');
        },
        (e) => {
          if (!onAuthError(e)) setErr((e as Error).message);
        },
      ),
    [onAuthError],
  );
  useEffect(() => {
    load();
    api.roles().then((r) => setRoles(r.roles), () => undefined);
  }, [load]);

  function showLink(l: SetupLink) {
    setLink(l);
    window.scrollTo(0, 0);
  }

  async function run(u: AdminUser, action: Action, code: string) {
    if (action === 'mfa' || action === 'full') showLink(await api.resetUser(u.id, action, code));
    else await api.updateUser(u.id, action === 'role' ? { role: newRole, code } : { disabled: true, code });
    // A link still on screen may be one this change has just ended.
    if (action === 'disable' && link?.email === u.email) setLink(null);
    setDoing(null);
    if (action === 'role') notify('เปลี่ยนสิทธิ์แล้ว');
    if (action === 'disable') notify('ปิดบัญชีแล้ว');
    load();
  }

  return (
    <main className="page narrow">
      <div className="head">
        <div>
          <h1>ผู้ใช้งาน</h1>
          <p className="muted small">
            แต่ละบัญชีทำได้ตาม Role ของตัวเอง (ดูและแก้ที่หน้า Role และสิทธิ์) ควรมี Super Admin อย่างน้อย 2 คน เพื่อช่วยกัน Reset ได้
          </p>
        </div>
      </div>
      {link && <NewLink link={link} close={() => setLink(null)} notify={notify} />}
      {err && <p className="err">{err}</p>}
      {users && (
        <section className="card form">
          <h2>เพิ่มผู้ใช้งาน</h2>
          <form
            className="form"
            onSubmit={(e) => {
              e.preventDefault();
              setInviting(true);
            }}
          >
            <div className="grid2">
              <label className="field">
                อีเมล
                <input type="email" required autoComplete="off" value={email} onChange={(e) => setEmail(e.target.value)} disabled={inviting} />
              </label>
              <label className="field">
                Role
                <select value={role} onChange={(e) => setRole(e.target.value)} disabled={inviting}>
                  {roles.map((r) => (
                    <option key={r.id} value={r.id}>
                      {r.name}
                    </option>
                  ))}
                </select>
              </label>
            </div>
            {!inviting && (
              <div className="row">
                <button className="btn">เพิ่มผู้ใช้งาน</button>
              </div>
            )}
          </form>
          {inviting && (
            <Confirm
              title="เพิ่มผู้ใช้งาน"
              text="ระบบจะออกลิงก์ให้ผู้ใช้ตั้งรหัสผ่านและ MFA เอง (ลิงก์อยู่ได้ 24 ชั่วโมง)"
              cancel={() => setInviting(false)}
              run={async (code) => {
                showLink(await api.inviteUser(email.trim(), role, code));
                setInviting(false);
                setEmail('');
                setRole('operator');
                load();
              }}
            />
          )}
        </section>
      )}
      {users === null && !err && <p className="muted">กำลังโหลด…</p>}
      {users && (
        <div className="list">
          {users.map((u) => {
            const st = state(u);
            const self = u.email === me.email;
            const actions: Action[] =
              u.status === 'disabled' ? ['full'] : u.hasPassword ? ['mfa', 'full', 'role', 'disable'] : ['full', 'role', 'disable'];
            const now = doing?.id === u.id ? doing.action : null;
            return (
              <section className="card form" key={u.id}>
                <div>
                  <div className="row">
                    <span className={`pill ${st.pill}`}>{st.label}</span>
                    <span className="title" style={{ overflowWrap: 'anywhere' }}>
                      {u.email}
                    </span>
                  </div>
                  <p className="muted small">
                    {roleName(u.role)}
                    {u.lastLoginAt ? `, เข้าล่าสุด ${fmt(u.lastLoginAt)}` : ', ยังไม่เคยเข้าใช้'}
                    {u.status === 'active' && `, เหลือ recovery code ${u.recoveryLeft} ชุด`}
                    {u.status === 'pending' && u.linkExpiresAt && `, ลิงก์ใช้ได้ถึง ${fmt(u.linkExpiresAt)}`}
                  </p>
                </div>
                {self ? (
                  <p className="muted small">บัญชีของคุณ ให้Super Admin คนอื่น Reset หรือเปลี่ยนสิทธิ์ให้</p>
                ) : now ? (
                  <div className="form">
                    {now === 'role' && (
                      <label className="field">
                        Role ใหม่
                        <select value={newRole} onChange={(e) => setNewRole(e.target.value)}>
                          <option value="">เลือก Role</option>
                          {roles
                            .filter((r) => r.id !== u.role)
                            .map((r) => (
                              <option key={r.id} value={r.id}>
                                {r.name}
                              </option>
                            ))}
                        </select>
                      </label>
                    )}
                    {(now !== 'role' || newRole) && (
                      <Confirm key={now} {...describe(u, now, roleName)} cancel={() => setDoing(null)} run={(code) => run(u, now, code)} />
                    )}
                  </div>
                ) : (
                  <div className="row">
                    {actions.map((a) => {
                      const d = describe(u, a, roleName);
                      return (
                        <button
                          key={a}
                          className={`btn small ${d.danger ? 'danger' : 'ghost'}`}
                          aria-label={`${d.title} ${u.email}`}
                          onClick={() => {
                            setNewRole('');
                            setDoing({ id: u.id, action: a });
                          }}
                        >
                          {d.title}
                        </button>
                      );
                    })}
                  </div>
                )}
              </section>
            );
          })}
        </div>
      )}
    </main>
  );
}

export function Account({ me, refresh }: { me: Me; refresh: () => void }) {
  const [asking, setAsking] = useState(false);
  const [codes, setCodes] = useState<string[] | null>(null);
  return (
    <main className="page narrow">
      <div className="head">
        <div>
          <h1>บัญชีของฉัน</h1>
          <p className="muted small" style={{ overflowWrap: 'anywhere' }}>
            {me.email}
            {me.roleName && `, ${me.roleName}`}
          </p>
        </div>
      </div>
      <section className="card form">
        <h2>Recovery code</h2>
        {codes ? (
          <>
            <p className="small">
              ชุดเดิมใช้ไม่ได้แล้ว เก็บชุดใหม่นี้ไว้ที่ปลอดภัย (เช่น password manager) แต่ละรหัสใช้ได้ครั้งเดียว และจะไม่แสดงอีก
            </p>
            <RecoveryCodes email={me.email} codes={codes} />
            <div className="row">
              <button className="btn" onClick={() => setCodes(null)}>
                เก็บแล้ว
              </button>
            </div>
          </>
        ) : (
          <>
            <p className="small">
              ใช้แทนรหัส 6 หลักเมื่อมือถือหาย เหลือ <b>{me.recoveryCodesLeft ?? 0}</b> ชุด ถ้าทำหายหรือจำไม่ได้ว่าเก็บไว้ที่ไหน
              ออกชุดใหม่ได้เลยขณะที่ยังมีแอป Authenticator
            </p>
            {asking ? (
              <Confirm
                title="ออก recovery code ชุดใหม่"
                text="ชุดเดิมทั้งหมดจะใช้ไม่ได้ทันที"
                cancel={() => setAsking(false)}
                run={async (code) => {
                  const r = await auth.newRecovery(code);
                  setCodes(r.recoveryCodes);
                  setAsking(false);
                  refresh();
                }}
              />
            ) : (
              <div className="row">
                <button className="btn" onClick={() => setAsking(true)}>
                  ออก recovery code ชุดใหม่
                </button>
              </div>
            )}
          </>
        )}
      </section>
      <section className="card form">
        <h2>เปลี่ยนมือถือ หรือลืมรหัสผ่าน</h2>
        <p className="small">ให้Super Admin คนอื่นกด Reset MFA หรือ Reset รหัสผ่านและ MFA ที่หน้า "ผู้ใช้งาน" แล้วส่งลิงก์ตั้งค่าให้คุณ</p>
      </section>
    </main>
  );
}
