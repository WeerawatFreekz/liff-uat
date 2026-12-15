// Roles: a role is a named set of permissions. The Super Admin decides what
// each role may do; every account has one role. Super Admin itself has every
// permission and cannot be changed.
import { useCallback, useEffect, useState } from 'react';
import { api, type Me, type PermDef, type RoleView } from './api';
import { Confirm } from './Users';

type Editing = { id: string | null; name: string; description: string; permissions: string[] };

function groups(defs: PermDef[]) {
  const out: { group: string; defs: PermDef[] }[] = [];
  for (const d of defs) {
    const g = out.find((x) => x.group === d.group);
    if (g) g.defs.push(d);
    else out.push({ group: d.group, defs: [d] });
  }
  return out;
}

function Editor({
  edit,
  defs,
  set,
  save,
  cancel,
}: {
  edit: Editing;
  defs: PermDef[];
  set: (e: Editing) => void;
  save: (code: string) => Promise<void>;
  cancel: () => void;
}) {
  const [confirming, setConfirming] = useState(false);
  const toggle = (k: string) =>
    set({ ...edit, permissions: edit.permissions.includes(k) ? edit.permissions.filter((p) => p !== k) : [...edit.permissions, k] });
  return (
    <section className="card form">
      <h2>{edit.id ? `แก้ Role ${edit.name}` : 'Role ใหม่'}</h2>
      <div className="grid2">
        <label className="field">
          ชื่อ Role
          <input value={edit.name} maxLength={60} onChange={(e) => set({ ...edit, name: e.target.value })} disabled={confirming} />
        </label>
        <label className="field">
          ใช้กับใคร (ไม่บังคับ)
          <input
            value={edit.description}
            maxLength={300}
            placeholder="เช่น ทีม Support ตอบลูกค้า"
            onChange={(e) => set({ ...edit, description: e.target.value })}
            disabled={confirming}
          />
        </label>
      </div>
      {groups(defs).map((g) => (
        <fieldset key={g.group} className="codes" disabled={confirming}>
          <legend>{g.group}</legend>
          {g.defs.map((d) => (
            <label key={d.key} className="check-line">
              <input
                type="checkbox"
                checked={!d.superOnly && edit.permissions.includes(d.key)}
                disabled={d.superOnly}
                onChange={() => toggle(d.key)}
              />
              <span>
                {d.label}
                {d.superOnly && <span className="muted small"> (เฉพาะ Super Admin)</span>}
                {d.note && <span className="muted small"> · {d.note}</span>}
              </span>
            </label>
          ))}
        </fieldset>
      ))}
      {confirming ? (
        <Confirm
          title="บันทึก Role"
          text={`ให้ ${edit.permissions.length} สิทธิ์ บัญชีที่ใช้ Role นี้ได้สิทธิ์ใหม่ทันที`}
          cancel={() => setConfirming(false)}
          run={save}
        />
      ) : (
        <div className="row">
          <button className="btn" disabled={!edit.name.trim()} onClick={() => setConfirming(true)}>
            บันทึก
          </button>
          <button className="btn ghost" onClick={cancel}>
            ยกเลิก
          </button>
        </div>
      )}
    </section>
  );
}

export function Roles({ me, notify, onAuthError }: { me: Me; notify: (m: string) => void; onAuthError: (e: unknown) => boolean }) {
  const [roles, setRoles] = useState<RoleView[] | null>(null);
  const [defs, setDefs] = useState<PermDef[]>([]);
  const [err, setErr] = useState('');
  const [edit, setEdit] = useState<Editing | null>(null);
  const [deleting, setDeleting] = useState<string | null>(null);

  const load = useCallback(
    () =>
      api.roles().then(
        (r) => {
          setRoles(r.roles);
          setDefs(r.permissions);
          setErr('');
        },
        (e) => {
          if (!onAuthError(e)) setErr((e as Error).message);
        },
      ),
    [onAuthError],
  );
  useEffect(() => {
    load();
  }, [load]);

  const label = (k: string) => defs.find((d) => d.key === k)?.label ?? k;

  return (
    <main className="page narrow">
      <div className="head">
        <div>
          <h1>Role และสิทธิ์</h1>
          <p className="muted small">
            Role คือชุดสิทธิ์ แต่ละบัญชีมี 1 Role (เลือกที่หน้าผู้ใช้งาน) ไม่ได้ให้สิทธิ์ไหนไว้ ก็ทำสิ่งนั้นไม่ได้ และทุกครั้งที่ถูกปฏิเสธจะลง Activity log
          </p>
        </div>
        {!edit && roles && (
          <button className="btn" onClick={() => setEdit({ id: null, name: '', description: '', permissions: [] })}>
            เพิ่ม Role
          </button>
        )}
      </div>
      {err && <p className="err">{err}</p>}
      {edit && (
        <Editor
          edit={edit}
          defs={defs}
          set={setEdit}
          cancel={() => setEdit(null)}
          save={async (code) => {
            const body = { name: edit.name.trim(), description: edit.description.trim(), permissions: edit.permissions, code };
            if (edit.id) await api.updateRole(edit.id, body);
            else await api.createRole(body);
            setEdit(null);
            notify('บันทึก Role แล้ว');
            load();
          }}
        />
      )}
      {roles === null && !err && <p className="muted">กำลังโหลด…</p>}
      {roles && !edit && (
        <div className="list">
          {roles.map((r) => (
            <section className="card form" key={r.id}>
              <div>
                <div className="row">
                  <span className="title">{r.name}</span>
                  {r.builtin && <span className="pill draft">ตั้งต้น</span>}
                  {me.role === r.id && <span className="pill open">Role ของคุณ</span>}
                </div>
                <p className="muted small">
                  {r.description || 'ไม่มีคำอธิบาย'} · {r.users} บัญชี
                </p>
              </div>
              <ul className="small">
                {r.locked ? (
                  <li>ทุกสิทธิ์ รวมถึงสิทธิ์ที่จะเพิ่มในอนาคต</li>
                ) : r.permissions.length === 0 ? (
                  <li className="muted">ยังไม่มีสิทธิ์</li>
                ) : (
                  r.permissions.map((p) => <li key={p}>{label(p)}</li>)
                )}
              </ul>
              {deleting === r.id ? (
                <Confirm
                  title="ลบ Role"
                  text={`ลบ ${r.name}`}
                  danger
                  cancel={() => setDeleting(null)}
                  run={async (code) => {
                    await api.deleteRole(r.id, code);
                    setDeleting(null);
                    notify('ลบ Role แล้ว');
                    load();
                  }}
                />
              ) : (
                !r.locked && (
                  <div className="row">
                    <button
                      className="btn ghost small"
                      onClick={() => setEdit({ id: r.id, name: r.name, description: r.description, permissions: r.permissions })}
                    >
                      แก้สิทธิ์
                    </button>
                    {!r.builtin && (
                      <button
                        className="btn danger small"
                        disabled={r.users > 0}
                        title={r.users > 0 ? 'ย้ายบัญชีไป Role อื่นก่อน' : undefined}
                        onClick={() => setDeleting(r.id)}
                      >
                        ลบ
                      </button>
                    )}
                  </div>
                )
              )}
            </section>
          ))}
        </div>
      )}
    </main>
  );
}
