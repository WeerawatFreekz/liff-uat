// Applications from the website (sluxpop.com/apply): shops, partners and
// companies, before any of them has an account. The team reads, calls, and
// says what became of it. A tab of "ใบสมัคร" (JoinDesk.tsx).
import { useCallback, useEffect, useState, type ReactNode } from 'react';
import {
  api,
  categories,
  shopInviteLink,
  type SiteApplication,
  type SiteApplicationChecks,
  type SiteApplications as Data,
  type SiteInvite,
} from './api';

interface PageProps {
  notify: (m: string) => void;
  onAuthError: (e: unknown) => boolean;
}
type Status = SiteApplication['status'];

const fmt = (iso: string) => new Intl.DateTimeFormat('th-TH', { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(iso));
const num = (n: number) => n.toLocaleString('th-TH');

const STATUS: [Status, string, string][] = [
  ['new', 'ใหม่', 'upcoming'],
  ['talking', 'กำลังคุย', 'draft'],
  ['approved', 'ผ่าน', 'open'],
  ['rejected', 'ไม่ผ่าน', 'closed'],
];
const statusName = (s: Status) => STATUS.find(([k]) => k === s)![1];
const StatusPill = ({ s }: { s: Status }) => <span className={`pill ${STATUS.find(([k]) => k === s)![2]}`}>{statusName(s)}</span>;

const ROLES: [SiteApplication['role'], string][] = [
  ['shop', 'ร้านหรือธุรกิจ'],
  ['partner', 'พาร์ตเนอร์'],
  ['company', 'เชน ห้าง หรือองค์กร'],
];
const KINDS: Record<string, string> = {
  agency: 'เอเจนซี่',
  creator: 'KOL / ครีเอเตอร์',
  refer: 'แนะนำร้าน',
  pos: 'ระบบร้าน / POS',
  mall: 'ห้างสรรพสินค้า',
  market: 'ตลาด',
  franchise: 'แฟรนไชส์',
  brand: 'เชนหลายสาขา',
};
const SIZES: Record<string, string> = {
  '6+': '6 ขึ้นไป',
  '51+': '51 ขึ้นไป',
  '<10k': 'ไม่ถึง 10K',
  '10k-100k': '10K–100K',
  '100k+': '100K ขึ้นไป',
};
const CHANNELS: Record<string, string> = {
  tiktok: 'TikTok',
  instagram: 'Instagram',
  facebook: 'Facebook',
  youtube: 'YouTube',
  line: 'LINE VOOM',
  other: 'อื่นๆ',
};
const size = (s: string) => SIZES[s] ?? s.replace('-', '–');
const who = (a: SiteApplication) => KINDS[a.kind] ?? ROLES.find(([k]) => k === a.role)![1];

export function SiteApplications({ changed, notify, onAuthError }: { changed: () => void } & PageProps) {
  const [status, setStatus] = useState<Status | ''>('new');
  const [role, setRole] = useState('');
  const [text, setText] = useState('');
  const [q, setQ] = useState('');
  const [data, setData] = useState<Data | null>(null);
  const [chosen, setChosen] = useState('');
  const [err, setErr] = useState('');

  useEffect(() => {
    const t = window.setTimeout(() => setQ(text.trim()), 300);
    return () => window.clearTimeout(t);
  }, [text]);

  const load = useCallback(
    async (on: () => boolean = () => true) => {
      try {
        const d = await api.siteApplications({ status, role, q });
        if (!on()) return;
        setData(d);
        setChosen((c) => (d.list.some((x) => x.id === c) ? c : (d.list[0]?.id ?? '')));
        setErr('');
      } catch (e) {
        if (on() && !onAuthError(e)) setErr((e as Error).message);
      }
    },
    [status, role, q, onAuthError],
  );
  useEffect(() => {
    let on = true;
    load(() => on);
    return () => {
      on = false;
    };
  }, [load]);

  // On a phone the details are below the list: go there.
  function choose(id: string) {
    setChosen(id);
    if (window.matchMedia('(max-width: 900px)').matches)
      requestAnimationFrame(() => document.querySelector('.desk-one')?.scrollIntoView({ block: 'start' }));
  }

  if (!data) return err ? <p className="err">{err}</p> : <p className="muted">กำลังโหลด…</p>;
  const all = Object.values(data.counts).reduce((n, x) => n + (x ?? 0), 0);
  if (!all)
    return (
      <div className="card empty">
        <h2>ยังไม่มีใบสมัคร</h2>
        <p className="muted">ส่งลิงก์ sluxpop.com/apply ให้ร้านหรือพาร์ตเนอร์กรอก แล้วใบสมัครจะมาอยู่ที่นี่</p>
      </div>
    );
  const a = data.list.find((x) => x.id === chosen);
  return (
    <>
      <div className="card campaign-filters">
        <div className="fields">
          <input
            type="search"
            aria-label="ค้นหาใบสมัคร"
            placeholder="ค้นหาชื่อ หรือเลขใบสมัคร"
            value={text}
            onChange={(e) => setText(e.target.value)}
          />
          <select aria-label="ประเภทผู้สมัคร" className={role && 'on'} value={role} onChange={(e) => setRole(e.target.value)}>
            <option value="">ทุกประเภท</option>
            {ROLES.map(([k, label]) => (
              <option key={k} value={k}>
                {label}
              </option>
            ))}
          </select>
        </div>
        <div className="chips" role="group" aria-label="สถานะ">
          {STATUS.map(([k, label]) => (
            <button key={k} type="button" aria-pressed={status === k} onClick={() => setStatus(k)}>
              {label} <span>{num(data.counts[k] ?? 0)}</span>
            </button>
          ))}
          <button type="button" aria-pressed={!status} onClick={() => setStatus('')}>
            ทั้งหมด <span>{num(all)}</span>
          </button>
        </div>
      </div>
      {err && (
        <p className="err" role="alert">
          {err}
        </p>
      )}
      {!data.list.length ? (
        <div className="card empty">
          <h2>{q || role ? 'ไม่พบใบสมัครที่ตรงกับตัวกรอง' : 'ไม่มีใบสมัครในสถานะนี้'}</h2>
          <p className="muted">{q || role ? 'ลองล้างคำค้นหรือเลือกทุกประเภท' : 'เลือกสถานะอื่นด้านบนเพื่อดูใบที่เหลือ'}</p>
        </div>
      ) : (
        <div className="desk">
          <div>
            <ul className="desk-list" aria-label="ใบสมัคร">
              {data.list.map((x) => (
                <li key={x.id}>
                  <button type="button" aria-current={x.id === chosen ? 'true' : undefined} onClick={() => choose(x.id)}>
                    <b>{x.name}</b>
                    <StatusPill s={x.status} />
                    <span className="muted small">
                      {who(x)} · {x.province}
                    </span>
                    <span className="muted small">ส่งเมื่อ {fmt(x.createdAt)}</span>
                  </button>
                </li>
              ))}
            </ul>
            {data.more && <p className="muted small">แสดง {num(data.list.length)} ใบแรก ค้นหาชื่อเพื่อดูใบอื่น</p>}
          </div>
          {a && (
            <One
              key={`${a.id} ${a.rev}`}
              a={a}
              onAuthError={onAuthError}
              notify={notify}
              reload={load}
              done={async (msg, to) => {
                notify(msg);
                changed();
                // Follow it to its new status, so the next step (the invitation) is in view.
                if (status && to !== status) setStatus(to);
                else await load();
              }}
            />
          )}
        </div>
      )}
    </>
  );
}

function One({
  a,
  done,
  reload,
  notify,
  onAuthError,
}: {
  a: SiteApplication;
  done: (msg: string, to: Status) => Promise<void>;
  reload: () => Promise<void>;
} & PageProps) {
  const [checks, setChecks] = useState<SiteApplicationChecks | null>(null);
  const [contact, setContact] = useState<{ phone: string; email: string; lineId: string } | null>(null);
  const [note, setNote] = useState(a.note);
  const [link, setLink] = useState(''); // the one just made: it cannot be read again later
  const [replacing, setReplacing] = useState(false);
  const [rejecting, setRejecting] = useState(false);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState('');

  useEffect(() => {
    let on = true;
    api.siteApplicationChecks(a.id).then(
      (c) => on && setChecks(c),
      (e) => on && !onAuthError(e) && setErr((e as Error).message),
    );
    return () => {
      on = false;
    };
  }, [a.id, onAuthError]);

  async function save(status: Status, msg: string) {
    setErr('');
    setBusy(true);
    try {
      await api.saveSiteApplication(a.id, { rev: a.rev, status, note });
      await done(msg, status);
    } catch (e) {
      if (!onAuthError(e)) setErr((e as Error).message);
    } finally {
      setBusy(false);
    }
  }
  const reveal = () =>
    api.siteApplicationContact(a.id).then(setContact, (e) => {
      if (!onAuthError(e)) setErr((e as Error).message);
    });
  async function invite() {
    setErr('');
    setBusy(true);
    try {
      const r = await api.inviteSiteApplication(a.id);
      setLink(shopInviteLink(r.token));
      setReplacing(false);
      notify('สร้างลิงก์เชิญแล้ว');
      await reload();
    } catch (e) {
      if (!onAuthError(e)) setErr((e as Error).message);
    } finally {
      setBusy(false);
    }
  }
  async function copyInvite() {
    const msg = `ใบสมัครของ ${a.name} (${a.ref}) ผ่านแล้ว\nเปิดลิงก์นี้ในมือถือหรือคอมเพื่อกรอกข้อมูลต่อ\n${link}\nเข้าสู่ระบบด้วยเบอร์ที่กรอกในใบสมัคร เบอร์อื่นเปิดไม่ได้\nลิงก์ใช้ได้ครั้งเดียว ภายใน 7 วัน ไม่ต้องส่งต่อให้คนอื่น`;
    try {
      await navigator.clipboard.writeText(msg);
      notify('คัดลอกข้อความเชิญแล้ว');
    } catch {
      window.prompt('คัดลอกข้อความนี้', msg);
    }
  }

  const creator = a.kind === 'creator';
  const facts: [string, ReactNode][] = [
    ['สมัครเป็น', who(a)],
    ...(a.role === 'shop' ? [['ประเภทธุรกิจ', categories.find(([id]) => id === a.category)?.[1]] as [string, ReactNode]] : []),
    ...(creator
      ? ([
          ['ช่องทาง', CHANNELS[a.channel]],
          [
            'โปรไฟล์',
            <a href={a.profileUrl} target="_blank" rel="noopener noreferrer">
              {a.profileUrl.replace(/^https:\/\/(www\.)?/, '')}
            </a>,
          ],
        ] as [string, ReactNode][])
      : []),
    [creator ? 'ผู้ติดตาม' : a.role === 'shop' ? 'สาขา' : 'จำนวนร้าน', size(a.size)],
    ['จังหวัด', a.province],
    ...(a.role === 'shop'
      ? [['ที่ตั้ง', a.where || a.place ? `${a.where || a.place}${a.placeNew ? ' (ไม่มีในรายการ)' : ''}` : 'ไม่ได้ระบุ'] as [string, ReactNode]]
      : []),
    ['มาจาก', a.src === 'line' ? 'LINE' : a.src || 'เว็บไซต์'],
  ];
  const gone = !a.phone;
  const reach: [string, ReactNode][] = [
    ['ชื่อ', a.contactName || 'ลบข้อมูลแล้ว'],
    ['เบอร์', contact?.phone ? <a href={`tel:${contact.phone}`}>{contact.phone}</a> : a.phone || 'ลบข้อมูลแล้ว'],
    ...(a.hasEmail ? [['อีเมล', contact ? <a href={`mailto:${contact.email}`}>{contact.email}</a> : 'กรอกไว้'] as [string, ReactNode]] : []),
    ...(a.hasLine ? [['LINE ID', contact ? contact.lineId : 'กรอกไว้'] as [string, ReactNode]] : []),
  ];
  const warn = checks && (checks.samePhone.length > 0 || checks.ownerShops > 0 || checks.similar.length > 0);
  const open = a.status === 'new' || a.status === 'talking';
  const inviting = a.status === 'approved' && a.role === 'shop';
  const sent = !!a.invite?.usedAt && a.invite.shop !== 'rejected' && a.invite.shop !== '';
  const live = !!a.invite && !a.invite.usedAt && new Date(a.invite.expiresAt) > new Date();

  return (
    <section className="card form desk-one" aria-label={a.name}>
      <div className="head">
        <h2>{a.name}</h2>
        <span className="muted small">{a.ref}</span>
      </div>
      <div className="desk-cols">
        <Facts title="ข้อมูลที่กรอก" rows={facts} />
        <div>
          <Facts title="ผู้ติดต่อ" rows={reach} />
          {!contact && !gone && (
            <button type="button" className="btn link small" onClick={reveal}>
              ดูข้อมูลติดต่อเต็ม
            </button>
          )}
        </div>
      </div>

      {checks && (
        <ul className="desk-checks" aria-label="ผลตรวจ">
          {a.role === 'shop' && a.size === '6+' && <Check>มีหลายสาขา คุยเรื่องแพ็กเกจก่อนให้ผ่าน</Check>}
          {creator && open && <Check>เปิดดูโปรไฟล์ว่าเป็นเจ้าของช่องจริงและคอนเทนต์เหมาะกับร้าน</Check>}
          {checks.ownerShops > 0 && <Check>เบอร์นี้มีร้านในระบบแล้ว {num(checks.ownerShops)} ร้าน</Check>}
          {checks.samePhone.map((x) => (
            <Check key={x.ref}>
              เบอร์นี้เคยส่งใบสมัคร: {x.name} ({x.ref}, {statusName(x.status)})
            </Check>
          ))}
          {checks.similar.map((x, i) => (
            <Check key={i}>
              มีร้านชื่อคล้ายกัน: {x.name}
              {x.place && x.place !== x.name && ` ที่ ${x.place}`}
            </Check>
          ))}
          {!warn && <Check ok>ไม่พบใบสมัครหรือร้านที่ซ้ำกัน</Check>}
          <li>
            <span className="muted small">เบอร์นี้ผู้สมัครพิมพ์เอง ยังไม่ได้ยืนยันด้วย OTP</span>
          </li>
        </ul>
      )}

      {inviting && (
        <div className="stack-lg">
          <h3>ลิงก์เชิญ</h3>
          <p className={sent || live ? 'muted small' : 'notice'}>{inviteText(a.invite)}</p>
          {link && live && (
            <label className="field">
              <span>
                ลิงก์ <span className="hint">คัดลอกตอนนี้ ออกจากใบนี้แล้วจะดูลิงก์เดิมไม่ได้</span>
              </span>
              <input readOnly value={link} onFocus={(e) => e.target.select()} />
            </label>
          )}
        </div>
      )}

      <label className="field">
        <span>
          {rejecting ? 'เหตุผลที่ไม่ผ่าน' : 'บันทึกของทีม'} <span className="hint">ผู้สมัครไม่เห็น</span>
        </span>
        <textarea value={note} onChange={(e) => setNote(e.target.value)} maxLength={1000} rows={3} />
      </label>
      {a.reviewedAt && (
        <p className="muted small">
          แก้ล่าสุด {fmt(a.reviewedAt)} โดย {a.reviewedBy}
          {a.status === 'rejected' && ' · ระบบลบข้อมูลติดต่อหลังไม่ผ่าน 90 วัน'}
        </p>
      )}
      {err && (
        <p className="err" role="alert">
          {err}
        </p>
      )}
      <div className="row">
        {replacing ? (
          <>
            <button type="button" className="btn" disabled={busy} onClick={invite}>
              {busy ? 'กำลังสร้าง…' : 'ยืนยันสร้างลิงก์ใหม่'}
            </button>
            <button type="button" className="btn ghost" onClick={() => setReplacing(false)}>
              ยกเลิก
            </button>
            <span className="muted small">ลิงก์เดิมจะใช้ไม่ได้ทันที</span>
          </>
        ) : rejecting ? (
          <>
            <button type="button" className="btn danger" disabled={busy || !note.trim()} onClick={() => save('rejected', 'บันทึกว่าไม่ผ่านแล้ว')}>
              {busy ? 'กำลังบันทึก…' : 'ยืนยันไม่ผ่าน'}
            </button>
            <button type="button" className="btn ghost" onClick={() => setRejecting(false)}>
              ยกเลิก
            </button>
          </>
        ) : (
          <>
            {open && (
              <button type="button" className="btn" disabled={busy} onClick={() => save('approved', `ให้ ${a.name} ผ่านแล้ว`)}>
                ให้ผ่าน
              </button>
            )}
            {inviting && !sent && !live && (
              <button type="button" className="btn" disabled={busy} onClick={invite}>
                {busy ? 'กำลังสร้าง…' : 'สร้างลิงก์เชิญ'}
              </button>
            )}
            {inviting && live && link && (
              <button type="button" className="btn" onClick={copyInvite}>
                คัดลอกข้อความเชิญ
              </button>
            )}
            {inviting && live && (
              <button type="button" className="btn ghost" disabled={busy} onClick={() => setReplacing(true)}>
                สร้างลิงก์ใหม่
              </button>
            )}
            {a.status === 'new' && (
              <button type="button" className="btn ghost" disabled={busy} onClick={() => save('talking', 'ย้ายไปกำลังคุยแล้ว')}>
                กำลังคุย
              </button>
            )}
            {!open && (
              <button type="button" className="btn ghost" disabled={busy} onClick={() => save('talking', 'เปิดใบสมัครอีกครั้งแล้ว')}>
                กลับไปกำลังคุย
              </button>
            )}
            {note.trim() !== a.note && (
              <button type="button" className="btn ghost" disabled={busy} onClick={() => save(a.status, 'บันทึกแล้ว')}>
                บันทึกข้อความ
              </button>
            )}
            {open && (
              <button type="button" className="btn danger desk-no" disabled={busy} onClick={() => setRejecting(true)}>
                ไม่ผ่าน
              </button>
            )}
          </>
        )}
      </div>
    </section>
  );
}

function inviteText(v: SiteInvite | null): string {
  if (!v) return 'สร้างลิงก์แล้วส่งให้ร้านกรอกข้อมูลเต็ม ลิงก์ใช้ได้ครั้งเดียว ภายใน 7 วัน';
  if (v.usedAt)
    switch (v.shop) {
      case 'approved':
        return 'เปิดร้านแล้ว';
      case 'rejected':
        return 'คำขอเปิดร้านไม่ได้รับอนุมัติ สร้างลิงก์ใหม่ได้ถ้าให้ร้านส่งอีกครั้ง';
      case 'changes':
        return `ร้านส่งข้อมูลแล้วเมื่อ ${fmt(v.usedAt)} กำลังรอร้านแก้ไข`;
      case 'pending':
        return `ร้านส่งข้อมูลแล้วเมื่อ ${fmt(v.usedAt)} ตรวจต่อที่แท็บ "คำขอเปิดร้าน"`;
      default:
        return 'ข้อมูลที่ร้านส่งมาถูกลบแล้ว สร้างลิงก์ใหม่ได้ถ้าให้ร้านส่งอีกครั้ง';
    }
  if (new Date(v.expiresAt) <= new Date()) return `ลิงก์หมดอายุเมื่อ ${fmt(v.expiresAt)} ร้านยังไม่ได้ส่งข้อมูล`;
  return `${v.claimedAt ? `ร้านเปิดลิงก์แล้วเมื่อ ${fmt(v.claimedAt)} ยังไม่ส่งข้อมูล` : `สร้างโดย ${v.by} ยังไม่มีคนเปิด`} ใช้ได้ถึง ${fmt(v.expiresAt)}`;
}

const Facts = ({ title, rows }: { title: string; rows: [string, ReactNode][] }) => (
  <div className="stack-lg">
    <h3>{title}</h3>
    <dl className="desk-facts">
      {rows.map(([k, v]) => (
        <div key={k}>
          <dt>{k}</dt>
          <dd>{v}</dd>
        </div>
      ))}
    </dl>
  </div>
);

const Check = ({ ok, children }: { ok?: boolean; children: ReactNode }) => (
  <li>
    <span className={`pill ${ok ? 'open' : 'draft'}`}>{ok ? 'ผ่าน' : 'ดูอีกครั้ง'}</span> <span>{children}</span>
  </li>
);
