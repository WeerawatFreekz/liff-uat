// A shop's team on the Shops page: who can sign in to the shop's back office.
// Admin steps in only when the shop cannot help itself: a new link to get
// in, a role change or handing the shop over, removing someone. Each change
// needs the admin's 6-digit code and a reason (adminshopteam.go).

import { useState } from 'react';
import QRCode from 'qrcode';
import { api, type OwnerCheck, type ShopMember, type ShopTeam as Team, type Workspace } from './api';
import { Confirm } from './Users';

const OWNER = 'shop_owner';

const CHECKS: { key: OwnerCheck; label: string }[] = [
  { key: 'request', label: 'คำขอมาจากช่องทางที่ร้านลงทะเบียนไว้ (เบอร์ อีเมล หรือ LINE ของร้าน)' },
  { key: 'contact', label: 'โทรกลับหาร้านที่เบอร์ที่ลงทะเบียนไว้ และร้านยืนยันว่าขอจริง' },
  { key: 'document', label: 'เห็นเอกสารยืนยันตัวตนหรือเอกสารร้าน ของคนที่จะได้สิทธิ์' },
];

const when = (s: string) => new Date(s).toLocaleString('th-TH', { dateStyle: 'medium', timeStyle: 'short' });
const names = (b: { name: string }[]) => b.map((x) => x.name).join(', ');

interface Props {
  shop: Workspace;
  manage: boolean; // shops.accounts
  notify: (m: string) => void;
  onAuthError: (e: unknown) => boolean;
}

export function ShopTeam({ shop, manage, notify, onAuthError }: Props) {
  const [team, setTeam] = useState<Team | null>(null);
  const [err, setErr] = useState('');
  const [doing, setDoing] = useState<{ kind: 'edit' | 'remove'; member: ShopMember } | { kind: 'invite' } | null>(null);
  const [link, setLink] = useState<{ url: string; qr: string; expires: string } | null>(null);

  const load = () =>
    api.shopTeam(shop.id).then(setTeam, (e) => {
      if (!onAuthError(e)) setErr((e as Error).message);
    });

  const done = async (msg: string) => {
    setDoing(null);
    notify(msg);
    await load();
  };

  const revoke = async (id: string) => {
    try {
      await api.shopRevokeInvite(shop.id, id);
      await done('ยกเลิกลิงก์แล้ว');
    } catch (e) {
      if (!onAuthError(e)) setErr((e as Error).message);
    }
  };

  return (
    <details className="team" onToggle={(e) => (e.currentTarget.open && !team ? void load() : undefined)}>
      <summary>
        <strong>ทีมร้าน</strong> <span className="muted small">คนที่เข้าหลังบ้านร้านได้</span>
      </summary>
      {err && (
        <p className="err" role="alert">
          {err}
        </p>
      )}
      {!team && !err && <p className="muted small">กำลังโหลด…</p>}
      {team && (
        <>
          {!team.hasOwner && (
            <p className="warn-box small">
              ร้านนี้ไม่มี Owner Admin {manage ? 'ส่งลิงก์เข้าใช้แบบ Owner Admin ให้เจ้าของร้าน หลังตรวจครบ 3 ข้อ' : 'ติดต่อคนที่มีสิทธิ์จัดการทีมร้าน'}
            </p>
          )}
          <ul className="lines">
            {team.members.length === 0 && <li className="muted small">ยังไม่มีใครในทีม</li>}
            {team.members.map((m) =>
              doing && doing.kind !== 'invite' && doing.member.userId === m.userId ? (
                <li key={m.userId}>
                  {doing.kind === 'edit' ? (
                    <MemberForm
                      team={team}
                      member={m}
                      cancel={() => setDoing(null)}
                      run={async (c) => {
                        await api.shopUpdateMember(shop.id, m.userId, c);
                        await done(`บันทึก ${m.name || m.phone} แล้ว`);
                      }}
                    />
                  ) : (
                    <Reasoned
                      title="ถอดออกจากทีม"
                      text={`${m.name || m.phone} จะเข้าหลังบ้าน ${shop.name} ไม่ได้อีก บัญชีลูกค้าของเขายังอยู่`}
                      danger
                      cancel={() => setDoing(null)}
                      run={async (reason, code) => {
                        await api.shopRemoveMember(shop.id, m.userId, reason, code);
                        await done(`ถอด ${m.name || m.phone} ออกแล้ว`);
                      }}
                    />
                  )}
                </li>
              ) : (
                <li key={m.userId} className="line">
                  <div className="grow">
                    <strong>{m.name || 'ไม่มีชื่อ'}</strong> <span className="muted small">{m.phone}</span>
                    <p className="muted small">{m.role === OWNER ? 'ทุกสาขา' : names(m.branches) || 'สาขาหลัก'}</p>
                  </div>
                  <span className={`pill ${m.role === OWNER ? 'open' : 'closed'}`}>{m.roleName}</span>
                  {manage && (
                    <>
                      <button className="btn ghost small" disabled={!!doing} onClick={() => setDoing({ kind: 'edit', member: m })}>
                        แก้
                      </button>
                      <button className="btn danger small" disabled={!!doing} onClick={() => setDoing({ kind: 'remove', member: m })}>
                        ถอดออก
                      </button>
                    </>
                  )}
                </li>
              ),
            )}
          </ul>

          {team.invites.length > 0 && (
            <>
              <h4>ลิงก์ที่ยังไม่มีคนรับ</h4>
              <ul className="lines">
                {team.invites.map((v) => (
                  <li key={v.id} className="line">
                    <div className="grow">
                      <strong>{v.note || 'ไม่ได้ระบุชื่อ'}</strong>
                      <p className="muted small">
                        {v.roleName} · {v.branches.length ? names(v.branches) : v.role === OWNER ? 'ทุกสาขา' : 'สาขาหลัก'} · หมดอายุ{' '}
                        {when(v.expiresAt)}
                      </p>
                    </div>
                    {manage && (
                      <button className="btn ghost small" onClick={() => void revoke(v.id)}>
                        ยกเลิกลิงก์
                      </button>
                    )}
                  </li>
                ))}
              </ul>
            </>
          )}

          {link && (
            <div className="subform">
              <p className="small">ส่งลิงก์นี้ให้คนที่ตรวจแล้วทางช่องทางของร้าน ใช้ได้ครั้งเดียว หมดอายุ {when(link.expires)} ลิงก์แสดงครั้งเดียว</p>
              <img src={link.qr} width={200} height={200} alt="QR ของลิงก์เข้าใช้" />
              <input readOnly value={link.url} onFocus={(e) => e.target.select()} aria-label="ลิงก์เข้าใช้" />
              <div className="row">
                <button
                  className="btn small"
                  onClick={() =>
                    navigator.clipboard.writeText(link.url).then(
                      () => notify('คัดลอกลิงก์แล้ว'),
                      () => undefined,
                    )
                  }
                >
                  คัดลอกลิงก์
                </button>
                <button className="btn ghost small" onClick={() => setLink(null)}>
                  ปิด
                </button>
              </div>
            </div>
          )}

          {manage &&
            !link &&
            (doing?.kind === 'invite' ? (
              <MemberForm
                team={team}
                cancel={() => setDoing(null)}
                run={async (c) => {
                  const r = await api.shopInvite(shop.id, c);
                  setLink({ url: r.link, qr: await QRCode.toDataURL(r.link, { margin: 1, width: 200 }), expires: r.expiresAt });
                  await done('สร้างลิงก์เข้าใช้แล้ว');
                }}
              />
            ) : (
              <button className="btn ghost small" disabled={!!doing} onClick={() => setDoing({ kind: 'invite' })}>
                + ส่งลิงก์เข้าใช้ใหม่
              </button>
            ))}
        </>
      )}
    </details>
  );
}

/** A reason (kept in the log), then the admin's code. */
function Reasoned({
  title,
  text,
  danger,
  ready = true,
  cancel,
  run,
}: {
  title: string;
  text: string;
  danger?: boolean;
  ready?: boolean;
  cancel: () => void;
  run: (reason: string, code: string) => Promise<void>;
}) {
  const [reason, setReason] = useState('');
  return (
    <div className="subform">
      <label className="field">
        เหตุผล (เก็บในประวัติ เช่น เลขเคส หรือสิ่งที่ร้านแจ้ง)
        <input value={reason} maxLength={300} onChange={(e) => setReason(e.target.value)} required />
      </label>
      {ready ? (
        <Confirm title={title} text={text} danger={danger} cancel={cancel} run={(code) => run(reason, code)} />
      ) : (
        <div className="row">
          <button className="btn ghost small" onClick={cancel}>
            ยกเลิก
          </button>
        </div>
      )}
    </div>
  );
}

/** A role and branches: for a member (edit) or for a new link (no member). */
function MemberForm({
  team,
  member,
  cancel,
  run,
}: {
  team: Team;
  member?: ShopMember;
  cancel: () => void;
  run: (c: { role: string; branchIds: string[]; note?: string; reason: string; code: string; checks: OwnerCheck[] }) => Promise<void>;
}) {
  const [role, setRole] = useState(member?.role ?? (team.hasOwner ? 'shop_branch' : OWNER));
  const [picked, setPicked] = useState<string[]>(member?.branches.map((b) => b.id) ?? []);
  const [note, setNote] = useState('');
  const [checks, setChecks] = useState<OwnerCheck[]>([]);
  const owner = role === OWNER;
  const handOver = owner && member?.role !== OWNER; // someone new gets the whole shop
  const ready = (owner || team.branches.length === 0 || picked.length > 0) && (!handOver || checks.length === CHECKS.length);

  return (
    <div className="subform">
      <h4>{member ? `แก้ ${member.name || member.phone}` : 'ส่งลิงก์เข้าใช้ใหม่'}</h4>
      {!member && (
        <label className="field">
          ให้ใคร (ไม่บังคับ)
          <input value={note} maxLength={60} placeholder="เช่น คุณเอ เจ้าของร้าน (เบอร์ใหม่)" onChange={(e) => setNote(e.target.value)} />
        </label>
      )}
      <fieldset className="codes">
        <legend>Role</legend>
        {team.roles.map((r) => (
          <label key={r.id} className="check-line">
            <input type="radio" name={`role-${member?.userId ?? 'new'}`} checked={role === r.id} onChange={() => setRole(r.id)} />
            <span>
              {r.name}
              <span className="hint">{r.description}</span>
            </span>
          </label>
        ))}
      </fieldset>
      {!owner && (
        <fieldset className="codes">
          <legend>สาขา</legend>
          {team.branches.length === 0 && <p className="muted small">ร้านนี้มีหน้าร้านเดียว คนนี้จะดูแลสาขาหลัก (ทั้งร้าน)</p>}
          {team.branches.map((b) => (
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
      {handOver && (
        <fieldset className="codes">
          <legend>ก่อนให้สิทธิ์ทั้งร้าน ตรวจครบ 3 ข้อ</legend>
          {CHECKS.map((c) => (
            <label key={c.key} className="check-line">
              <input
                type="checkbox"
                checked={checks.includes(c.key)}
                onChange={(e) => setChecks(e.target.checked ? [...checks, c.key] : checks.filter((x) => x !== c.key))}
              />
              <span>{c.label}</span>
            </label>
          ))}
        </fieldset>
      )}
      <Reasoned
        title={member ? 'บันทึก' : 'สร้างลิงก์'}
        text={handOver ? 'คนนี้จะดูแลได้ทั้งร้าน รวมถึงทีมและทุกสาขา' : member ? 'สิทธิ์ใหม่มีผลกับคำขอถัดไปของคนนี้ทันที' : 'ลิงก์ใช้ได้ครั้งเดียว หมดอายุใน 24 ชั่วโมง'}
        ready={ready}
        cancel={cancel}
        run={(reason, code) => run({ role, branchIds: owner ? [] : picked, note: member ? undefined : note, reason, code, checks })}
      />
    </div>
  );
}
