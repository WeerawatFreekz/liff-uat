// Helping a shop (part 5): act as the shop in its back office, change a branch
// code at once, close a branch for a while. The shop is told each time, and
// what it was told is listed here too.
import { useCallback, useEffect, useState } from 'react';
import { api, type ShopHelp, type Workspace } from './api';

export interface HelpStore {
  data: ShopHelp | null;
  err: string;
  reload: () => Promise<void>;
}

/** What a shop was told, Admin visits and which branches are closed, loaded once per shop page. */
export function useShopHelp(shopId: string, onAuthError: (e: unknown) => boolean): HelpStore {
  const [data, setData] = useState<ShopHelp | null>(null);
  const [err, setErr] = useState('');
  const reload = useCallback(
    () =>
      api.shopHelp(shopId).then(setData, (e) => {
        if (!onAuthError(e)) setErr((e as Error).message);
      }),
    [shopId, onAuthError],
  );
  useEffect(() => {
    void reload();
  }, [reload]);
  return { data, err, reload };
}

const when = (s: string) => new Date(s).toLocaleString('th-TH', { dateStyle: 'medium', timeStyle: 'short' });

const RESET_REASONS: [string, string][] = [
  ['leaked', 'รหัสหลุด ลูกค้ารู้รหัส'],
  ['staff_left', 'พนักงานที่รู้รหัสลาออก'],
  ['shop_asked', 'ร้านขอให้เปลี่ยน'],
  ['other', 'อื่นๆ'],
];

type Common = { shop: Workspace; help: HelpStore; notify: (m: string) => void; onAuthError: (e: unknown) => boolean };

/** Run a change, tell the admin, load the shop's help again; errors stay beside the form. */
function useRun({ help, notify, onAuthError }: Common) {
  const [err, setErr] = useState('');
  const [busy, setBusy] = useState(false);
  const run = async (fn: () => Promise<string>) => {
    setErr('');
    setBusy(true);
    try {
      notify(await fn());
      await help.reload();
      return true;
    } catch (e) {
      if (!onAuthError(e)) setErr((e as Error).message);
      return false;
    } finally {
      setBusy(false);
    }
  };
  return { err, busy, run };
}

/** The "act as the shop" button at the top of a shop page, its form and the one-time link. */
export function ActAs(props: Common) {
  const { shop, help } = props;
  const [open, setOpen] = useState(false);
  const [link, setLink] = useState<{ link: string; endsAt: string } | null>(null);
  const { err, run } = useRun(props);

  return (
    <div className="act-as">
      {!open && !link && (
        <button className="btn ghost small" disabled={!help.data} onClick={() => setOpen(true)}>
          เข้าแทนร้าน…
        </button>
      )}
      {open && help.data && (
        <ActForm
          branches={help.data.branches}
          cancel={() => setOpen(false)}
          run={(body) =>
            run(async () => {
              setLink(await api.actAs(shop.id, body));
              setOpen(false);
              return 'ร้านได้รับแจ้งแล้ว กดเปิดหลังบ้านร้านได้เลย';
            }).then(() => undefined)
          }
        />
      )}
      {err && (
        <p className="err" role="alert">
          {err}
        </p>
      )}
      {link && (
        <div className="subform" role="status">
          <p className="small">
            ลิงก์นี้ใช้ได้ถึง {new Date(link.endsAt).toLocaleTimeString('th-TH', { hour: '2-digit', minute: '2-digit' })} อย่าส่งต่อให้ใคร
          </p>
          <div className="row">
            <a className="btn small" href={link.link} target="_blank" rel="noopener noreferrer" onClick={() => setLink(null)}>
              เปิดหลังบ้านร้านในแท็บใหม่
            </a>
            <button className="btn ghost small" onClick={() => setLink(null)}>
              ปิด
            </button>
          </div>
        </div>
      )}
    </div>
  );
}

/** Open or closed for now, beside a branch's name. */
export function BranchState({ id, help }: { id: string; help: HelpStore }) {
  const b = help.data?.branches.find((x) => x.id === id);
  if (!b) return null;
  return b.paused ? (
    <span className="pill draft" title={b.pausedNote}>
      ปิดชั่วคราว
    </span>
  ) : (
    <span className="pill open">เปิดอยู่</span>
  );
}

/** Change a branch's code at once, close it for a while or open it again. */
export function BranchHelp(props: Common & { id: string; name: string; onCodeChanged: () => void }) {
  const { shop, help, id, name, onCodeChanged } = props;
  const [doing, setDoing] = useState<'reset' | 'pause' | null>(null);
  const [newCode, setNewCode] = useState('');
  const { err, busy, run } = useRun(props);
  const b = help.data?.branches.find((x) => x.id === id);
  if (!b) return null;
  const done = (ok: boolean) => {
    if (ok) setDoing(null);
  };

  return (
    <div className="branch-help">
      {b.paused && <p className="muted small">ปิดอยู่: {b.pausedNote}</p>}
      {!doing && (
        <div className="row">
          <button className="btn ghost small" disabled={busy} onClick={() => setDoing('reset')}>
            เปลี่ยนรหัสทันที
          </button>
          {b.paused ? (
            <button
              className="btn ghost small"
              disabled={busy}
              onClick={() =>
                run(async () => {
                  await api.pauseBranch(shop.id, id, { paused: false, note: '' });
                  return `เปิด${name}อีกครั้งแล้ว`;
                })
              }
            >
              เปิดสาขา
            </button>
          ) : (
            <button className="btn ghost small" disabled={busy} onClick={() => setDoing('pause')}>
              ปิดชั่วคราว…
            </button>
          )}
        </div>
      )}
      {doing === 'reset' && (
        <ResetForm
          cancel={() => setDoing(null)}
          run={(body) =>
            run(async () => {
              const r = await api.resetBranchCode(shop.id, id, body);
              setNewCode(r.redeemCode);
              onCodeChanged();
              return `เปลี่ยนรหัสของ${name}แล้ว`;
            }).then(done)
          }
        />
      )}
      {doing === 'pause' && (
        <PauseForm
          name={name}
          cancel={() => setDoing(null)}
          run={(note) =>
            run(async () => {
              await api.pauseBranch(shop.id, id, { paused: true, note });
              return `ปิด${name}ชั่วคราวแล้ว`;
            }).then(done)
          }
        />
      )}
      {err && (
        <p className="err" role="alert">
          {err}
        </p>
      )}
      {newCode && (
        <div className="subform" role="status">
          <p>
            รหัสใหม่: <strong className="mono">{newCode}</strong>
          </p>
          <p className="muted small">รหัสเดิมใช้ไม่ได้แล้ว ร้านได้รับแจ้งในหลังบ้านร้าน Owner Admin เห็นรหัสใหม่ที่หน้า "สาขาและแจ้งเตือน"</p>
          <button className="btn ghost small" onClick={() => setNewCode('')}>
            ปิด
          </button>
        </div>
      )}
    </div>
  );
}

type Shown = 'all' | 'notices' | 'visits';

/** What the shop was told and when Admin went in as the shop, newest first. */
export function ShopHistory({ help }: { help: HelpStore }) {
  const [shown, setShown] = useState<Shown>('all');
  if (help.err)
    return (
      <p className="err" role="alert">
        {help.err}
      </p>
    );
  if (!help.data) return <p className="muted small">กำลังโหลด…</p>;
  const { notices, visits } = help.data;
  const rows = [
    ...(shown !== 'visits'
      ? notices.map((n) => ({ key: n.id, at: n.createdAt, title: n.title, detail: [n.byAdmin, n.body].filter(Boolean).join(' · ') }))
      : []),
    ...(shown !== 'notices'
      ? visits.map((v) => ({
          key: v.id,
          at: v.startedAt,
          title: `${v.admin} เข้าแทนร้านในฐานะ ${v.role === 'shop_owner' ? 'Owner Admin' : `Branch ${v.branch || 'สาขาหลัก'}`}`,
          detail: `ถึง ${when(v.endedAt ?? v.endsAt)} · ${v.reason} · ทำ ${v.actions.length} รายการ`,
        }))
      : []),
  ].sort((a, b) => b.at.localeCompare(a.at));
  const tabs: [Shown, string][] = [
    ['all', 'ทั้งหมด'],
    ['notices', `แจ้งร้าน (${notices.length})`],
    ['visits', `เข้าแทนร้าน (${visits.length})`],
  ];

  return (
    <>
      <div className="seg" role="group" aria-label="เลือกประวัติ">
        {tabs.map(([k, label]) => (
          <button key={k} type="button" aria-pressed={shown === k} onClick={() => setShown(k)}>
            {label}
          </button>
        ))}
      </div>
      {rows.length === 0 ? (
        <p className="muted small">ยังไม่มีประวัติ ทุกครั้งที่เปลี่ยนรหัส ปิดสาขา หรือเข้าแทนร้าน จะขึ้นที่นี่ และร้านเห็นด้วย</p>
      ) : (
        <ul className="lines">
          {rows.map((r) => (
            <li key={r.key}>
              <strong>{r.title}</strong>
              <div className="muted small">
                {when(r.at)}
                {r.detail && ` · ${r.detail}`}
              </div>
            </li>
          ))}
        </ul>
      )}
    </>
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
