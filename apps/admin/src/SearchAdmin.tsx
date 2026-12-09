// Search in LIFF: synonym groups (words that mean the same), and what
// customers searched in the last 30 days, above all what found nothing.
import { useCallback, useEffect, useState } from 'react';
import {
  api,
  categories,
  type SearchAdminData,
  type SearchBrand,
  type SearchHealth,
  type SearchInterp,
  type SearchStat,
  type SynonymGroup,
  type SynonymKind,
} from './api';

type BrandEdit = { id: string | null; name: string; aliases: string; sells: string; category: string };
const categoryName = (id: string) => categories.find(([c]) => c === id)?.[1] ?? id;

const kindLabel: Record<SynonymKind, string> = {
  same: 'ชื่อเดียวกัน / ชื่อเล่นแบรนด์',
  related: 'เกี่ยวข้อง (แสดงใน “ที่ใกล้เคียง”)',
};
const pct = (a: number, b: number) => (b ? `${Math.round((a * 100) / b)}%` : '–');

const num = (n: number) => n.toLocaleString('th-TH');
const splitWords = (s: string) =>
  s
    .split(/[,\n]/)
    .map((w) => w.trim())
    .filter(Boolean);

export function SearchAdmin({
  notify,
  onAuthError,
}: {
  notify: (msg: string) => void;
  onAuthError: (e: unknown) => boolean;
}) {
  const [data, setData] = useState<SearchAdminData | null>(null);
  const [err, setErr] = useState('');
  const [editing, setEditing] = useState<{ id: string | null; text: string; kind: SynonymKind } | null>(null);
  const [busy, setBusy] = useState(false);
  const [brandEdit, setBrandEdit] = useState<BrandEdit | null>(null);
  // The model's answer being turned into a group or brand: marked used once saved.
  const [promoting, setPromoting] = useState<string | null>(null);

  const fail = useCallback(
    (e: unknown) => {
      if (!onAuthError(e)) setErr((e as Error).message);
    },
    [onAuthError],
  );
  const load = useCallback(() => {
    api.search().then(setData).catch(fail);
  }, [fail]);
  useEffect(load, [load]);

  async function save() {
    if (!editing) return;
    setBusy(true);
    setErr('');
    try {
      await api.saveSynonyms(editing.id, splitWords(editing.text), editing.kind);
      if (promoting) await api.markInterpretation(promoting, 'promoted');
      notify('บันทึกกลุ่มคำแล้ว');
      setEditing(null);
      setPromoting(null);
      load();
    } catch (e) {
      fail(e);
    } finally {
      setBusy(false);
    }
  }

  async function saveBrand() {
    if (!brandEdit) return;
    setBusy(true);
    setErr('');
    try {
      await api.saveBrand({
        id: brandEdit.id,
        name: brandEdit.name.trim(),
        aliases: splitWords(brandEdit.aliases),
        sells: splitWords(brandEdit.sells),
        category: brandEdit.category,
      });
      if (promoting) await api.markInterpretation(promoting, 'promoted');
      notify('บันทึกแบรนด์แล้ว');
      setBrandEdit(null);
      setPromoting(null);
      load();
    } catch (e) {
      fail(e);
    } finally {
      setBusy(false);
    }
  }

  async function removeBrand(b: SearchBrand) {
    if (!confirm(`ลบแบรนด์ "${b.name}"?`)) return;
    try {
      await api.deleteBrand(b.id);
      notify('ลบแล้ว');
      load();
    } catch (e) {
      fail(e);
    }
  }

  async function dismiss(x: SearchInterp) {
    try {
      await api.markInterpretation(x.query, 'dismissed');
      load();
    } catch (e) {
      fail(e);
    }
  }

  // The model's answer as a starting point; the admin checks and saves.
  function brandFrom(x: SearchInterp) {
    const name = x.result.brands?.[0] ?? x.query;
    setPromoting(x.query);
    setEditing(null);
    setBrandEdit({
      id: null,
      name,
      aliases: x.query !== name ? x.query : '',
      sells: (x.result.related ?? []).join(', '),
      category: x.result.category,
    });
  }
  function groupFrom(x: SearchInterp) {
    const words = [x.query, ...(x.result.keywords ?? []).filter((k) => k !== x.query)];
    setPromoting(x.query);
    setBrandEdit(null);
    setEditing({ id: null, text: words.join(', '), kind: 'same' });
  }

  async function remove(g: SynonymGroup) {
    if (!confirm(`ลบกลุ่มคำ "${g.words.join(', ')}"?`)) return;
    try {
      await api.deleteSynonyms(g.id);
      notify('ลบแล้ว');
      load();
    } catch (e) {
      fail(e);
    }
  }

  // A search that found nothing: start a synonym group with it.
  const addFrom = (q: string, next = '') => setEditing({ id: null, text: next ? `${q}, ${next}` : `${q}, `, kind: 'same' });

  const healthRow = (h: SearchHealth, label: string) => (
    <tr key={h.day}>
      <td>{label}</td>
      <td style={{ textAlign: 'right' }}>{num(h.searches)}</td>
      <td style={{ textAlign: 'right' }}>
        {num(h.searchP50)} / {num(h.searchP95)}
      </td>
      <td style={{ textAlign: 'right' }}>{num(h.llmCalls)}</td>
      <td style={{ textAlign: 'right' }}>{num(h.llmCached)}</td>
      <td style={{ textAlign: 'right' }}>
        {num(h.llmFailed)} / {num(h.llmLimited)}
      </td>
      <td style={{ textAlign: 'right' }}>{num(h.llmBackup)}</td>
      <td style={{ textAlign: 'right' }}>{num(h.llmTokens)}</td>
      <td style={{ textAlign: 'right' }}>
        {num(h.llmP50)} / {num(h.llmP95)}
      </td>
    </tr>
  );

  const statTable = (rows: SearchStat[], zero: boolean) =>
    rows.length === 0 ? (
      <p className="muted card">ยังไม่มีข้อมูล</p>
    ) : (
      <div className="card flat" style={{ padding: 0, overflowX: 'auto' }}>
        <table>
          <thead>
            <tr>
              <th>คำค้น</th>
              <th style={{ textAlign: 'right' }}>ค้นหา</th>
              <th style={{ textAlign: 'right' }}>ไม่พบ</th>
              <th style={{ textAlign: 'right' }}>กดดูผล</th>
              {zero && <th />}
            </tr>
          </thead>
          <tbody>
            {rows.map((r) => (
              <tr key={r.query}>
                <td>{r.query}</td>
                <td style={{ textAlign: 'right' }}>{num(r.searches)}</td>
                <td style={{ textAlign: 'right' }}>{num(r.zero)}</td>
                <td style={{ textAlign: 'right' }}>{num(r.clicks)}</td>
                {zero && (
                  <td style={{ textAlign: 'right' }}>
                    <button className="btn ghost small" onClick={() => addFrom(r.query)}>
                      + คำพ้อง
                    </button>
                  </td>
                )}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    );

  return (
    <main className="page">
      <div className="head">
        <div>
          <h1>การค้นหา</h1>
          <p className="muted small">
            ค้นจากชื่อคูปอง ร้าน แท็ก และรายละเอียด · พิมพ์ผิดเล็กน้อยก็เจอ · พิมพ์ลืมเปลี่ยนภาษาก็เจอ
            {data && (
              <>
                {' · '}ค้นตามความหมาย: {data.meaning ? 'เปิด' : 'ปิด'} · โมเดลภาษาอ่านประโยคยาว:{' '}
                {data.typhoon ? `เปิด (${data.llm})` : 'ปิด'}
              </>
            )}
          </p>
        </div>
      </div>
      {err && <p className="err">{err}</p>}
      {!data ? (
        <p className="muted">กำลังโหลด…</p>
      ) : (
        <>
          <section className="stack-lg">
            <div className="head">
              <div>
                <h2>กลุ่มคำ</h2>
                <p className="muted small">
                  ชื่อเดียวกัน: ค้นคำไหนก็เจอเหมือนกัน เช่น Brew Lab = บรูแล็บ · เกี่ยวข้อง: ไปด้วยกันแต่ไม่ใช่สิ่งเดียวกัน
                  เช่น หมูกระทะ ~ ปิ้งย่าง จะแสดงในส่วน “ที่ใกล้เคียง”
                </p>
              </div>
              <button className="btn" onClick={() => setEditing({ id: null, text: '', kind: 'same' })}>
                + เพิ่มกลุ่มคำ
              </button>
            </div>
            {editing && (
              <div className="card form">
                <label className="field">
                  คำในกลุ่ม <span className="hint">คั่นด้วยจุลภาค (,) อย่างน้อย 2 คำ สูงสุด 20 คำ</span>
                  <textarea
                    value={editing.text}
                    onChange={(e) => setEditing({ ...editing, text: e.target.value })}
                    placeholder="นวด, สปา, massage"
                    autoFocus
                  />
                </label>
                <label className="field">
                  ชนิด
                  <select value={editing.kind} onChange={(e) => setEditing({ ...editing, kind: e.target.value as SynonymKind })}>
                    <option value="same">{kindLabel.same}</option>
                    <option value="related">{kindLabel.related}</option>
                  </select>
                </label>
                <div className="row" style={{ justifyContent: 'flex-end' }}>
                  <button className="btn ghost" onClick={() => setEditing(null)} disabled={busy}>
                    ยกเลิก
                  </button>
                  <button className="btn" onClick={save} disabled={busy}>
                    บันทึก
                  </button>
                </div>
              </div>
            )}
            <div className="list">
              {data.synonyms.map((g) => (
                <div key={g.id} className="item no-thumb">
                  <div className="grow">
                    {g.words.join(' · ')}
                    {g.kind === 'related' && <span className="muted small"> · เกี่ยวข้อง</span>}
                    {data.synonyms.some((o) => o.id !== g.id && (o.kind ?? 'same') === (g.kind ?? 'same') && o.words.some((w) => g.words.includes(w))) && (
                      <span className="pill draft">มีคำซ้ำกับกลุ่มอื่น ควรรวมเป็นกลุ่มเดียว</span>
                    )}
                  </div>
                  <div className="actions">
                    <button className="btn ghost small" onClick={() => setEditing({ id: g.id, text: g.words.join(', '), kind: g.kind ?? 'same' })}>
                      แก้ไข
                    </button>
                    <button className="btn danger small" onClick={() => remove(g)}>
                      ลบ
                    </button>
                  </div>
                </div>
              ))}
            </div>
          </section>

          <section className="stack-lg">
            <div className="head">
              <div>
                <h2>แบรนด์</h2>
                <p className="muted small">
                  ชื่อเรียกอื่น = แบรนด์เดียวกัน (คูปองของแบรนด์นี้ขึ้นเป็นผลตรง) · ขายอะไร = ถ้ายังไม่มีคูปองของแบรนด์นี้
                  จะแสดงร้านแนวเดียวกันใน “ที่ใกล้เคียง” เช่น สตาบัค → กาแฟร้านอื่น
                </p>
              </div>
              <button
                className="btn"
                onClick={() => {
                  setPromoting(null);
                  setBrandEdit({ id: null, name: '', aliases: '', sells: '', category: '' });
                }}
              >
                + เพิ่มแบรนด์
              </button>
            </div>
            {brandEdit && (
              <div className="card form">
                <label className="field">
                  ชื่อแบรนด์
                  <input
                    value={brandEdit.name}
                    onChange={(e) => setBrandEdit({ ...brandEdit, name: e.target.value })}
                    placeholder="สตาร์บัคส์"
                    autoFocus
                  />
                </label>
                <label className="field">
                  ชื่อเรียกอื่น <span className="hint">คั่นด้วยจุลภาค: ทับศัพท์ ภาษาอังกฤษ คำที่ลูกค้าพิมพ์ผิดบ่อย</span>
                  <input
                    value={brandEdit.aliases}
                    onChange={(e) => setBrandEdit({ ...brandEdit, aliases: e.target.value })}
                    placeholder="สตาบัค, starbucks"
                  />
                </label>
                <label className="field">
                  ขายอะไร <span className="hint">คำทั่วไป ไม่ใส่ชื่อแบรนด์อื่น</span>
                  <input
                    value={brandEdit.sells}
                    onChange={(e) => setBrandEdit({ ...brandEdit, sells: e.target.value })}
                    placeholder="กาแฟ, คาเฟ่, coffee"
                  />
                </label>
                <label className="field">
                  หมวด
                  <select value={brandEdit.category} onChange={(e) => setBrandEdit({ ...brandEdit, category: e.target.value })}>
                    <option value="">ไม่ระบุ</option>
                    {categories
                      .filter(([id]) => id)
                      .map(([id, label]) => (
                        <option key={id} value={id}>
                          {label}
                        </option>
                      ))}
                  </select>
                </label>
                <div className="row" style={{ justifyContent: 'flex-end' }}>
                  <button
                    className="btn ghost"
                    onClick={() => {
                      setBrandEdit(null);
                      setPromoting(null);
                    }}
                    disabled={busy}
                  >
                    ยกเลิก
                  </button>
                  <button className="btn" onClick={saveBrand} disabled={busy}>
                    บันทึก
                  </button>
                </div>
              </div>
            )}
            <div className="list">
              {data.brands.map((b) => (
                <div key={b.id} className="item no-thumb">
                  <div className="grow">
                    <strong>{b.name}</strong>
                    {b.aliases.length > 0 && <span> · {b.aliases.join(' · ')}</span>}
                    {b.sells.length > 0 && <span className="muted small"> · ขาย: {b.sells.join(', ')}</span>}
                    {b.category && <span className="muted small"> · {categoryName(b.category)}</span>}
                  </div>
                  <div className="actions">
                    <button
                      className="btn ghost small"
                      onClick={() => {
                        setPromoting(null);
                        setBrandEdit({
                          id: b.id,
                          name: b.name,
                          aliases: b.aliases.join(', '),
                          sells: b.sells.join(', '),
                          category: b.category,
                        });
                      }}
                    >
                      แก้ไข
                    </button>
                    <button className="btn danger small" onClick={() => removeBrand(b)}>
                      ลบ
                    </button>
                  </div>
                </div>
              ))}
            </div>
          </section>

          <section className="stack-lg">
            <h2>AI ตีความคำค้น (30 วัน)</h2>
            <p className="muted small">
              คำที่ลูกค้าพิมพ์แล้วระบบต้องถามโมเดลภาษา · ถ้าตีความถูก กด “+ แบรนด์” หรือ “+ กลุ่มคำ” แล้วตรวจก่อนบันทึก
              ครั้งต่อไประบบรู้เองโดยไม่ต้องถาม AI · ระบบไม่เพิ่มเองอัตโนมัติ
            </p>
            {data.interpretations.length === 0 ? (
              <p className="muted card">ยังไม่มีข้อมูล{data.typhoon ? '' : ' (ยังไม่ได้ตั้งโมเดลภาษา)'}</p>
            ) : (
              <div className="card flat" style={{ padding: 0, overflowX: 'auto' }}>
                <table>
                  <thead>
                    <tr>
                      <th>ลูกค้าพิมพ์</th>
                      <th>AI อ่านว่า</th>
                      <th style={{ textAlign: 'right' }}>ครั้ง</th>
                      <th style={{ textAlign: 'right' }}>กดดู / รับ</th>
                      <th />
                    </tr>
                  </thead>
                  <tbody>
                    {data.interpretations.map((x) => (
                      <tr key={x.query}>
                        <td>{x.query}</td>
                        <td className="small">
                          {x.result.keywords?.join(', ')}
                          {x.result.brands?.length ? <> · แบรนด์: {x.result.brands.join(', ')}</> : null}
                          {x.result.related?.length ? <span className="muted"> ~ {x.result.related.join(', ')}</span> : null}
                          {x.result.category ? <span className="muted"> · {categoryName(x.result.category)}</span> : null}
                          {x.result.exclude?.length ? <> · ไม่เอา: {x.result.exclude.join(', ')}</> : null}
                          {x.result.soft?.includes('cheap') ? <> · เน้นราคาประหยัด</> : null}
                          {x.result.intent === 'browse' ? <> · ขอคำแนะนำ</> : null}
                          {x.result.ambiguous?.map((a) => (
                            <span key={a.text}>
                              {' '}
                              · “{a.text}” กำกวม: {a.options.join(' / ')}
                            </span>
                          ))}
                        </td>
                        <td style={{ textAlign: 'right' }}>{num(x.times)}</td>
                        <td style={{ textAlign: 'right' }}>
                          {num(x.clicked)} / {num(x.claimed)}
                        </td>
                        <td style={{ textAlign: 'right', whiteSpace: 'nowrap' }}>
                          <button className="btn ghost small" onClick={() => brandFrom(x)}>
                            + แบรนด์
                          </button>
                          <button className="btn ghost small" onClick={() => groupFrom(x)}>
                            + กลุ่มคำ
                          </button>
                          <button className="btn ghost small" onClick={() => dismiss(x)}>
                            ไม่ใช้
                          </button>
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </section>

          <section className="stack-lg">
            <h2>ผลการค้นหา (30 วัน)</h2>
            <p className="muted small">ไม่เก็บว่าใครค้น: นับเป็นการค้นหา → เจอ → กดดู → รับสิทธิ์</p>
            <div className="card flat" style={{ padding: 0, overflowX: 'auto' }}>
              <table>
                <thead>
                  <tr>
                    <th style={{ textAlign: 'right' }}>ค้นหา</th>
                    <th style={{ textAlign: 'right' }}>เจอผลตรง</th>
                    <th style={{ textAlign: 'right' }}>กดดูผล</th>
                    <th style={{ textAlign: 'right' }}>รับสิทธิ์</th>
                  </tr>
                </thead>
                <tbody>
                  <tr>
                    <td style={{ textAlign: 'right' }}>{num(data.funnel.searches)}</td>
                    <td style={{ textAlign: 'right' }}>
                      {num(data.funnel.found)} ({pct(data.funnel.found, data.funnel.searches)})
                    </td>
                    <td style={{ textAlign: 'right' }}>
                      {num(data.funnel.clicked)} ({pct(data.funnel.clicked, data.funnel.searches)})
                    </td>
                    <td style={{ textAlign: 'right' }}>
                      {num(data.funnel.claimed)} ({pct(data.funnel.claimed, data.funnel.searches)})
                    </td>
                  </tr>
                </tbody>
              </table>
            </div>
          </section>

          <section className="stack-lg">
            <h2>ค้นไม่เจอ แล้วเปลี่ยนคำ (30 วัน)</h2>
            <p className="muted small">
              ลูกค้าพิมพ์คำแรกแล้วไม่เจอ จึงพิมพ์คำที่สองแทน: ถ้าหมายถึงสิ่งเดียวกัน กด “+ คำพ้อง” (ระบบไม่เพิ่มเองอัตโนมัติ)
            </p>
            {data.refines.length === 0 ? (
              <p className="muted card">ยังไม่มีข้อมูล</p>
            ) : (
              <div className="card flat" style={{ padding: 0, overflowX: 'auto' }}>
                <table>
                  <thead>
                    <tr>
                      <th>พิมพ์แล้วไม่เจอ</th>
                      <th>เปลี่ยนเป็น</th>
                      <th style={{ textAlign: 'right' }}>ครั้ง</th>
                      <th style={{ textAlign: 'right' }}>คำใหม่เจอ</th>
                      <th />
                    </tr>
                  </thead>
                  <tbody>
                    {data.refines.map((r) => (
                      <tr key={`${r.prev}\u0000${r.next}`}>
                        <td>{r.prev}</td>
                        <td>{r.next}</td>
                        <td style={{ textAlign: 'right' }}>{num(r.times)}</td>
                        <td style={{ textAlign: 'right' }}>{num(r.found)}</td>
                        <td style={{ textAlign: 'right' }}>
                          <button className="btn ghost small" onClick={() => addFrom(r.prev, r.next)}>
                            + คำพ้อง
                          </button>
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </section>

          <section className="stack-lg">
            <h2>ค้นแล้วไม่พบ (30 วัน)</h2>
            <p className="muted small">ลูกค้าอยากได้แต่หาไม่เจอ: เพิ่มคำพ้อง ใส่แท็กให้คูปอง หรือหาร้านแนวนี้มาเพิ่ม</p>
            {statTable(data.zero, true)}
          </section>

          <section className="stack-lg">
            <h2>คำค้นยอดนิยม (30 วัน)</h2>
            {statTable(data.top, false)}
          </section>

          <section className="stack-lg">
            <h2>ความเร็วและการใช้โมเดลภาษา</h2>
            <p className="muted small">
              เวลาเป็นมิลลิวินาที (p50 / p95) · โมเดลภาษาเรียกเฉพาะประโยคยาว คำที่เคยถามแล้วใช้คำตอบเดิม 7 วัน · ล้มเหลว / เกินโควตา
              แล้วค้นแบบปกติแทน · ตั้งหลายโมเดลได้ ตัวแรกล่มหรือช้า ตัวถัดไปตอบแทน (ใช้ตัวสำรอง)
            </p>
            <div className="card flat" style={{ padding: 0, overflowX: 'auto' }}>
              <table>
                <thead>
                  <tr>
                    <th>วัน</th>
                    <th style={{ textAlign: 'right' }}>ค้นหา</th>
                    <th style={{ textAlign: 'right' }}>เวลาค้น</th>
                    <th style={{ textAlign: 'right' }}>เรียกโมเดล</th>
                    <th style={{ textAlign: 'right' }}>ใช้คำตอบเดิม</th>
                    <th style={{ textAlign: 'right' }}>ล้มเหลว / เกินโควตา</th>
                    <th style={{ textAlign: 'right' }}>ใช้ตัวสำรอง</th>
                    <th style={{ textAlign: 'right' }}>tokens</th>
                    <th style={{ textAlign: 'right' }}>เวลาโมเดล</th>
                  </tr>
                </thead>
                <tbody>{data.health.map((h, i) => healthRow(h, i === 0 ? 'วันนี้' : 'เมื่อวาน'))}</tbody>
              </table>
            </div>
          </section>
        </>
      )}
    </main>
  );
}
