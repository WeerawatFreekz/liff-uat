import { useCallback, useEffect, useState } from 'react';
import QRCode from 'qrcode';
import { ApiError, acting, vendor, type Branch, type Member, type MyShop, type ShopRole, type Team } from './api';
import { Leave } from './Leave';

const OWNER = 'shop_owner';
const date = (s: string) => new Date(s).toLocaleString('th-TH', { dateStyle: 'medium', timeStyle: 'short' });

export function TeamPage({ shop, onLeft }: { shop: MyShop; onLeft: () => Promise<void> }) {
  const [team, setTeam] = useState<Team | null>(null);
  const [error, setError] = useState('');
  const [editing, setEditing] = useState('');
  const [inviting, setInviting] = useState(false);

  const load = useCallback(
    () =>
      vendor.team(shop.id).then(
        (t) => {
          setTeam(t);
          setError('');
        },
        (e: ApiError) => setError(e.message),
      ),
    [shop.id],
  );
  useEffect(() => {
    void load();
  }, [load]);

  const revoke = async (id: string) => {
    try {
      await vendor.revokeInvite(shop.id, id);
      await load();
    } catch (e) {
      setError((e as ApiError).message);
    }
  };

  return (
    <>
      <div className="head-row">
        <h1>ทีม</h1>
        {!inviting && (
          <button className="btn" onClick={() => setInviting(true)}>
            เชิญคนเข้าทีม
          </button>
        )}
      </div>
      <p className="muted">Owner Admin ดูแลได้ทั้งร้าน Branch เห็นและยืนยันการใช้คูปองได้เฉพาะสาขาที่ได้รับมอบหมาย</p>
      {error && (
        <p className="alert bad" role="alert">
          {error}
        </p>
      )}
      {!team && !error && <p className="muted">กำลังโหลด…</p>}
      {team && inviting && (
        <InviteForm shop={shop} roles={team.roles} branches={team.branches} onClose={() => setInviting(false)} onMade={load} />
      )}
      {team && (
        <>
          <h2>สมาชิก ({team.members.length})</h2>
          <ul className="list">
            {team.members.map((m) =>
              editing === m.userId ? (
                <li key={m.userId} className="card">
                  <MemberEditor
                    shop={shop}
                    member={m}
                    roles={team.roles}
                    branches={team.branches}
                    onDone={async (changed) => {
                      setEditing('');
                      if (changed) await load();
                    }}
                  />
                </li>
              ) : (
                <li key={m.userId} className="card member">
                  <div>
                    <strong>{m.name || 'ไม่มีชื่อ'}</strong>
                    {m.you && <span className="tag">คุณ</span>}
                    <div className="muted">{m.phone}</div>
                  </div>
                  <div>
                    <span className={m.role === OWNER ? 'tag strong' : 'tag'}>{m.roleName}</span>
                    <div className="muted small">{m.role === OWNER ? 'ทุกสาขา' : m.branches.map((b) => b.name).join(', ') || 'สาขาหลัก'}</div>
                  </div>
                  <button className="btn ghost" onClick={() => setEditing(m.userId)}>
                    แก้
                  </button>
                </li>
              ),
            )}
          </ul>

          <h2>คำเชิญที่ยังไม่มีคนรับ ({team.invites.length})</h2>
          {team.invites.length === 0 ? (
            <p className="muted">ไม่มี</p>
          ) : (
            <ul className="list">
              {team.invites.map((v) => (
                <li key={v.id} className="card member">
                  <div>
                    <strong>{v.note || 'ไม่ได้ระบุชื่อ'}</strong>
                    <div className="muted small">หมดอายุ {date(v.expiresAt)}</div>
                  </div>
                  <div>
                    <span className="tag">{v.roleName}</span>
                    <div className="muted small">
                      {v.branches.length ? v.branches.map((b) => b.name).join(', ') : v.role === OWNER ? 'ทุกสาขา' : 'สาขาหลัก'}
                    </div>
                  </div>
                  <button className="btn ghost danger" onClick={() => void revoke(v.id)}>
                    ยกเลิกลิงก์
                  </button>
                </li>
              ))}
            </ul>
          )}
        </>
      )}
      {!acting() && <Leave shop={shop} onLeft={onLeft} />}
    </>
  );
}

function RolePicker({
  roles,
  branches,
  role,
  setRole,
  picked,
  setPicked,
}: {
  roles: ShopRole[];
  branches: Branch[];
  role: string;
  setRole: (r: string) => void;
  picked: string[];
  setPicked: (ids: string[]) => void;
}) {
  return (
    <>
      <fieldset className="choices">
        <legend>Role</legend>
        {roles.map((r) => (
          <label key={r.id} className="choice">
            <input type="radio" name="role" checked={role === r.id} onChange={() => setRole(r.id)} />
            <span>
              <strong>{r.name}</strong>
              <span className="muted small">{r.description}</span>
            </span>
          </label>
        ))}
      </fieldset>
      {role !== OWNER && (
        <fieldset className="choices">
          <legend>สาขาที่ดูแล</legend>
          {branches.length === 0 ? (
            <p className="muted small">ร้านนี้มีหน้าร้านเดียว คนนี้จะดูแลสาขาหลัก (ทั้งร้าน)</p>
          ) : (
            picked.length === 0 && <p className="muted small">เลือกอย่างน้อย 1 สาขา</p>
          )}
          {branches.map((b) => (
            <label key={b.id} className="check-line">
              <input
                type="checkbox"
                checked={picked.includes(b.id)}
                onChange={(e) => setPicked(e.target.checked ? [...picked, b.id] : picked.filter((x) => x !== b.id))}
              />
              <span>{b.name}</span>
            </label>
          ))}
        </fieldset>
      )}
    </>
  );
}

function MemberEditor({
  shop,
  member,
  roles,
  branches,
  onDone,
}: {
  shop: MyShop;
  member: Member;
  roles: ShopRole[];
  branches: Branch[];
  onDone: (changed: boolean) => Promise<void>;
}) {
  const [role, setRole] = useState(member.role);
  const [picked, setPicked] = useState(member.branches.map((b) => b.id));
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const [removing, setRemoving] = useState(false);

  const run = async (fn: () => Promise<unknown>) => {
    setBusy(true);
    setError('');
    try {
      await fn();
      await onDone(true);
    } catch (e) {
      setError((e as ApiError).message);
      setBusy(false);
    }
  };

  return (
    <div className="form">
      <p>
        <strong>{member.name || 'ไม่มีชื่อ'}</strong> <span className="muted">{member.phone}</span>
      </p>
      <RolePicker roles={roles} branches={branches} role={role} setRole={setRole} picked={picked} setPicked={setPicked} />
      {error && (
        <p className="alert bad" role="alert">
          {error}
        </p>
      )}
      {removing ? (
        <div className="row">
          <span>ถอด {member.name || member.phone} ออกจากทีม?</span>
          <button className="btn danger" disabled={busy} onClick={() => void run(() => vendor.removeMember(shop.id, member.userId))}>
            ถอดออก
          </button>
          <button className="btn ghost" onClick={() => setRemoving(false)}>
            ไม่ถอด
          </button>
        </div>
      ) : (
        <div className="row">
          <button
            className="btn"
            disabled={busy}
            onClick={() => void run(() => vendor.updateMember(shop.id, member.userId, role, role === OWNER ? [] : picked))}
          >
            บันทึก
          </button>
          <button className="btn ghost" onClick={() => void onDone(false)}>
            ยกเลิก
          </button>
          {!member.you && (
            <button className="link danger push" onClick={() => setRemoving(true)}>
              ถอดออกจากทีม
            </button>
          )}
        </div>
      )}
    </div>
  );
}

export function InviteForm({
  shop,
  roles,
  branches,
  onClose,
  onMade,
}: {
  shop: MyShop;
  roles: ShopRole[];
  branches: Branch[];
  onClose: () => void;
  onMade: () => Promise<void>;
}) {
  const [note, setNote] = useState('');
  const [role, setRole] = useState('shop_branch');
  const [picked, setPicked] = useState<string[]>(branches.length === 1 ? [branches[0].id] : []);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const [link, setLink] = useState<{ url: string; qr: string; expires: string } | null>(null);
  const [copied, setCopied] = useState(false);

  const isPhone = /^[+\d][\d\s-]{8,}$/.test(note.trim());

  const make = async () => {
    if (role !== OWNER && branches.length > 0 && picked.length === 0) {
      setError('เลือกสาขาที่คนนี้ดูแลก่อน อย่างน้อย 1 สาขา หรือเลือก Owner Admin ถ้าให้ดูแลทั้งร้าน');
      return;
    }
    setBusy(true);
    setError('');
    try {
      const r = await vendor.invite(shop.id, role, role === OWNER ? [] : picked, note);
      const url = `${location.origin}/#/join/${r.token}`;
      const qr = await QRCode.toDataURL(url, { margin: 1, width: 240 });
      setLink({ url, qr, expires: r.expiresAt });
      await onMade();
    } catch (e) {
      setError((e as ApiError).message);
    } finally {
      setBusy(false);
    }
  };

  const copy = async () => {
    if (!link) return;
    await navigator.clipboard.writeText(link.url).catch(() => undefined);
    setCopied(true);
  };

  if (link)
    return (
      <section className="card invite-done" aria-live="polite">
        <h2>ส่งลิงก์นี้ให้ {note || 'คนที่จะเข้าทีม'}</h2>
        <p className="muted">ใช้ได้ครั้งเดียว หมดอายุ {date(link.expires)} ให้เปิดบนมือถือของเขาเอง แล้วเข้าระบบด้วยเบอร์ของเขา หรือให้สแกน QR นี้</p>
        <img src={link.qr} width={240} height={240} alt="QR ของลิงก์เชิญ" />
        <input className="mono" readOnly value={link.url} onFocus={(e) => e.target.select()} aria-label="ลิงก์เชิญ" />
        <div className="row">
          <button className="btn" onClick={() => void copy()}>
            {copied ? 'คัดลอกแล้ว' : 'คัดลอกลิงก์'}
          </button>
          <button className="btn ghost" onClick={onClose}>
            เสร็จแล้ว
          </button>
        </div>
        <p className="muted small">ลิงก์นี้แสดงครั้งเดียว ถ้าปิดไปแล้วต้องการอีก ให้ยกเลิกลิงก์เดิมแล้วสร้างใหม่</p>
      </section>
    );

  return (
    <section className="card form">
      <h2>เชิญคนเข้าทีม</h2>
      <p className="muted small">ไม่ต้องใส่เบอร์ ระบบจะให้ลิงก์ไปส่งต่อ แล้วเขาเข้าด้วยเบอร์ของเขาเอง</p>
      <label className="field">
        <span>ชื่อเรียก (ไม่บังคับ)</span>
        <input maxLength={60} placeholder="เช่น น้องเมย์ สาขาลาดพร้าว" value={note} onChange={(e) => setNote(e.target.value)} />
        {isPhone && <small className="muted">ช่องนี้เป็นแค่ชื่อไว้จำ ระบบไม่ส่งอะไรไปที่เบอร์นี้</small>}
      </label>
      <RolePicker roles={roles} branches={branches} role={role} setRole={setRole} picked={picked} setPicked={setPicked} />
      {error && (
        <p className="alert bad" role="alert">
          {error}
        </p>
      )}
      <div className="row">
        <button className="btn" disabled={busy} onClick={() => void make()}>
          {busy ? 'กำลังสร้าง…' : 'สร้างลิงก์เชิญ'}
        </button>
        <button className="btn ghost" onClick={onClose}>
          ยกเลิก
        </button>
      </div>
    </section>
  );
}
