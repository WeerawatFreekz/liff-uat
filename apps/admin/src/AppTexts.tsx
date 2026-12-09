// The app's own texts (menus, buttons, messages) in three languages: out to
// translators as an Excel file and back in, or one changed here. Coupons, shops
// and the rest have their translations in their own forms.
import { useCallback, useEffect, useMemo, useState } from 'react';
import { api, type AppText, type TextLang, type TextsReport } from './api';
import { toBase64 } from './ImageField';

const LANGS: [TextLang, string][] = [
  ['th', 'ไทย'],
  ['en', 'อังกฤษ'],
  ['zh', 'จีน'],
];
const langName = new Map(LANGS);
const num = (n: number) => n.toLocaleString('th-TH');
const MAX_FILE = 4 * 1024 * 1024; // as in the API
const PAGE = 50;

interface PageProps {
  notify: (m: string) => void;
  onAuthError: (e: unknown) => boolean;
}

export function AppTexts({ notify, onAuthError }: PageProps) {
  const [texts, setTexts] = useState<AppText[] | null>(null);
  const [err, setErr] = useState('');
  const [busy, setBusy] = useState(false);
  const load = useCallback(
    () =>
      api.texts().then(setTexts, (e: Error) => {
        if (!onAuthError(e)) setErr(e.message);
      }),
    [onAuthError],
  );
  useEffect(() => {
    load();
  }, [load]);

  async function download() {
    setErr('');
    setBusy(true);
    try {
      const a = document.createElement('a');
      a.href = URL.createObjectURL(await api.exportTexts());
      a.download = `app-texts-${new Date().toLocaleDateString('sv-SE')}.xlsx`;
      a.click();
      setTimeout(() => URL.revokeObjectURL(a.href), 10_000);
    } catch (e) {
      if (!onAuthError(e)) setErr((e as Error).message);
    } finally {
      setBusy(false);
    }
  }

  return (
    <main className="page narrow">
      <div className="head">
        <div>
          <h1>ข้อความในแอป</h1>
          <p className="muted small">
            เมนู ปุ่ม และข้อความของแอปลูกค้า แก้ได้ทั้งไทย อังกฤษ และจีนตัวย่อ ส่วนชื่อคูปอง แคมเปญ แบนเนอร์ และร้าน แก้ในฟอร์มของแต่ละรายการ
          </p>
        </div>
        <button className="btn ghost" disabled={busy} onClick={download}>
          {busy ? 'กำลังสร้างไฟล์…' : 'Export Excel'}
        </button>
      </div>
      {err && (
        <p className="err" role="alert">
          {err}
        </p>
      )}
      <ImportTexts onSaved={load} notify={notify} onAuthError={onAuthError} />
      {texts ? <TextList texts={texts} reload={load} notify={notify} onAuthError={onAuthError} /> : !err && <p className="muted">กำลังโหลด…</p>}
    </main>
  );
}

function ImportTexts({ onSaved, notify, onAuthError }: { onSaved: () => void } & PageProps) {
  const [file, setFile] = useState<{ name: string; data: string } | null>(null);
  const [report, setReport] = useState<TextsReport | null>(null);
  const [err, setErr] = useState('');
  const [busy, setBusy] = useState(false);

  async function run(f: { name: string; data: string }, dryRun: boolean) {
    setErr('');
    setBusy(true);
    try {
      const r = await api.importTexts(f.data, dryRun);
      setReport(r);
      if (!dryRun) {
        setFile(null);
        notify(`นำเข้าข้อความแล้ว ${num(r.ready)} รายการ`);
        onSaved();
      }
    } catch (e) {
      if (dryRun) setReport(null);
      if (!onAuthError(e)) setErr((e as Error).message);
    } finally {
      setBusy(false);
    }
  }
  async function pick(e: React.ChangeEvent<HTMLInputElement>) {
    const f = e.target.files?.[0];
    e.target.value = ''; // the same file can be chosen again after a fix
    if (!f) return;
    setReport(null);
    setFile(null);
    if (f.size > MAX_FILE) return setErr('ไฟล์ใหญ่เกินไป (ไม่เกิน 4 MB)');
    try {
      const next = { name: f.name, data: await toBase64(f) };
      setFile(next);
      await run(next, true);
    } catch (x) {
      setErr((x as Error).message);
    }
  }

  const wrong = report?.changes.filter((c) => c.error) ?? [];
  const good = report?.changes.filter((c) => !c.error) ?? [];
  return (
    <section className="card form">
      <div>
        <h2>Import Excel</h2>
        <p className="muted small">
          ใช้ไฟล์ที่ Export จากหน้านี้ ระบบอ่านเฉพาะช่อง "ที่แก้" ช่องที่เว้นว่างไม่เปลี่ยน มีผู้แปลหลายคน นำเข้าทีละไฟล์ได้
        </p>
      </div>
      <input type="file" accept=".xlsx" aria-label="เลือกไฟล์ Excel" disabled={busy} onChange={pick} />
      {busy && <p className="muted small">กำลังทำงาน…</p>}
      {err && (
        <p className="err" role="alert">
          {err}
        </p>
      )}
      {report && (
        <div className="branches" aria-live="polite">
          <h3>
            {report.dryRun
              ? report.ready
                ? `${file?.name}: พร้อมนำเข้า ${num(report.ready)} รายการ`
                : `${file?.name}: ไม่มีข้อความใหม่ให้นำเข้า`
              : `นำเข้าแล้ว ${num(report.ready)} รายการ ลูกค้าเห็นเมื่อเปิดแอปครั้งถัดไป`}
          </h3>
          {(wrong.length > 0 || report.same > 0) && (
            <p className="small">
              {wrong.length > 0 && `ข้าม ${num(wrong.length)} รายการที่ต้องแก้ แก้ใน Excel แล้วนำเข้าไฟล์เดิมซ้ำได้ `}
              {report.same > 0 && `เหมือนที่ใช้อยู่แล้ว ${num(report.same)} รายการ`}
            </p>
          )}
          {report.dryRun && report.ready > 0 && file && (
            <div className="row">
              <button className="btn" disabled={busy} onClick={() => run(file, false)}>
                นำเข้า {num(report.ready)} รายการ
              </button>
              <button
                className="btn ghost"
                disabled={busy}
                onClick={() => {
                  setReport(null);
                  setFile(null);
                }}
              >
                ยกเลิก
              </button>
            </div>
          )}
          {report.comments.length > 0 && (
            <details open>
              <summary>ความเห็นของผู้แปล ({num(report.comments.length)})</summary>
              <ul className="lines">
                {report.comments.map((c) => (
                  <li key={c.where} className="small">
                    <b>{c.thai}</b> <span className="muted">{c.where}</span>
                    <p>{c.text}</p>
                  </li>
                ))}
              </ul>
            </details>
          )}
          <ul className="lines">
            {[...wrong, ...good].map((c) => (
              <li key={c.where + c.lang} className="text-row">
                <div className="row">
                  {c.error && <span className="pill coupon-used">ต้องแก้</span>}
                  <b style={{ overflowWrap: 'anywhere' }}>{c.thai || '(ไม่มีข้อความไทย)'}</b>
                  <span className="muted small">{c.where}</span>
                </div>
                <dl>
                  {c.was && (
                    <>
                      <dt>เดิม</dt>
                      <dd lang={c.lang}>{c.was}</dd>
                    </>
                  )}
                  <dt>{langName.get(c.lang)}</dt>
                  <dd lang={c.lang}>{c.text}</dd>
                </dl>
                <ul className="findings small">
                  {c.error && <li className="bad">{c.error}</li>}
                  {!c.error && c.long && <li className="warn">ยาวกว่าเดิมมาก อาจไม่พอดีกับปุ่มหรือป้าย</li>}
                  {!c.error && c.legal && <li className="warn">ข้อความยินยอมหรือความเป็นส่วนตัว ตรวจความหมายก่อนนำเข้า</li>}
                </ul>
              </li>
            ))}
          </ul>
        </div>
      )}
    </section>
  );
}

function TextList({ texts, reload, ...page }: { texts: AppText[]; reload: () => void } & PageProps) {
  const [q, setQ] = useState('');
  const [section, setSection] = useState('');
  const [only, setOnly] = useState(false); // changed ones
  const [max, setMax] = useState(PAGE);
  const [editing, setEditing] = useState('');
  const sections = useMemo(() => [...new Set(texts.map((t) => t.section))], [texts]);
  const words = q.toLowerCase().split(/\s+/).filter(Boolean);
  const shown = texts.filter((t) => {
    if ((section && t.section !== section) || (only && !isChanged(t))) return false;
    const all = [t.thai, ...Object.values(t.ours), ...Object.values(t.changed)].join(' ').toLowerCase();
    return words.every((w) => all.includes(w));
  });

  return (
    <section className="card form">
      <h2>ข้อความทั้งหมด ({num(texts.length)})</h2>
      <div className="grid2">
        <input
          type="search"
          aria-label="ค้นหาข้อความ"
          placeholder="ค้นหาข้อความ ภาษาใดก็ได้"
          value={q}
          onChange={(e) => {
            setQ(e.target.value);
            setMax(PAGE);
          }}
        />
        <select
          aria-label="หน้าจอ"
          value={section}
          onChange={(e) => {
            setSection(e.target.value);
            setMax(PAGE);
          }}
        >
          <option value="">ทุกหน้าจอ</option>
          {sections.map((s) => (
            <option key={s}>{s}</option>
          ))}
        </select>
      </div>
      <label className="check-line">
        <input type="checkbox" checked={only} onChange={(e) => setOnly(e.target.checked)} />
        <span>เฉพาะที่แก้แล้ว ({num(texts.filter(isChanged).length)})</span>
      </label>
      {!shown.length && <p className="muted small">ไม่พบข้อความ</p>}
      <ul className="lines">
        {shown.slice(0, max).map((t) => (
          <TextRow key={t.thai} text={t} editing={editing === t.thai} setEditing={(on) => setEditing(on ? t.thai : '')} reload={reload} {...page} />
        ))}
      </ul>
      {shown.length > max && (
        <button className="btn ghost" onClick={() => setMax(max + PAGE)}>
          ดูเพิ่ม (เหลืออีก {num(shown.length - max)})
        </button>
      )}
    </section>
  );
}

const isChanged = (t: AppText) => Object.keys(t.changed).length > 0;

// One text in its three languages, changed in place. Also on สถานะระบบ.
export function TextRow({
  text: t,
  editing,
  setEditing,
  reload,
  ...page
}: { text: AppText; editing: boolean; setEditing: (on: boolean) => void; reload: () => void } & PageProps) {
  return (
    <li className="text-row">
      <div className="line">
        <div className="grow">
          <b>{t.changed.th ?? t.thai}</b> {isChanged(t) && <span className="pill open">แก้แล้ว</span>}
          <p className="muted small">{[t.section, t.note].filter(Boolean).join(' · ')}</p>
          {!editing && (
            <dl>
              {t.changed.th && <TextLine id="th" label="ไทยเดิม" text={t.thai} />}
              {LANGS.filter(([id]) => id !== 'th').map(([id, label]) => (
                <TextLine key={id} id={id} label={label} text={t.changed[id] ?? t.ours[id]} />
              ))}
            </dl>
          )}
        </div>
        {!editing && (
          <button className="btn ghost small" aria-label={`แก้ไข ${t.thai}`} onClick={() => setEditing(true)}>
            แก้ไข
          </button>
        )}
      </div>
      {editing && (
        <EditText
          text={t}
          close={() => setEditing(false)}
          onSaved={() => {
            setEditing(false);
            reload();
          }}
          {...page}
        />
      )}
    </li>
  );
}

const TextLine = ({ id, label, text }: { id: TextLang; label: string; text: string }) => (
  <>
    <dt>{label}</dt>
    <dd lang={id}>{text}</dd>
  </>
);

function EditText({ text, close, onSaved, notify, onAuthError }: { text: AppText; close: () => void; onSaved: () => void } & PageProps) {
  const [value, setValue] = useState<Record<TextLang, string>>({ ...text.ours, ...text.changed });
  const [err, setErr] = useState('');
  const [busy, setBusy] = useState(false);

  async function save(e: React.FormEvent) {
    e.preventDefault();
    setErr('');
    setBusy(true);
    try {
      await api.saveText({ thai: text.thai, ...value });
      notify('บันทึกข้อความแล้ว ลูกค้าเห็นเมื่อเปิดแอปครั้งถัดไป');
      onSaved();
    } catch (x) {
      if (!onAuthError(x)) setErr((x as Error).message);
      setBusy(false);
    }
  }

  return (
    <form className="subform" onSubmit={save}>
      {/\{\w+\}/.test(text.thai) && <p className="muted small">คงคำใน {'{ }'} ไว้ทุกตัวอักษร ระบบเติมข้อมูลให้ · [day|days] คือ เอกพจน์|พหูพจน์</p>}
      {text.legal && <p className="notice">ข้อความยินยอมหรือความเป็นส่วนตัว ควรให้ผู้ดูแลเรื่อง PDPA ตรวจก่อน และทั้ง 3 ภาษาต้องมีความหมายตรงกัน</p>}
      {LANGS.map(([id, label], i) => (
        <label key={id} className="field">
          <span>
            {label}{' '}
            {value[id] !== text.ours[id] && (
              <button type="button" className="btn link small" onClick={() => setValue({ ...value, [id]: text.ours[id] })}>
                คืนข้อความตั้งต้น
              </button>
            )}
          </span>
          <textarea
            lang={id}
            aria-label={`${label} ของ ${text.thai}`}
            rows={value[id].length > 70 ? 3 : 1}
            value={value[id]}
            onChange={(e) => setValue({ ...value, [id]: e.target.value.replace(/\n/g, ' ') })}
            autoFocus={i === 0}
          />
          {id === 'th' && value.th !== (text.changed.th ?? text.ours.th) && <span className="hint">อังกฤษและจีนไม่เปลี่ยนตาม ถ้าความหมายเปลี่ยน ให้แก้ด้วย</span>}
        </label>
      ))}
      {err && (
        <p className="err" role="alert">
          {err}
        </p>
      )}
      <div className="row" style={{ justifyContent: 'flex-end' }}>
        <button type="button" className="btn ghost small" disabled={busy} onClick={close}>
          ยกเลิก
        </button>
        <button className="btn small" disabled={busy}>
          {busy ? 'กำลังบันทึก…' : 'บันทึก'}
        </button>
      </div>
    </form>
  );
}
