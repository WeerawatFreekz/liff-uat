// Helping a shop (part 5): act as the shop in its back office, change a branch
// code at once, close a branch for a while. The shop is told each time, and
// what it was told is listed here too.
import { useState } from 'react';
import { api, type ShopHelp, type Workspace } from './api';

type Props = {
  shop: Workspace;
  edit: boolean; // may change branch codes and close branches
  actAs: boolean; // may act as the shop
  notify: (m: string) => void;
  onCodeChanged: () => void;
  onAuthError: (e: unknown) => boolean;
};

const when = (s: string) => new Date(s).toLocaleString('th-TH', { dateStyle: 'medium', timeStyle: 'short' });

const RESET_REASONS: [string, string][] = [
  ['leaked', 'รหัสหลุด ลูกค้ารู้รหัส'],
  ['staff_left', 'พนักงานที่รู้รหัสลาออก'],
  ['shop_asked', 'ร้านขอให้เปลี่ยน'],
  ['other', 'อื่นๆ'],
];

type Doing = { kind: 'act' } | { kind: 'reset'; id: string; name: string } | { kind: 'pause'; id: string; name: string } | null;

export function ShopHelpCard({ shop, edit, actAs, notify, onCodeChanged, onAuthError }: Props) {
  const [data, setData] = useState<ShopHelp | null>(null);
  const [err, setErr] = useState('');
  const [doing, setDoing] = useState<Doing>(null);
  const [newCode, setNewCode] = useState<{ name: string; code: string } | null>(null);
  const [actLink, setActLink] = useState<{ link: string; endsAt: string } | null>(null);

  const load = () =>
    api.shopHelp(shop.id).then(setData, (e) => {
      if (!onAuthError(e)) setErr((e as Error).message);
    });

  const run = async (fn: () => Promise<string>) => {
    setErr('');
    try {
      const msg = await fn();
      setDoing(null);
      notify(msg);
      await load();
    } catch (e) {
      if (!onAuthError(e)) setErr((e as Error).message);
    }
  };

  return (
    <details className="team" onToggle={(e) => (e.currentTarget.open && !data ? void load() : undefined)}>
      <summary>
        <strong>ช่วยร้าน</strong> <span className="muted small">เข้าแทนร้าน เปลี่ยนรหัสสาขาทันที ปิดสาขาชั่วคราว</span>
      </summary>
      {err && (
        <p className="err" role="alert">
          {err}
        </p>
      )}
      {!data && !err && <p className="muted small">กำลังโหลด…</p>}
      {data && (
        <>
          {actAs &&
            (doing?.kind === 'act' ? (
              <ActForm
                branches={data.branches}
                cancel={() => setDoing(null)}
                run={(body) =>
                  run(async () => {
                    setActLink(await api.actAs(shop.id, body));
                    return 'ร้านได้รับแจ้งแล้ว กดเปิดหลังบ้านร้านได้เลย';
                  })
                }
              />
            ) : (
              <button className="btn small" disabled={!!doing} onClick={() => setDoing({ kind: 'act' })}>
                เข้าแทนร้าน…
              </button>
            ))}

          {actLink && (
            <div className="subform" role="status">
              <p className="small">
                ลิงก์นี้ใช้ได้ถึง {new Date(actLink.endsAt).toLocaleTimeString('th-TH', { hour: '2-digit', minute: '2-digit' })} อย่าส่งต่อให้ใคร
              </p>
              <div className="row">
                <a className="btn small" href={actLink.link} target="_blank" rel="noopener noreferrer" onClick={() => setActLink(null)}>
                  เปิดหลังบ้านร้านในแท็บใหม่
                </a>
                <button className="btn ghost small" onClick={() => setActLink(null)}>
                  ปิด
                </button>
              </div>
            </div>
          )}

          {newCode && (
            <div className="subform" role="status">
              <p>
                รหัสใหม่ของ{newCode.name}: <strong className="mono">{newCode.code}</strong>
              </p>
              <p className="muted small">รหัสเดิมใช้ไม่ได้แล้ว ร้านได้รับแจ้งในหลังบ้านร้าน Owner Admin เห็นรหัสใหม่ที่หน้า "สาขาและแจ้งเตือน"</p>
              <button className="btn ghost small" onClick={() => setNewCode(null)}>
                ปิด
              </button>
            </div>
          )}

          {data.branches.length > 0 && (
            <>
              <h3>สาขา</h3>
              <ul className="lines">
                {data.branches.map((b) => (
                  <li key={b.id}>
                    <div className="row" style={{ justifyContent: 'space-between' }}>
                      <span>
                        <strong>{b.name}</strong>{' '}
                        {b.paused ? <span className="pill draft">ปิดชั่วคราว</span> : <span className="pill open">เปิดอยู่</span>}
                        {b.paused && <span className="muted small"> · {b.pausedNote}</span>}
                      </span>
                      {edit && (
                        <span className="row">
                          <button
                            className="btn ghost small"
                            disabled={!!doing}
                            onClick={() => setDoing({ kind: 'reset', id: b.id, name: b.name })}
                          >
                            เปลี่ยนรหัสทันที
                          </button>
                          {b.paused ? (
                            <button
                              className="btn ghost small"
                              disabled={!!doing}
                              onClick={() =>
                                run(async () => {
                                  await api.pauseBranch(shop.id, b.id, { paused: false, note: '' });
                                  return `เปิด${b.name}อีกครั้งแล้ว`;
                                })
                              }
                            >
                              เปิดสาขา
                            </button>
                          ) : (
                            <button
                              className="btn ghost small"
                              disabled={!!doing}
                              onClick={() => setDoing({ kind: 'pause', id: b.id, name: b.name })}
                            >
                              ปิดชั่วคราว…
                            </button>
                          )}
                        </span>
                      )}
                    </div>
                    {doing?.kind === 'reset' && doing.id === b.id && (
                      <ResetForm
                        cancel={() => setDoing(null)}
                        run={(body) =>
                          run(async () => {
                            const r = await api.resetBranchCode(shop.id, b.id, body);
                            setNewCode({ name: b.name, code: r.redeemCode });
                            onCodeChanged();
                            return `เปลี่ยนรหัสของ${b.name}แล้ว`;
                          })
                        }
                      />
                    )}
                    {doing?.kind === 'pause' && doing.id === b.id && (
                      <PauseForm
                        name={b.name}
                        cancel={() => setDoing(null)}
                        run={(note) =>
                          run(async () => {
                            await api.pauseBranch(shop.id, b.id, { paused: true, note });
                            return `ปิด${b.name}ชั่วคราวแล้ว`;
                          })
                        }
                      />
                    )}
                  </li>
                ))}
              </ul>
            </>
          )}

          <h3>แจ้งร้านแล้ว</h3>
          {data.notices.length === 0 ? (
            <p className="muted small">ยังไม่มี</p>
          ) : (
            <ul className="lines">
              {data.notices.slice(0, 10).map((n) => (
                <li key={n.id}>
                  <strong>{n.title}</strong>
                  <div className="muted small">
                    {when(n.createdAt)}
                    {n.byAdmin && ` · ${n.byAdmin}`} · {n.body}
                  </div>
                </li>
              ))}
            </ul>
          )}

          <h3>การเข้าแทนร้าน</h3>
          {data.visits.length === 0 ? (
            <p className="muted small">ยังไม่เคยมี</p>
          ) : (
            <ul className="lines">
              {data.visits.slice(0, 10).map((v) => (
                <li key={v.id}>
                  <strong>
                    {v.admin} ในฐานะ {v.role === 'shop_owner' ? 'Owner Admin' : `Branch ${v.branch || 'สาขาหลัก'}`}
                  </strong>
                  <div className="muted small">
                    {when(v.startedAt)} ถึง {when(v.endedAt ?? v.endsAt)} · {v.reason} · ทำ {v.actions.length} รายการ
                  </div>
                </li>
              ))}
            </ul>
          )}
        </>
      )}
    </details>
  );
}

function ActForm({
  branches,
  cancel,
  run,
}: {
  branches: ShopHelp['branches'];
  cancel: () => void;
  run: (body: { role: string; branchId: string; reason: string }) => Promise<void>;
}) {
  const [role, setRole] = useState('shop_owner');
  const [branchId, setBranchId] = useState(branches[0]?.id ?? '');
  const [reason, setReason] = useState('');
  const [busy, setBusy] = useState(false);
  const ready = reason.trim().length >= 3;
  return (
    <div className="subform">
      <p className="small">เปิดหลังบ้านร้านในแท็บใหม่ 30 นาที ร้านได้รับแจ้งทันที และเห็นทุกอย่างที่ทำ ตอนเข้าแทนเชิญหรือแก้ Owner Admin และถอดคนออกไม่ได้</p>
      <label className="field">
        ในฐานะ
        <select value={role} onChange={(e) => setRole(e.target.value)}>
          <option value="shop_owner">Owner Admin (ทั้งร้าน)</option>
          <option value="shop_branch">Branch (หน้าร้านของสาขาเดียว)</option>
        </select>
      </label>
      {role === 'shop_branch' && branches.length > 0 && (
        <label className="field">
          สาขา
          <select value={branchId} onChange={(e) => setBranchId(e.target.value)}>
            {branches.map((b) => (
              <option key={b.id} value={b.id}>
                {b.name}
              </option>
            ))}
          </select>
        </label>
      )}
      <label className="field">
        เหตุผลหรือเลขเรื่อง (ร้านเห็นข้อความนี้)
        <input value={reason} maxLength={300} onChange={(e) => setReason(e.target.value)} placeholder="เช่น ร้านแจ้งสแกนไม่ได้ เรื่อง #120" />
      </label>
      <div className="row">
        <button
          className="btn small"
          disabled={!ready || busy}
          onClick={async () => {
            setBusy(true);
            await run({ role, branchId: role === 'shop_branch' ? branchId : '', reason });
            setBusy(false);
          }}
        >
          {busy ? 'กำลังเปิด…' : 'เปิดหลังบ้านร้าน'}
        </button>
        <button className="btn ghost small" onClick={cancel}>
          ยกเลิก
        </button>
      </div>
    </div>
  );
}

function ResetForm({ cancel, run }: { cancel: () => void; run: (body: { reason: string; note: string }) => Promise<void> }) {
  const [reason, setReason] = useState('');
  const [note, setNote] = useState('');
  const [busy, setBusy] = useState(false);
  const ready = reason !== '' && (reason !== 'other' || note.trim().length >= 3);
  return (
    <div className="subform">
      <p className="small">สร้างรหัสใหม่ 6 ตัวทันที รหัสเดิมใช้ไม่ได้ตั้งแต่ตอนนี้ ร้านได้รับแจ้งในหลังบ้านร้าน</p>
      <label className="field">
        เหตุผล
        <select value={reason} onChange={(e) => setReason(e.target.value)}>
          <option value="">— เลือก —</option>
          {RESET_REASONS.map(([id, label]) => (
            <option key={id} value={id}>
              {label}
            </option>
          ))}
        </select>
      </label>
      <label className="field">
        รายละเอียด {reason === 'other' ? '(ต้องใส่)' : '(ไม่บังคับ)'}
        <input value={note} maxLength={300} onChange={(e) => setNote(e.target.value)} />
      </label>
      <div className="row">
        <button
          className="btn danger small"
          disabled={!ready || busy}
          onClick={async () => {
            setBusy(true);
            await run({ reason, note });
            setBusy(false);
          }}
        >
          {busy ? 'กำลังเปลี่ยน…' : 'เปลี่ยนรหัสทันที'}
        </button>
        <button className="btn ghost small" onClick={cancel}>
          ยกเลิก
        </button>
      </div>
    </div>
  );
}

function PauseForm({ name, cancel, run }: { name: string; cancel: () => void; run: (note: string) => Promise<void> }) {
  const [note, setNote] = useState('');
  const [busy, setBusy] = useState(false);
  return (
    <div className="subform">
      <p className="small">ระหว่างปิด ลูกค้ากดรับสิทธิ์ของ{name}ไม่ได้ และใช้คูปองที่สาขานี้ไม่ได้ ทั้งกรอกรหัสและสแกน</p>
      <label className="field">
        เหตุผล (ร้านเห็นข้อความนี้)
        <input value={note} maxLength={300} onChange={(e) => setNote(e.target.value)} placeholder="เช่น ปิดปรับปรุงถึงวันที่ 20" />
      </label>
      <div className="row">
        <button
          className="btn danger small"
          disabled={note.trim().length < 3 || busy}
          onClick={async () => {
            setBusy(true);
            await run(note);
            setBusy(false);
          }}
        >
          {busy ? 'กำลังปิด…' : 'ปิดชั่วคราว'}
        </button>
        <button className="btn ghost small" onClick={cancel}>
          ยกเลิก
        </button>
      </div>
    </div>
  );
}
