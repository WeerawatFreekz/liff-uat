// The Shops page: every shop in one short list, and one shop's page in tabs
// (overview, branches, team, history). Places shared by all shops have their
// own page (PlacesPage). Addresses: #/shops, #/shops/<id>, #/shops/<id>/<tab>.
import { useCallback, useEffect, useMemo, useState } from 'react';
import { api, type I18n, type Usage, type Workspace } from './api';
import { PlacesCard, ShopBranches, useBranches, type BranchStore } from './Branches';
import { ActAs, BranchHelp, BranchState, ShopHistory, useShopHelp, type HelpStore } from './ShopHelp';
import { ShopTeam } from './ShopTeam';
import { ShopFront } from './ShopFront';
import { LangFields } from './Translations';
import { usedHow } from './redeemHow';

type Tab = 'overview' | 'page' | 'branches' | 'team' | 'history';
const TABS: [Tab, string][] = [
  ['overview', 'ภาพรวม'],
  ['page', 'หน้าร้านและลิงก์'],
  ['branches', 'สาขา'],
  ['team', 'ทีมร้าน'],
  ['history', 'ประวัติ'],
];

type Route = { id: string; tab: Tab };
function readRoute(): Route {
  const [, , id = '', tab = ''] = location.hash.split('/');
  return { id, tab: TABS.some(([t]) => t === tab) ? (tab as Tab) : 'overview' };
}
const pathOf = ({ id, tab }: Route) => (id ? `#/shops/${id}${tab === 'overview' ? '' : `/${tab}`}` : '#/shops');

const num = (n: number) => n.toLocaleString('th-TH');

interface Page {
  notify: (m: string) => void;
  onAuthError: (e: unknown) => boolean;
}

export function Shops({
  manage,
  edit,
  actAs,
  toPlaces,
  notify,
  onAuthError,
}: {
  manage: boolean; // may change shop teams
  edit: boolean; // may change branch codes and close branches
  actAs: boolean; // may act as the shop in its back office
  toPlaces: () => void;
} & Page) {
  const [items, setItems] = useState<Workspace[] | null>(null);
  const store = useBranches(onAuthError);
  const [err, setErr] = useState('');
  const [route, setRoute] = useState(readRoute);

  useEffect(() => {
    api
      .workspaces()
      .then(setItems)
      .catch((e) => {
        if (!onAuthError(e)) setErr((e as Error).message);
      });
  }, [onAuthError]);
  useEffect(() => {
    const onPop = () => setRoute(readRoute());
    window.addEventListener('popstate', onPop);
    return () => window.removeEventListener('popstate', onPop);
  }, []);

  const goTo = useCallback((r: Route) => {
    const path = pathOf(r);
    if (location.hash !== path) history.pushState(null, '', path);
    setRoute(r);
    window.scrollTo(0, 0);
  }, []);

  const shop = items?.find((w) => w.id === route.id);
  useEffect(() => {
    if (!shop) document.title = 'ร้านค้า / สาขา | Admin Console'; // a shop's page names itself
  }, [shop]);
  if (shop)
    return (
      <ShopPage
        key={shop.id}
        shop={shop}
        store={store}
        tab={route.tab}
        setTab={(tab) => goTo({ id: shop.id, tab })}
        back={() => goTo({ id: '', tab: 'overview' })}
        manage={manage}
        edit={edit}
        actAs={actAs}
        onSaved={(next) => {
          setItems((xs) => xs?.map((x) => (x.id === next.id ? next : x)) ?? null);
          notify(`บันทึก ${next.name} แล้ว`);
        }}
        notify={notify}
        onAuthError={onAuthError}
      />
    );

  return (
    <main className="page narrow">
      <div className="head">
        <div>
          <h1>ร้านค้า / สาขา</h1>
          <p className="muted small">เลือกร้านเพื่อดูรหัส สาขา ทีมร้าน และประวัติ</p>
        </div>
        <button className="btn ghost small" onClick={toPlaces}>
          สถานที่ / ห้าง
        </button>
      </div>
      {err && <p className="err">{err}</p>}
      {route.id && items && !shop && <p className="err">ไม่พบร้านนี้ เลือกจากรายการด้านล่าง</p>}
      {items === null && !err && <p className="muted">กำลังโหลด…</p>}
      {items && <ShopList items={items} store={store} open={(id) => goTo({ id, tab: 'overview' })} />}
    </main>
  );
}

type Filter = 'all' | 'nocode';

function ShopList({ items, store, open }: { items: Workspace[]; store: BranchStore; open: (id: string) => void }) {
  const [q, setQ] = useState('');
  const [filter, setFilter] = useState<Filter>('all');
  const branches = useMemo(() => {
    const m = new Map<string, number>();
    for (const b of store.data?.branches ?? []) m.set(b.workspaceId, (m.get(b.workspaceId) ?? 0) + 1);
    return m;
  }, [store.data]);
  // Without a shop code and without branches, customers cannot use its coupons.
  const noCode = (w: Workspace) => !w.redeemCode && !branches.get(w.id);
  const missing = store.data ? items.filter(noCode).length : 0;
  const words = q.trim().toLowerCase();
  const shown = items.filter(
    (w) => (filter === 'all' || noCode(w)) && (!words || w.name.toLowerCase().includes(words) || w.slug.toLowerCase().includes(words)),
  );

  return (
    <section className="card">
      <div className="row shop-tools">
        <input
          className="grow"
          type="search"
          value={q}
          onChange={(e) => setQ(e.target.value)}
          placeholder="ค้นหาชื่อร้าน"
          aria-label="ค้นหาร้าน"
        />
        <div className="seg" role="group" aria-label="กรองร้าน">
          <button type="button" aria-pressed={filter === 'all'} onClick={() => setFilter('all')}>
            ทั้งหมด {num(items.length)}
          </button>
          <button type="button" aria-pressed={filter === 'nocode'} onClick={() => setFilter('nocode')}>
            ยังไม่ตั้งรหัส {num(missing)}
          </button>
        </div>
      </div>
      {shown.length === 0 ? (
        <p className="muted small">{words ? `ไม่พบร้านที่ชื่อมี "${q.trim()}"` : 'ทุกร้านตั้งรหัสแล้ว'}</p>
      ) : (
        <ul className="lines shop-list">
          {shown.map((w) => {
            const n = branches.get(w.id) ?? 0;
            return (
              <li key={w.id}>
                <a
                  href={`#/shops/${w.id}`}
                  onClick={(e) => {
                    if (e.ctrlKey || e.metaKey || e.shiftKey) return;
                    e.preventDefault();
                    open(w.id);
                  }}
                >
                  <span className="grow">
                    <strong>{w.name}</strong>
                    <span className="muted small"> · {store.data ? (n ? `${num(n)} สาขา` : 'ไม่มีสาขา') : w.slug}</span>
                  </span>
                  {store.data && noCode(w) && <span className="pill draft">ยังไม่ตั้งรหัส</span>}
                  <span aria-hidden="true" className="chev">
                    ›
                  </span>
                </a>
              </li>
            );
          })}
        </ul>
      )}
    </section>
  );
}

function ShopPage({
  shop,
  store,
  tab,
  setTab,
  back,
  manage,
  edit,
  actAs,
  onSaved,
  notify,
  onAuthError,
}: {
  shop: Workspace;
  store: BranchStore;
  tab: Tab;
  setTab: (t: Tab) => void;
  back: () => void;
  manage: boolean;
  edit: boolean;
  actAs: boolean;
  onSaved: (w: Workspace) => void;
} & Page) {
  const help = useShopHelp(shop.id, onAuthError);
  const page = { notify, onAuthError };
  const count = store.data?.branches.filter((b) => b.workspaceId === shop.id).length ?? 0;
  const closed = help.data?.branches.filter((b) => b.paused).length ?? 0;

  useEffect(() => {
    document.title = `${shop.name} | Admin Console`;
  }, [shop.name]);

  return (
    <main className="page narrow">
      <a
        className="backlink small"
        href="#/shops"
        onClick={(e) => {
          e.preventDefault();
          back();
        }}
      >
        ‹ ร้านค้าทั้งหมด
      </a>
      <div className="head">
        <div>
          <h1>{shop.name}</h1>
          <p className="muted small">{shop.slug}</p>
        </div>
      </div>
      {actAs && <ActAs shop={shop} help={help} {...page} />}
      <div className="tt-tabs shop-tabs" role="tablist" aria-label={`ข้อมูลของ ${shop.name}`}>
        {TABS.map(([t, label]) => (
          <button
            key={t}
            type="button"
            role="tab"
            id={`tab-${t}`}
            aria-selected={tab === t}
            aria-controls="shop-panel"
            onClick={() => setTab(t)}
          >
            {label}
            {t === 'branches' && count > 0 && ` (${num(count)})`}
            {t === 'branches' && closed > 0 && <span className="tab-flag">ปิด {num(closed)}</span>}
          </button>
        ))}
      </div>
      <section className="card form" role="tabpanel" id="shop-panel" aria-labelledby={`tab-${tab}`}>
        {tab === 'overview' && (
          <>
            <ShopBasics shop={shop} hasBranches={count > 0} onSaved={onSaved} onAuthError={onAuthError} />
            <ShopUse shop={shop} closed={closed} toBranches={() => setTab('branches')} onAuthError={onAuthError} />
          </>
        )}
        {tab === 'page' && <ShopFront shop={shop} edit={edit} {...page} />}
        {tab === 'branches' && (
          <ShopBranches
            shop={shop}
            store={store}
            tag={(b) => <BranchState id={b.id} help={help} />}
            extra={
              edit
                ? (b) => <BranchHelp shop={shop} help={help} id={b.id} name={b.name} onCodeChanged={() => void store.reload()} {...page} />
                : undefined
            }
            {...page}
          />
        )}
        {tab === 'team' && <ShopTeam shop={shop} manage={manage} {...page} />}
        {tab === 'history' && <ShopHistory help={help as HelpStore} />}
      </section>
    </main>
  );
}

/** The shop's own code (for coupons not tied to a branch) and its name in other languages. */
function ShopBasics({
  shop,
  hasBranches,
  onSaved,
  onAuthError,
}: {
  shop: Workspace;
  hasBranches: boolean;
  onSaved: (w: Workspace) => void;
  onAuthError: (e: unknown) => boolean;
}) {
  const [code, setCode] = useState(shop.redeemCode);
  const [err, setErr] = useState('');
  const [busy, setBusy] = useState(false);
  const dirty = code !== shop.redeemCode;
  const [i18n, setI18n] = useState(shop.i18n);
  const renamed = JSON.stringify(i18n) !== JSON.stringify(shop.i18n);

  function saveCode() {
    if (code.length < 4 || code.length > 32 || /\s/.test(code)) return setErr('รหัสต้องยาว 4–32 ตัว และไม่มีช่องว่าง');
    save({ redeemCode: code });
  }
  async function save(body: { redeemCode?: string; i18n?: I18n }) {
    setErr('');
    setBusy(true);
    try {
      const next = await api.updateWorkspace(shop.id, body);
      if (body.i18n) setI18n(next.i18n); // without what was empty
      onSaved(next);
    } catch (e) {
      if (!onAuthError(e)) setErr((e as Error).message);
    } finally {
      setBusy(false);
    }
  }

  return (
    <>
      <div className="row" style={{ justifyContent: 'space-between' }}>
        <h3>รหัสร้าน</h3>
        {!shop.redeemCode && !hasBranches && <span className="pill draft">ยังไม่ตั้งรหัส ลูกค้าใช้สิทธิ์ไม่ได้</span>}
      </div>
      <p className="muted small">
        พนักงานกรอกรหัสบนมือถือลูกค้าเพื่อใช้สิทธิ์ รหัสร้านใช้กับคูปองที่ไม่ผูกกับสาขา ส่วนรหัสของแต่ละสาขาอยู่ในแท็บสาขา ตัวพิมพ์เล็ก-ใหญ่ถือว่าต่างกัน
      </p>
      <form
        className="row"
        onSubmit={(e) => {
          e.preventDefault();
          saveCode();
        }}
      >
        <input
          className="grow"
          aria-label={`รหัสร้านของ ${shop.name}`}
          value={code}
          onChange={(e) => setCode(e.target.value)}
          autoComplete="off"
          spellCheck={false}
          maxLength={32}
          placeholder="เช่น Siam2026"
          style={{ width: 'auto' }}
        />
        <button className="btn" disabled={busy || !dirty}>
          {busy ? 'กำลังบันทึก…' : 'บันทึกรหัสร้าน'}
        </button>
      </form>
      <LangFields i18n={i18n} setI18n={setI18n} title={{ label: 'ชื่อร้าน', hint: 'ชื่อภาษาไทยตั้งตอนสร้างร้าน', value: shop.name }} />
      {renamed && (
        <div className="row" style={{ justifyContent: 'flex-end' }}>
          <button type="button" className="btn small" disabled={busy} onClick={() => save({ i18n })}>
            บันทึกชื่อร้านภาษาอื่น
          </button>
        </div>
      )}
      {err && <p className="err">{err}</p>}
    </>
  );
}

/** Coupons used at this shop in the last 30 days, and checks worth a look. */
function ShopUse({
  shop,
  closed,
  toBranches,
  onAuthError,
}: {
  shop: Workspace;
  closed: number;
  toBranches: () => void;
  onAuthError: (e: unknown) => boolean;
}) {
  const [usage, setUsage] = useState<Usage | null>(null);
  const [err, setErr] = useState('');
  useEffect(() => {
    api.usage(30).then(setUsage, (e) => {
      if (!onAuthError(e)) setErr((e as Error).message);
    });
  }, [onAuthError]);

  const rows = usage?.branches.filter((r) => r.workspaceId === shop.id) ?? [];
  const checks = usage?.checks.filter((c) => c.workspaceId === shop.id) ?? [];
  const sum = (f: (r: (typeof rows)[number]) => number) => rows.reduce((n, r) => n + f(r), 0);
  const methods = new Map<string, number>();
  for (const r of rows) for (const [m, n] of Object.entries(r.methods)) methods.set(m, (methods.get(m) ?? 0) + n);

  return (
    <>
      <h3>30 วันล่าสุด</h3>
      {err && <p className="err">{err}</p>}
      {!usage && !err && <p className="muted small">กำลังโหลด…</p>}
      {usage && (
        <>
          <div className="mini-stats">
            <div>
              <span className="muted small">ใช้สิทธิ์</span>
              <strong>{num(sum((r) => r.used))}</strong>
            </div>
            <div>
              <span className="muted small">ยกเลิก</span>
              <strong>{num(sum((r) => r.undone))}</strong>
            </div>
            <div>
              <span className="muted small">หมดเวลา</span>
              <strong>{num(sum((r) => r.timedOut))}</strong>
            </div>
          </div>
          {methods.size > 0 && (
            <p className="muted small">
              ยืนยันด้วย{' '}
              {[...methods]
                .sort((a, b) => b[1] - a[1])
                .map(([m, n]) => `${usedHow(m)} ${num(n)}`)
                .join(' · ')}
            </p>
          )}
          {closed > 0 && (
            <p className="warn-box small">
              ปิดชั่วคราว {num(closed)} สาขา{' '}
              <button type="button" className="linkish" onClick={toBranches}>
                ดูในแท็บสาขา
              </button>
            </p>
          )}
          {checks.length > 0 && (
            <div className="warn-box small">
              <strong>ควรดู {num(checks.length)} เรื่อง</strong>
              <ul>
                {checks.map((c) => (
                  <li key={`${c.branchId}|${c.kind}`}>
                    {c.title}
                    {c.branch && ` · ${c.branch}`}
                  </li>
                ))}
              </ul>
              <a href="#/usage">ปิดเรื่องที่หน้าตรวจการใช้</a>
            </div>
          )}
        </>
      )}
    </>
  );
}

/** Malls, areas and lone shops, shared by every shop's branches. */
export function PlacesPage({ notify, onAuthError }: Page) {
  const store = useBranches(onAuthError);
  return (
    <main className="page narrow">
      <PlacesCard store={store} notify={notify} onAuthError={onAuthError} />
    </main>
  );
}
