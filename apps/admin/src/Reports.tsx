// รายงานทางอีเมล: Operation builds a report (what to count, how to split it,
// which numbers), sees the email as it will look, and picks who gets it and
// how often (admin_reports.go). Reports hold counts only, never customers.
import { useEffect, useMemo, useRef, useState } from 'react';
import {
  api,
  categories,
  type Report,
  type ReportEvery,
  type ReportGroupBy,
  type ReportInput,
  type ReportMetric,
  type ReportOption,
  type ReportSend,
} from './api';

const fmt = (iso: string) => new Intl.DateTimeFormat('th-TH', { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(iso));
const day = (d: string) => new Intl.DateTimeFormat('th-TH', { dateStyle: 'medium' }).format(new Date(d + 'T00:00:00+07:00'));

const EVERY: [ReportEvery, string, string][] = [
  ['day', 'ทุกวัน', 'ยอดของเมื่อวาน'],
  ['week', 'ทุกสัปดาห์', 'ยอด 7 วันก่อนวันส่ง'],
  ['month', 'ทุกเดือน', 'ยอดของเดือนที่แล้วทั้งเดือน'],
];
const WEEKDAYS = ['', 'จันทร์', 'อังคาร', 'พุธ', 'พฤหัสบดี', 'ศุกร์', 'เสาร์', 'อาทิตย์'];
const GROUPS: [ReportGroupBy, string][] = [
  ['', 'ไม่แบ่ง (ยอดรวมอย่างเดียว)'],
  ['shop', 'ร้าน'],
  ['campaign', 'คูปอง'],
  ['category', 'หมวด'],
  ['source', 'ช่องทางที่ลูกค้าเข้ามา'],
  ['day', 'วัน'],
  ['branch', 'สาขาที่ใช้คูปอง'],
  ['province', 'จังหวัดที่ใช้คูปอง'],
];
const METRICS: [ReportMetric, string, string][] = [
  ['views', 'คนกดดู', 'เปิดหน้าคูปอง'],
  ['claims', 'รับคูปอง', 'กดรับสิทธิ์สำเร็จ'],
  ['used', 'ใช้คูปอง', 'ใช้ที่ร้านหรือผ่านลิงก์'],
  ['rate', 'อัตราการใช้', 'ใช้ ÷ รับ'],
];
const SOURCES: [string, string][] = [
  ['banner', 'แบนเนอร์หน้าแรก'],
  ['shelf', 'ชั้นวางหน้าแรก'],
  ['search', 'ค้นหา'],
  ['near', 'ใกล้ฉัน'],
  ['shop', 'หน้าร้าน'],
  ['link', 'ลิงก์ใน LINE'],
  ['', 'ไม่ทราบที่มา'],
];

const blank = (): ReportInput => ({
  name: '',
  spec: {
    shops: [],
    campaigns: [],
    categories: [],
    sources: [],
    groupBy: 'campaign',
    metrics: ['claims', 'used', 'rate'],
    top: 20,
    compare: true,
    opens: false,
    searches: false,
    watch: true,
  },
  every: 'week',
  weekday: 1,
  monthday: 1,
  hour: 8,
  recipients: [],
  enabled: true,
});

// Only the fields the API takes: a saved report also has its id, next send and so on.
const inputOf = (r: ReportInput): ReportInput => ({
  name: r.name,
  spec: { ...r.spec },
  every: r.every,
  weekday: r.weekday,
  monthday: r.monthday,
  hour: r.hour,
  recipients: r.recipients,
  enabled: r.enabled,
});

const hh = (h: number) => `${String(h).padStart(2, '0')}:00`;

function when(r: ReportInput) {
  if (r.every === 'day') return `ทุกวัน ${hh(r.hour)}`;
  if (r.every === 'week') return `ทุกวัน${WEEKDAYS[r.weekday]} ${hh(r.hour)}`;
  return `ทุกวันที่ ${r.monthday} ${hh(r.hour)}`;
}

const toggle = <T,>(list: T[], v: T) => (list.includes(v) ? list.filter((x) => x !== v) : [...list, v]);

type Page = { notify: (m: string) => void; onAuthError: (e: unknown) => boolean };

export function Reports({ notify, onAuthError }: Page) {
  const [list, setList] = useState<Report[] | null>(null);
  const [mailReady, setMailReady] = useState(true);
  const [edit, setEdit] = useState<{ id: string | null; draft: ReportInput } | null>(null);
  const [err, setErr] = useState('');

  const fail = (e: unknown) => {
    if (!onAuthError(e)) setErr((e as Error).message);
  };
  const load = () =>
    api
      .reports()
      .then((r) => {
        setList(r.reports);
        setMailReady(r.mailReady);
      })
      .catch(fail);
  useEffect(() => void load(), []);

  if (edit)
    return (
      <Editor
        id={edit.id}
        start={edit.draft}
        mailReady={mailReady}
        notify={notify}
        onAuthError={onAuthError}
        close={() => {
          setEdit(null);
          load();
        }}
      />
    );

  return (
    <main className="page">
      <div className="head">
        <div>
          <h1>รายงานทางอีเมล</h1>
          <p className="muted small">
            สร้างรายงานที่อยากติดตาม เลือกว่าจะดูร้านไหน คูปองไหน แบ่งตามอะไร แล้วตั้งให้ส่งอีเมลถึงใครก็ได้ ทุกวัน ทุกสัปดาห์ หรือทุกเดือน รายงานมีแต่ตัวเลขรวม
            ไม่มีข้อมูลส่วนตัวของลูกค้า
          </p>
        </div>
        <button className="btn" onClick={() => setEdit({ id: null, draft: blank() })}>
          สร้างรายงาน
        </button>
      </div>
      {!mailReady && (
        <p className="notice">
          ยังส่งอีเมลไม่ได้ เพราะยังไม่ได้ตั้งค่า RESEND_API_KEY และ REPORT_FROM ใน .env ของเซิร์ฟเวอร์ สร้างและบันทึกรายงานไว้ก่อนได้ ระบบจะเริ่มส่งเมื่อตั้งค่าเสร็จ
        </p>
      )}
      {err && (
        <p className="err" role="alert">
          {err}
        </p>
      )}
      {list === null ? (
        <p className="muted">กำลังโหลด…</p>
      ) : list.length === 0 ? (
        <div className="card">
          <p>ยังไม่มีรายงาน กด "สร้างรายงาน" เพื่อเริ่ม เช่น ยอดใช้คูปองรายสัปดาห์ของแต่ละร้าน ส่งให้ทีมขายทุกวันจันทร์</p>
        </div>
      ) : (
        <div className="card table-card">
          <table>
            <thead>
              <tr>
                <th>รายงาน</th>
                <th>ส่ง</th>
                <th>ผู้รับ</th>
                <th>ส่งล่าสุด</th>
                <th>ครั้งต่อไป</th>
              </tr>
            </thead>
            <tbody>
              {list.map((r) => (
                <tr key={r.id}>
                  <td>
                    <button className="btn link" onClick={() => setEdit({ id: r.id, draft: r })}>
                      {r.name}
                    </button>
                    <div className="muted small">แก้ล่าสุดโดย {r.updatedBy || r.createdBy}</div>
                  </td>
                  <td>{when(r)}</td>
                  <td title={r.recipients.join(', ')}>{r.recipients.length} คน</td>
                  <td>
                    {r.last ? (
                      <>
                        <span className={`pill ${r.last.ok ? 'open' : 'draft'}`}>{r.last.ok ? 'ส่งแล้ว' : 'ส่งไม่สำเร็จ'}</span>
                        <div className="muted small">
                          {fmt(r.last.at)}
                          {r.last.test && ' (ทดสอบ)'}
                        </div>
                      </>
                    ) : (
                      <span className="muted">ยังไม่เคยส่ง</span>
                    )}
                  </td>
                  <td>{r.enabled && r.nextAt ? fmt(r.nextAt) : <span className="pill closed">หยุดส่ง</span>}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </main>
  );
}

function Editor({
  id,
  start,
  mailReady,
  notify,
  onAuthError,
  close,
}: Page & { id: string | null; start: ReportInput; mailReady: boolean; close: () => void }) {
  const [r, setR] = useState<ReportInput>(() => inputOf(start));
  const [to, setTo] = useState(start.recipients.join('\n'));
  const [opts, setOpts] = useState<{ shops: ReportOption[]; campaigns: ReportOption[] } | null>(null);
  const [preview, setPreview] = useState<{ html: string; subject: string; period: string } | null>(null);
  const [previewErr, setPreviewErr] = useState('');
  const [sends, setSends] = useState<ReportSend[]>([]);
  const [err, setErr] = useState('');
  const [busy, setBusy] = useState(false);
  const [sure, setSure] = useState(false);
  const saved = useRef(JSON.stringify(inputOf(start)));

  const fail = (e: unknown) => {
    if (!onAuthError(e)) setErr((e as Error).message);
  };
  const spec = r.spec;
  const setSpec = (s: Partial<ReportInput['spec']>) => setR({ ...r, spec: { ...spec, ...s } });
  const recipients = useMemo(
    () =>
      to
        .split(/[\s,;]+/)
        .map((x) => x.trim())
        .filter(Boolean),
    [to],
  );
  const current: ReportInput = { ...r, recipients };
  const dirty = JSON.stringify(current) !== saved.current;

  useEffect(() => {
    api.reportOptions().then(setOpts).catch(fail);
    if (id)
      api
        .reportSends(id)
        .then((x) => setSends(x.sends))
        .catch(fail);
  }, [id]);

  // The email as it will look, a moment after the last change.
  const previewKey = JSON.stringify({ name: r.name, spec, every: r.every });
  useEffect(() => {
    if (spec.metrics.length === 0) {
      setPreviewErr('เลือกตัวเลขอย่างน้อย 1 อย่าง');
      return;
    }
    const t = setTimeout(() => {
      api
        .reportPreview({ ...r, recipients: [] })
        .then((p) => {
          setPreview(p);
          setPreviewErr('');
        })
        .catch((e) => {
          if (!onAuthError(e)) setPreviewErr((e as Error).message);
        });
    }, 500);
    return () => clearTimeout(t);
  }, [previewKey]);

  const campName = new Map(opts?.campaigns.map((c) => [c.id, c]));

  async function save() {
    setBusy(true);
    setErr('');
    try {
      const out = await api.reportSave(id, current);
      notify(id ? 'บันทึกรายงานแล้ว' : 'สร้างรายงานแล้ว');
      saved.current = JSON.stringify(current);
      if (!id) {
        close();
        return;
      }
      setR(inputOf(out));
    } catch (e) {
      fail(e);
    }
    setBusy(false);
  }

  async function test() {
    if (!id) return;
    setBusy(true);
    setErr('');
    try {
      const out = await api.reportTest(id);
      notify(`ส่งรายงานทดสอบถึง ${out.to} แล้ว`);
    } catch (e) {
      fail(e);
    }
    api
      .reportSends(id)
      .then((x) => setSends(x.sends))
      .catch(() => {});
    setBusy(false);
  }

  async function remove() {
    if (!id) return;
    setBusy(true);
    try {
      await api.reportDelete(id);
      notify('ลบรายงานแล้ว');
      close();
    } catch (e) {
      fail(e);
      setBusy(false);
    }
  }

  const usedOnly = spec.groupBy === 'branch' || spec.groupBy === 'province';

  return (
    <main className="page">
      <div className="head">
        <div>
          <button className="btn link" onClick={close}>
            ← รายงานทั้งหมด
          </button>
          <h1>{id ? r.name || 'รายงาน' : 'สร้างรายงาน'}</h1>
        </div>
      </div>
      {err && (
        <p className="err" role="alert">
          {err}
        </p>
      )}
      <div className="report-edit">
        <div className="report-form">
          <section className="card stack-lg">
            <label className="field">
              ชื่อรายงาน
              <input
                value={r.name}
                maxLength={120}
                placeholder="เช่น ยอดใช้คูปองรายสัปดาห์ ทีมขาย"
                onChange={(e) => setR({ ...r, name: e.target.value })}
              />
            </label>
          </section>

          <section className="card stack-lg">
            <h2>ดูข้อมูลของ</h2>
            <p className="muted small">ไม่เลือก = ทั้งหมด</p>
            <Picker
              label="ร้าน"
              placeholder="พิมพ์ชื่อร้านเพื่อเพิ่ม"
              options={opts?.shops ?? []}
              picked={spec.shops}
              onChange={(shops) =>
                // Coupons of a shop no longer picked would match nothing.
                setSpec({
                  shops,
                  campaigns: spec.campaigns.filter((c) => !shops.length || shops.includes(campName.get(c)?.shopId ?? '')),
                })
              }
            />
            <Picker
              label="คูปอง"
              placeholder="พิมพ์ชื่อคูปองเพื่อเพิ่ม"
              options={(opts?.campaigns ?? []).filter((c) => spec.shops.length === 0 || spec.shops.includes(c.shopId!))}
              picked={spec.campaigns}
              gone="คูปองที่ลบไปแล้ว"
              onChange={(campaigns) => setSpec({ campaigns })}
            />
            <div className="field">
              หมวด
              <div className="chips">
                {categories
                  .filter(([k]) => k)
                  .map(([k, label]) => (
                    <button
                      key={k}
                      type="button"
                      aria-pressed={spec.categories.includes(k)}
                      onClick={() => setSpec({ categories: toggle(spec.categories, k) })}
                    >
                      {label}
                    </button>
                  ))}
              </div>
            </div>
            <div className="field">
              ช่องทางที่ลูกค้าเข้ามา
              <div className="chips">
                {SOURCES.map(([k, label]) => (
                  <button
                    key={k || 'none'}
                    type="button"
                    aria-pressed={spec.sources.includes(k)}
                    onClick={() => setSpec({ sources: toggle(spec.sources, k) })}
                  >
                    {label}
                  </button>
                ))}
              </div>
            </div>
          </section>

          <section className="card stack-lg">
            <h2>ตัวเลขในรายงาน</h2>
            <div className="field">
              ตัวเลข (เรียงตามลำดับที่กด)
              <div className="chips">
                {METRICS.map(([k, label, hint]) => (
                  <button
                    key={k}
                    type="button"
                    title={hint}
                    aria-pressed={spec.metrics.includes(k)}
                    onClick={() => setSpec({ metrics: toggle(spec.metrics, k) })}
                  >
                    {label}
                  </button>
                ))}
              </div>
            </div>
            <div className="grid2">
              <label className="field">
                แบ่งตาราง
                <select value={spec.groupBy} onChange={(e) => setSpec({ groupBy: e.target.value as ReportGroupBy })}>
                  {GROUPS.map(([k, label]) => (
                    <option key={k} value={k}>
                      {label}
                    </option>
                  ))}
                </select>
              </label>
              {spec.groupBy && spec.groupBy !== 'day' && (
                <label className="field">
                  แสดง
                  <select value={spec.top} onChange={(e) => setSpec({ top: Number(e.target.value) })}>
                    {[5, 10, 20, 50, 100].map((n) => (
                      <option key={n} value={n}>
                        {n} อันดับแรก
                      </option>
                    ))}
                  </select>
                </label>
              )}
            </div>
            {usedOnly && <p className="muted small">สาขาและจังหวัดรู้ได้ตอนใช้คูปองเท่านั้น ตารางนี้จึงมีแค่ยอดใช้คูปอง</p>}
            <div className="stack-lg">
              <label className="check-line">
                <input type="checkbox" checked={spec.compare} onChange={(e) => setSpec({ compare: e.target.checked })} />
                <span>
                  เทียบกับช่วงก่อนหน้า<span className="hint">เช่น สัปดาห์นี้เทียบสัปดาห์ก่อน เป็น +/- %</span>
                </span>
              </label>
              <label className="check-line">
                <input type="checkbox" checked={spec.watch} onChange={(e) => setSpec({ watch: e.target.checked })} />
                <span>
                  คูปองที่ต้องจับตา<span className="hint">หมดเขตใน 7 วัน หรือสิทธิ์เหลือไม่ถึง 10%</span>
                </span>
              </label>
              <label className="check-line">
                <input type="checkbox" checked={spec.opens} onChange={(e) => setSpec({ opens: e.target.checked })} />
                <span>
                  จำนวนครั้งที่เปิดแอป<span className="hint">ทั้งแอป ไม่แยกร้าน</span>
                </span>
              </label>
              <label className="check-line">
                <input type="checkbox" checked={spec.searches} onChange={(e) => setSpec({ searches: e.target.checked })} />
                <span>
                  คำค้นยอดนิยม 10 อันดับ<span className="hint">ทั้งแอป เฉพาะคำที่ค้นอย่างน้อย 3 ครั้ง</span>
                </span>
              </label>
            </div>
          </section>

          <section className="card stack-lg">
            <h2>ส่งเมื่อไร ถึงใคร</h2>
            <div className="chips">
              {EVERY.map(([k, label]) => (
                <button key={k} type="button" aria-pressed={r.every === k} onClick={() => setR({ ...r, every: k })}>
                  {label}
                </button>
              ))}
            </div>
            <div className="grid2">
              {r.every === 'week' && (
                <label className="field">
                  วัน
                  <select value={r.weekday} onChange={(e) => setR({ ...r, weekday: Number(e.target.value) })}>
                    {WEEKDAYS.slice(1).map((d, i) => (
                      <option key={d} value={i + 1}>
                        วัน{d}
                      </option>
                    ))}
                  </select>
                </label>
              )}
              {r.every === 'month' && (
                <label className="field">
                  วันที่
                  <select value={r.monthday} onChange={(e) => setR({ ...r, monthday: Number(e.target.value) })}>
                    {Array.from({ length: 28 }, (_, i) => (
                      <option key={i} value={i + 1}>
                        {i + 1}
                      </option>
                    ))}
                  </select>
                </label>
              )}
              <label className="field">
                เวลา (เวลาไทย)
                <select value={r.hour} onChange={(e) => setR({ ...r, hour: Number(e.target.value) })}>
                  {Array.from({ length: 24 }, (_, h) => (
                    <option key={h} value={h}>
                      {hh(h)}
                    </option>
                  ))}
                </select>
              </label>
            </div>
            <p className="muted small">
              {when(r)} · {EVERY.find(([k]) => k === r.every)![2]}
            </p>
            <label className="field">
              อีเมลผู้รับ <span className="hint">บรรทัดละคน หรือคั่นด้วยจุลภาค ไม่เกิน 30 คน ผู้รับแต่ละคนไม่เห็นอีเมลของคนอื่น</span>
              <textarea rows={4} value={to} placeholder={'sales@example.com\nmanager@shop.co.th'} onChange={(e) => setTo(e.target.value)} />
              <span className="hint">{recipients.length} คน</span>
            </label>
            <label className="check-line">
              <input type="checkbox" checked={r.enabled} onChange={(e) => setR({ ...r, enabled: e.target.checked })} />
              <span>
                ส่งอัตโนมัติ<span className="hint">ปิดไว้ถ้าอยากหยุดส่งชั่วคราวโดยไม่ลบรายงาน</span>
              </span>
            </label>
          </section>

          <div className="row">
            <button className="btn" disabled={busy || !dirty} onClick={save}>
              {id ? 'บันทึก' : 'สร้างรายงาน'}
            </button>
            {id && (
              <button
                className="btn ghost"
                disabled={busy || dirty || !mailReady}
                title={!mailReady ? 'ยังไม่ได้ตั้งค่าการส่งอีเมล' : dirty ? 'บันทึกก่อนส่งทดสอบ' : ''}
                onClick={test}
              >
                ส่งทดสอบถึงฉัน
              </button>
            )}
            <button className="btn ghost" disabled={busy} onClick={close}>
              ยกเลิก
            </button>
            {id &&
              (sure ? (
                <button className="btn danger" disabled={busy} onClick={remove}>
                  ยืนยันลบรายงาน
                </button>
              ) : (
                <button className="btn danger" disabled={busy} onClick={() => setSure(true)}>
                  ลบ
                </button>
              ))}
          </div>

          {id && sends.length > 0 && (
            <section className="card stack-lg">
              <h2>ประวัติการส่ง</h2>
              <ul className="plain-list">
                {sends.map((s, i) => (
                  <li key={i}>
                    <span className={`pill ${s.ok ? 'open' : 'draft'}`}>{s.ok ? 'ส่งแล้ว' : 'ไม่สำเร็จ'}</span> {fmt(s.at)}
                    {s.test && ' · ทดสอบ'} · ยอด {s.from === s.to ? day(s.from) : `${day(s.from)} – ${day(s.to)}`} · {s.recipients.length}{' '}
                    คน
                    {s.error && <div className="err small">{s.error}</div>}
                  </li>
                ))}
              </ul>
            </section>
          )}
        </div>

        <aside className="report-preview">
          <div className="card stack-lg">
            <h2>ตัวอย่างอีเมล</h2>
            {previewErr ? (
              <p className="err small">{previewErr}</p>
            ) : preview ? (
              <>
                <p className="small">
                  <span className="muted">หัวข้อ:</span> {preview.subject}
                </p>
                <p className="muted small">ใช้ตัวเลขจริงของ {preview.period} (ถ้าส่งวันนี้)</p>
              </>
            ) : (
              <p className="muted small">กำลังสร้างตัวอย่าง…</p>
            )}
            {preview && <iframe title="ตัวอย่างอีเมล" sandbox="" srcDoc={preview.html} className="report-frame" />}
          </div>
        </aside>
      </div>
    </main>
  );
}

/** Pick shops or coupons: type to find, press to add; the picked ones show as chips to take off. */
function Picker({
  label,
  placeholder,
  options,
  picked,
  gone = 'ลบไปแล้ว',
  onChange,
}: {
  label: string;
  placeholder: string;
  options: ReportOption[];
  picked: string[];
  gone?: string;
  onChange: (ids: string[]) => void;
}) {
  const [find, setFind] = useState('');
  const byId = new Map(options.map((o) => [o.id, o]));
  const q = find.trim().toLowerCase();
  const found = q ? options.filter((o) => !picked.includes(o.id) && `${o.name} ${o.shop ?? ''}`.toLowerCase().includes(q)).slice(0, 8) : [];
  return (
    <div className="field">
      {label}
      {picked.length > 0 && (
        <div className="chips">
          {picked.map((id) => (
            <button
              key={id}
              type="button"
              aria-pressed="true"
              aria-label={`เอา ${byId.get(id)?.name ?? gone} ออก`}
              onClick={() => onChange(picked.filter((x) => x !== id))}
            >
              {byId.get(id)?.name ?? gone} ✕
            </button>
          ))}
        </div>
      )}
      <input value={find} placeholder={placeholder} onChange={(e) => setFind(e.target.value)} />
      {q && (
        <ul className="pick-list">
          {found.length === 0 && <li className="muted small">ไม่พบ</li>}
          {found.map((o) => (
            <li key={o.id}>
              <button
                type="button"
                onClick={() => {
                  onChange([...picked, o.id]);
                  setFind('');
                }}
              >
                {o.name}
                {(o.shop || o.ended) && (
                  <span className="muted small">
                    {o.shop && ` · ${o.shop}`}
                    {o.ended && ' · จบแล้ว'}
                  </span>
                )}
              </button>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
