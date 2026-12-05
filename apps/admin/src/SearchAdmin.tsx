// Search in LIFF: synonym groups (words that mean the same), and what
// customers searched in the last 30 days, above all what found nothing.
import { useCallback, useEffect, useState } from 'react';
import { api, type SearchAdminData, type SearchHealth, type SearchStat, type SynonymGroup, type SynonymKind } from './api';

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
  back,
  notify,
  onAuthError,
}: {
  back: () => void;
  notify: (msg: string) => void;
  onAuthError: (e: unknown) => boolean;
}) {
  const [data, setData] = useState<SearchAdminData | null>(null);
  const [err, setErr] = useState('');
  const [editing, setEditing] = useState<{ id: string | null; text: string; kind: SynonymKind } | null>(null);
  const [busy, setBusy] = useState(false);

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
      notify('บันทึกกลุ่มคำแล้ว');
      setEditing(null);
      load();
    } catch (e) {
      fail(e);
    } finally {
      setBusy(false);
    }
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
            ค้นจากชื่อแคมเปญ ร้าน แท็ก และรายละเอียด · พิมพ์ผิดเล็กน้อยก็เจอ · พิมพ์ลืมเปลี่ยนภาษาก็เจอ
            {data && (
              <>
                {' · '}ค้นตามความหมาย: {data.meaning ? 'เปิด' : 'ปิด'} · โมเดลภาษาอ่านประโยคยาว:{' '}
                {data.typhoon ? `เปิด (${data.llm})` : 'ปิด'}
              </>
            )}
          </p>
        </div>
        <button className="btn ghost" onClick={back}>
          ‹ กลับ
        </button>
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
                <div key={g.id} className="item">
                  <div className="grow">
                    {g.words.join(' · ')}
                    {g.kind === 'related' && <span className="muted small"> · เกี่ยวข้อง</span>}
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
            <p className="muted small">ลูกค้าอยากได้แต่หาไม่เจอ: เพิ่มคำพ้อง ใส่แท็กให้แคมเปญ หรือหาร้านแนวนี้มาเพิ่ม</p>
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
              แล้วค้นแบบปกติแทน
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
