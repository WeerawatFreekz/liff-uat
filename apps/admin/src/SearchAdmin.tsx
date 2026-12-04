// Search in LIFF: synonym groups (words that mean the same), and what
// customers searched in the last 30 days, above all what found nothing.
import { useCallback, useEffect, useState } from 'react';
import { api, type SearchAdminData, type SearchStat, type SynonymGroup } from './api';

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
  const [editing, setEditing] = useState<{ id: string | null; text: string } | null>(null);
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
      await api.saveSynonyms(editing.id, splitWords(editing.text));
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
  const addFrom = (q: string) => setEditing({ id: null, text: `${q}, ` });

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
                {' · '}ค้นตามความหมาย: {data.meaning ? 'เปิด' : 'ปิด'} · Typhoon อ่านประโยคยาว: {data.typhoon ? 'เปิด' : 'ปิด'}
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
                <h2>คำที่ความหมายเหมือนกัน</h2>
                <p className="muted small">ค้นคำไหนในกลุ่ม ก็เจอแคมเปญที่มีคำอื่นในกลุ่มด้วย เช่น นวด = สปา = massage</p>
              </div>
              <button className="btn" onClick={() => setEditing({ id: null, text: '' })}>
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
                  <div className="grow">{g.words.join(' · ')}</div>
                  <div className="actions">
                    <button className="btn ghost small" onClick={() => setEditing({ id: g.id, text: g.words.join(', ') })}>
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
            <h2>ค้นแล้วไม่พบ (30 วัน)</h2>
            <p className="muted small">ลูกค้าอยากได้แต่หาไม่เจอ: เพิ่มคำพ้อง ใส่แท็กให้แคมเปญ หรือหาร้านแนวนี้มาเพิ่ม</p>
            {statTable(data.zero, true)}
          </section>

          <section className="stack-lg">
            <h2>คำค้นยอดนิยม (30 วัน)</h2>
            {statTable(data.top, false)}
          </section>
        </>
      )}
    </main>
  );
}
