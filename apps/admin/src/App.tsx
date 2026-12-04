import { useCallback, useEffect, useMemo, useState, type FormEvent } from 'react';
import { api, ApiError, auth, campaignLink, setUnauthorizedHandler, type Campaign, type Claim, type Me, type Workspace } from './api';
import { Login, Setup } from './Auth';

type View = { name: 'list' } | { name: 'form'; campaign?: Campaign } | { name: 'claims'; campaign: Campaign };

const fmt = (iso: string) =>
  new Intl.DateTimeFormat('th-TH', { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(iso));
const num = (n: number) => n.toLocaleString('th-TH');

// <input type="datetime-local"> works in the browser's time zone (Thai time for us).
const toLocalInput = (iso: string) => {
  const d = new Date(iso);
  return new Date(d.getTime() - d.getTimezoneOffset() * 60000).toISOString().slice(0, 16);
};
const fromLocalInput = (v: string) => new Date(v).toISOString();

const phaseLabel: Record<Campaign['phase'], string> = {
  draft: 'ฉบับร่าง',
  upcoming: 'รอเปิด',
  open: 'เปิดรับ',
  full: 'เต็มแล้ว',
  closed: 'ปิดแล้ว',
};

const setupToken = () => location.hash.match(/^#\/setup\/([\w-]+)$/)?.[1] ?? '';

export function App() {
  const [me, setMe] = useState<Me | null | undefined>(undefined); // undefined = still checking
  const [setup, setSetup] = useState(setupToken);
  const [view, setView] = useState<View>({ name: 'list' });
  const [toast, setToast] = useState('');

  const notify = useCallback((msg: string) => {
    setToast(msg);
    window.setTimeout(() => setToast(''), 2500);
  }, []);

  // Any 401 (expired, idle or revoked session) sends the user back to sign-in.
  const onAuthError = useCallback((e: unknown) => e instanceof ApiError && e.status === 401, []);

  // A setup link pasted into a tab that already has the console open only changes the hash.
  useEffect(() => {
    const onHash = () => setSetup(setupToken());
    window.addEventListener('hashchange', onHash);
    return () => window.removeEventListener('hashchange', onHash);
  }, []);

  useEffect(() => {
    setUnauthorizedHandler(() => setMe(null));
    if (setup) return;
    auth
      .me()
      .then(setMe)
      .catch(() => setMe(null));
  }, [setup]);

  if (setup)
    return (
      <Setup
        token={setup}
        onDone={() => {
          history.replaceState(null, '', location.pathname); // drop the used link from the address bar
          setSetup('');
        }}
      />
    );
  if (me === undefined) return <div className="login muted">กำลังโหลด…</div>;
  if (me === null) return <Login onDone={setMe} />;

  return (
    <>
      <nav className="topnav">
        <div className="inner">
          <button className="btn link brand" onClick={() => setView({ name: 'list' })}>
            <span className="dot" /> Admin Console
          </button>
          <div className="row">
            <span className="muted small">{me.email}</span>
            <button
              className="btn ghost small"
              onClick={async () => {
                await auth.logout().catch(() => undefined);
                setMe(null);
                setView({ name: 'list' });
              }}
            >
              ออกจากระบบ
            </button>
          </div>
        </div>
      </nav>
      {me.recoveryCodesLeft !== undefined && me.recoveryCodesLeft <= 3 && !me.viaToken && (
        <div className="page" style={{ paddingBottom: 0 }}>
          <p className="notice">
            เหลือ recovery code {me.recoveryCodesLeft} ชุด ขอลิงก์ตั้งค่าใหม่ (-admin-reset) เพื่อออกชุดใหม่
          </p>
        </div>
      )}
      {view.name === 'list' && <CampaignList go={setView} notify={notify} onAuthError={onAuthError} />}
      {view.name === 'form' && (
        <CampaignForm
          campaign={view.campaign}
          onDone={(msg) => {
            notify(msg);
            setView({ name: 'list' });
          }}
          onCancel={() => setView({ name: 'list' })}
          onAuthError={onAuthError}
        />
      )}
      {view.name === 'claims' && <Claims campaign={view.campaign} back={() => setView({ name: 'list' })} />}
      {toast && <div className="toast">{toast}</div>}
    </>
  );
}

function CampaignList({
  go,
  notify,
  onAuthError,
}: {
  go: (v: View) => void;
  notify: (m: string) => void;
  onAuthError: (e: unknown) => boolean;
}) {
  const [items, setItems] = useState<Campaign[] | null>(null);
  const [err, setErr] = useState('');

  const load = useCallback(async () => {
    try {
      setItems(await api.campaigns());
      setErr('');
    } catch (e) {
      if (!onAuthError(e)) setErr((e as Error).message);
    }
  }, [onAuthError]);

  useEffect(() => {
    load();
    const t = window.setInterval(load, 10000); // live counts while the page is open
    return () => window.clearInterval(t);
  }, [load]);

  async function setStatus(c: Campaign, status: Campaign['status'], confirmText: string) {
    if (!window.confirm(confirmText)) return;
    try {
      await api.update(c, { status });
      notify(status === 'closed' ? 'ปิดแคมเปญแล้ว' : 'เปิดแคมเปญแล้ว');
      load();
    } catch (e) {
      if (!onAuthError(e)) window.alert((e as Error).message);
    }
  }

  async function copy(c: Campaign) {
    const link = campaignLink(c.id);
    try {
      await navigator.clipboard.writeText(link);
      notify('คัดลอกลิงก์แล้ว');
    } catch {
      window.prompt('คัดลอกลิงก์นี้', link);
    }
  }

  return (
    <main className="page">
      <div className="head">
        <h1>แคมเปญ</h1>
        <button className="btn" onClick={() => go({ name: 'form' })}>
          + สร้างแคมเปญ
        </button>
      </div>
      {err && <p className="err">{err}</p>}
      {items === null && !err && <p className="muted">กำลังโหลด…</p>}
      {items?.length === 0 && (
        <div className="card empty">
          <p>ยังไม่มีแคมเปญ</p>
          <p className="muted small">กด "สร้างแคมเปญ" เพื่อเริ่ม</p>
        </div>
      )}
      <div className="list">
        {items?.map((c) => {
          const pct = Math.min(100, (c.granted / c.capacity) * 100);
          return (
            <div className="item" key={c.id}>
              {c.imageUrl ? <img className="thumb" src={c.imageUrl} alt="" /> : <div className="thumb">🎟</div>}
              <div className="grow">
                <div className="row">
                  <span className={`pill ${c.phase}`}>{phaseLabel[c.phase]}</span>
                  <span className="title">{c.title}</span>
                </div>
                <p className="muted small">
                  {c.workspaceName} · {fmt(c.opensAt)} – {fmt(c.closesAt)}
                </p>
                <div className="row small">
                  <div className="meter">
                    <span style={{ width: `${pct}%` }} />
                  </div>
                  <span>
                    ได้สิทธิ์ <b>{num(c.granted)}</b> / {num(c.capacity)}
                  </span>
                  <span className="muted">· เข้าคิว {num(c.queued)}</span>
                </div>
              </div>
              <div className="actions">
                <button className="btn ghost small" onClick={() => copy(c)} disabled={c.status === 'draft'}>
                  คัดลอกลิงก์
                </button>
                <button className="btn ghost small" onClick={() => go({ name: 'claims', campaign: c })}>
                  ผู้ได้สิทธิ์
                </button>
                <button className="btn ghost small" onClick={() => go({ name: 'form', campaign: c })}>
                  แก้ไข
                </button>
                {c.status === 'open' && (
                  <button className="btn danger small" onClick={() => setStatus(c, 'closed', `ปิดรับสิทธิ์ "${c.title}" ?`)}>
                    ปิด
                  </button>
                )}
                {c.status !== 'open' && (
                  <button
                    className="btn small"
                    onClick={() => setStatus(c, 'open', `เปิดให้ลูกค้าเห็นและรับสิทธิ์ "${c.title}" ?`)}
                  >
                    {c.status === 'draft' ? 'เผยแพร่' : 'เปิดอีกครั้ง'}
                  </button>
                )}
              </div>
            </div>
          );
        })}
      </div>
    </main>
  );
}

const NEW_WS = '__new__';

function CampaignForm({
  campaign,
  onDone,
  onCancel,
  onAuthError,
}: {
  campaign?: Campaign;
  onDone: (msg: string) => void;
  onCancel: () => void;
  onAuthError: (e: unknown) => boolean;
}) {
  const editing = !!campaign;
  const locked = editing && campaign.queued > 0; // seats and opening time are fixed once people queue

  const [workspaces, setWorkspaces] = useState<Workspace[]>([]);
  const [wsChoice, setWsChoice] = useState('');
  const [newSlug, setNewSlug] = useState('');
  const [newName, setNewName] = useState('');
  const [title, setTitle] = useState(campaign?.title ?? '');
  const [description, setDescription] = useState(campaign?.description ?? '');
  const [imageUrl, setImageUrl] = useState(campaign?.imageUrl ?? '');
  const [capacity, setCapacity] = useState(String(campaign?.capacity ?? 100));
  const [opensAt, setOpensAt] = useState(() => {
    if (campaign) return toLocalInput(campaign.opensAt);
    const d = new Date(Date.now() + 3600_000);
    d.setMinutes(0, 0, 0);
    return toLocalInput(d.toISOString());
  });
  const [closesAt, setClosesAt] = useState(() =>
    campaign ? toLocalInput(campaign.closesAt) : toLocalInput(new Date(Date.now() + 7 * 86400_000).toISOString()),
  );
  const [err, setErr] = useState('');
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (editing) return;
    api
      .workspaces()
      .then((ws) => {
        setWorkspaces(ws);
        setWsChoice(ws[0]?.id ?? NEW_WS);
      })
      .catch((e) => {
        if (!onAuthError(e)) setErr((e as Error).message);
      });
  }, [editing, onAuthError]);

  const imageOk = useMemo(() => {
    if (!imageUrl) return true;
    try {
      return new URL(imageUrl).protocol === 'https:';
    } catch {
      return false;
    }
  }, [imageUrl]);

  function validate(): string {
    if (!title.trim()) return 'กรุณาใส่ชื่อแคมเปญ';
    if (!(Number(capacity) > 0) || !Number.isInteger(Number(capacity))) return 'จำนวนสิทธิ์ต้องเป็นจำนวนเต็มมากกว่า 0';
    if (!imageOk) return 'ลิงก์รูปต้องขึ้นต้นด้วย https://';
    if (!opensAt || !closesAt || new Date(closesAt) <= new Date(opensAt)) return 'เวลาปิดต้องอยู่หลังเวลาเปิด';
    if (!editing && wsChoice === NEW_WS && !/^[a-z0-9][a-z0-9-]{1,40}$/.test(newSlug))
      return 'รหัสร้านใช้ a-z, 0-9 และ - (2–41 ตัว)';
    return '';
  }

  async function save(status?: 'draft' | 'open') {
    const v = validate();
    setErr(v);
    if (v) return;
    setBusy(true);
    try {
      if (editing) {
        const body: Record<string, unknown> = {};
        if (title !== campaign.title) body.title = title.trim();
        if (description !== campaign.description) body.description = description;
        if (imageUrl !== campaign.imageUrl) body.imageUrl = imageUrl.trim();
        if (!locked && Number(capacity) !== campaign.capacity) body.capacity = Number(capacity);
        if (!locked && fromLocalInput(opensAt) !== new Date(campaign.opensAt).toISOString())
          body.opensAt = fromLocalInput(opensAt);
        if (fromLocalInput(closesAt) !== new Date(campaign.closesAt).toISOString()) body.closesAt = fromLocalInput(closesAt);
        if (Object.keys(body).length) await api.update(campaign, body);
        onDone('บันทึกแล้ว');
      } else {
        const ws = workspaces.find((w) => w.id === wsChoice);
        await api.create({
          workspaceSlug: ws ? ws.slug : newSlug,
          workspaceName: ws ? ws.name : newName.trim() || newSlug,
          title: title.trim(),
          description,
          imageUrl: imageUrl.trim(),
          capacity: Number(capacity),
          opensAt: fromLocalInput(opensAt),
          closesAt: fromLocalInput(closesAt),
          status,
        });
        onDone(status === 'draft' ? 'บันทึกฉบับร่างแล้ว' : 'สร้างแคมเปญแล้ว');
      }
    } catch (e) {
      if (!onAuthError(e)) setErr((e as Error).message);
    } finally {
      setBusy(false);
    }
  }

  return (
    <main className="page narrow">
      <div className="head">
        <h1>{editing ? 'แก้ไขแคมเปญ' : 'สร้างแคมเปญ'}</h1>
        <button className="btn ghost" onClick={onCancel}>
          ยกเลิก
        </button>
      </div>
      <form
        className="card form"
        onSubmit={(e) => {
          e.preventDefault();
          save(editing ? undefined : 'open');
        }}
      >
        {editing ? (
          <p className="muted small">ร้าน: {campaign.workspaceName || campaign.workspaceId}</p>
        ) : (
          <label className="field">
            ร้าน
            <select value={wsChoice} onChange={(e) => setWsChoice(e.target.value)}>
              {workspaces.map((w) => (
                <option key={w.id} value={w.id}>
                  {w.name} ({w.slug})
                </option>
              ))}
              <option value={NEW_WS}>+ ร้านใหม่</option>
            </select>
          </label>
        )}
        {!editing && wsChoice === NEW_WS && (
          <div className="grid2">
            <label className="field">
              รหัสร้าน <span className="hint">ภาษาอังกฤษตัวเล็ก เช่น cafe-siam</span>
              <input value={newSlug} onChange={(e) => setNewSlug(e.target.value.toLowerCase())} />
            </label>
            <label className="field">
              ชื่อร้าน
              <input value={newName} onChange={(e) => setNewName(e.target.value)} />
            </label>
          </div>
        )}

        <label className="field">
          ชื่อแคมเปญ
          <input value={title} onChange={(e) => setTitle(e.target.value)} maxLength={120} />
        </label>
        <label className="field">
          รายละเอียด / เงื่อนไข
          <textarea value={description} onChange={(e) => setDescription(e.target.value)} maxLength={2000} />
        </label>
        <label className="field">
          ลิงก์รูป <span className="hint">https:// สัดส่วน 16:9 (เช่น 1200×675)</span>
          <input value={imageUrl} onChange={(e) => setImageUrl(e.target.value)} placeholder="https://…" />
        </label>
        {imageUrl && imageOk && <img className="preview" src={imageUrl} alt="" />}

        {locked && <p className="notice">มีคนเข้าคิวแล้ว {num(campaign.queued)} คน จึงแก้จำนวนสิทธิ์และเวลาเปิดไม่ได้</p>}
        <div className="grid2">
          <label className="field">
            จำนวนสิทธิ์
            <input
              type="number"
              min={1}
              step={1}
              value={capacity}
              onChange={(e) => setCapacity(e.target.value)}
              disabled={locked}
            />
          </label>
          <div />
          <label className="field">
            เปิดรับ <span className="hint">เวลาไทย</span>
            <input type="datetime-local" value={opensAt} onChange={(e) => setOpensAt(e.target.value)} disabled={locked} />
          </label>
          <label className="field">
            ปิดรับ <span className="hint">เวลาไทย</span>
            <input type="datetime-local" value={closesAt} onChange={(e) => setClosesAt(e.target.value)} />
          </label>
        </div>

        {err && <p className="err">{err}</p>}
        <div className="row" style={{ justifyContent: 'flex-end' }}>
          {!editing && (
            <button type="button" className="btn ghost" disabled={busy} onClick={() => save('draft')}>
              บันทึกฉบับร่าง
            </button>
          )}
          <button className="btn" disabled={busy}>
            {busy ? 'กำลังบันทึก…' : editing ? 'บันทึก' : 'เผยแพร่'}
          </button>
        </div>
      </form>
    </main>
  );
}

function Claims({ campaign, back }: { campaign: Campaign; back: () => void }) {
  const [status, setStatus] = useState('granted');
  const [rows, setRows] = useState<Claim[] | null>(null);
  const [err, setErr] = useState('');

  useEffect(() => {
    setRows(null);
    api
      .claims(campaign, status)
      .then(setRows)
      .catch((e) => setErr((e as Error).message));
  }, [campaign, status]);

  function downloadCsv() {
    if (!rows) return;
    const esc = (v: string | number) => `"${String(v).replaceAll('"', '""')}"`;
    const lines = [
      ['คิว', 'สถานะ', 'ชื่อ LINE', 'เบอร์ (ปิดบางส่วน)', 'เวลา'].map(esc).join(','),
      ...rows.map((r) => [r.queueNo, r.status, r.name, r.phone, fmt(r.claimedAt)].map(esc).join(',')),
    ];
    // BOM so Excel opens Thai text correctly
    const blob = new Blob(['﻿' + lines.join('\r\n')], { type: 'text/csv;charset=utf-8' });
    const a = document.createElement('a');
    a.href = URL.createObjectURL(blob);
    a.download = `claims-${campaign.id.slice(0, 8)}-${status}.csv`;
    a.click();
    URL.revokeObjectURL(a.href);
  }

  return (
    <main className="page">
      <div className="head">
        <div>
          <button className="btn link" onClick={back}>
            ‹ กลับ
          </button>
          <h1>{campaign.title}</h1>
          <p className="muted small">{campaign.workspaceName}</p>
        </div>
      </div>
      <div className="stats">
        <div className="stat">
          <div className="muted small">ได้สิทธิ์</div>
          <div className="v">
            {num(campaign.granted)} / {num(campaign.capacity)}
          </div>
        </div>
        <div className="stat">
          <div className="muted small">เข้าคิวทั้งหมด</div>
          <div className="v">{num(campaign.queued)}</div>
        </div>
        <div className="stat">
          <div className="muted small">สถานะ</div>
          <div className="v" style={{ fontSize: '1.1rem' }}>
            {phaseLabel[campaign.phase]}
          </div>
        </div>
      </div>
      <div className="card">
        <div className="head" style={{ marginBottom: 12 }}>
          <select value={status} onChange={(e) => setStatus(e.target.value)} style={{ width: 'auto' }}>
            <option value="granted">ได้สิทธิ์</option>
            <option value="full">ไม่ได้ (เต็ม)</option>
            <option value="all">ทั้งหมด</option>
          </select>
          <button className="btn ghost small" onClick={downloadCsv} disabled={!rows?.length}>
            ดาวน์โหลด CSV
          </button>
        </div>
        {err && <p className="err">{err}</p>}
        {rows === null && !err && <p className="muted">กำลังโหลด…</p>}
        {rows?.length === 0 && <p className="muted">ยังไม่มีรายการ</p>}
        {!!rows?.length && (
          <div style={{ overflowX: 'auto' }}>
            <table>
              <thead>
                <tr>
                  <th>คิว</th>
                  <th>ชื่อ LINE</th>
                  <th>เบอร์</th>
                  <th>สถานะ</th>
                  <th>เวลา</th>
                </tr>
              </thead>
              <tbody>
                {rows.map((r) => (
                  <tr key={r.queueNo}>
                    <td className="num">{num(r.queueNo)}</td>
                    <td>{r.name}</td>
                    <td className="num">{r.phone}</td>
                    <td>{r.status === 'granted' ? 'ได้สิทธิ์' : r.status === 'full' ? 'เต็ม' : 'ไม่ผ่าน'}</td>
                    <td>{fmt(r.claimedAt)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
        {rows?.length === 2000 && <p className="muted small">แสดง 2,000 รายการแรก</p>}
      </div>
    </main>
  );
}
