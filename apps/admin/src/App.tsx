import { Fragment, useCallback, useEffect, useMemo, useState } from 'react';
import {
  api,
  ApiError,
  auth,
  campaignLink,
  can,
  setUnauthorizedHandler,
  type Campaign,
  type Claim,
  type ClaimMode,
  type ClaimsPause,
  type I18n,
  type Me,
  type RedeemEvent,
  type UseMode,
  type ConfirmBy,
  type Workspace,
  categories,
} from './api';
import { eventBy, usedHow } from './redeemHow';
import { Login, Setup } from './Auth';
import { firstAllowed, SECTION_PERM, sectionFromHash, Shell, type Section } from './Shell';
import { ShopTeam } from './ShopTeam';
import { ShopHelpCard } from './ShopHelp';
import { UsagePage } from './Usage';
import { Roles } from './Roles';
import { Customers } from './Customers';
import { Reports } from './Reports';
import { LoginSettings } from './LoginSettings';
import { Overview } from './Overview';
import { SearchAdmin } from './SearchAdmin';
import { HomeAdmin } from './Home';
import { JoinDesk } from './JoinDesk';
import { Seo } from './Seo';
import { Screens } from './Screens';
import { AppTexts } from './AppTexts';
import { System } from './System';
import { Account, Users } from './Users';
import { exportCoupons, ImportCoupons } from './Import';
import { CampaignFilters, categoryName, fits, isFiltered, noFilters, type Filters } from './CampaignFilters';
import { ShopCoupons } from './ShopCoupons';
import { Campaigns, copyLink } from './CouponGroups';
import { ProvincesField } from './Places';
import {
  BranchesField,
  initialPick,
  pickBody,
  picked,
  pickTotal,
  PlacesCard,
  ShopBranches,
  useBranches,
  validatePick,
  type BranchStore,
} from './Branches';
import { ImageField } from './ImageField';
import { LangFields, LangSwitch, TextTabs, type Lang } from './Translations';
import { CodeFields, codeBody, downloadPool, initialCodeState, validateCodes } from './Codes';
import { UseFields, validateUse } from './UseFields';
import { noImage, noImageOnError } from './noImage';
import { NEW_SHOP as NEW_WS, ShopPicker } from './ShopPicker';
import { Checklist, CouponPreview, fmtLocal, FormSection, howLong, SaveBar, type Check } from './FormParts';
import { BoostPanel, BoostPill } from './Boost';

type View =
  | { name: Section; tab?: 'all' } // tab: of the shops' coupons
  | { name: 'form'; campaign?: Campaign; series?: string } // series: a new coupon for this group
  | { name: 'import' }
  | { name: 'claims'; campaign: Campaign; from?: 'groups' }; // from: where back leads, else the coupon list

const fmt = (iso: string) =>
  new Intl.DateTimeFormat('th-TH', { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(iso));
const num = (n: number) => n.toLocaleString('th-TH');

// Time to use a coupon after claiming, kept in minutes.
const USE_UNITS: [number, string][] = [
  [1, 'นาที'],
  [60, 'ชั่วโมง'],
  [1440, 'วัน'],
];
const splitMinutes = (m: number): [number, number] => {
  const unit = m % 1440 === 0 ? 1440 : m % 60 === 0 ? 60 : 1;
  return [m / unit, unit];
};
const withinText = (m: number) => {
  const [n, unit] = splitMinutes(m);
  return `${num(n)} ${USE_UNITS.find(([u]) => u === unit)![1]}`;
};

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

/** A page under the campaign list, not in the menu itself. */
const inCampaigns = (v: View): v is Exclude<View, { name: Section }> => v.name === 'form' || v.name === 'claims' || v.name === 'import';

const setupToken = () => location.hash.match(/^#\/setup\/([\w-]+)$/)?.[1] ?? '';

export function App() {
  const [me, setMe] = useState<Me | null | undefined>(undefined); // undefined = still checking
  const [setup, setSetup] = useState(setupToken);
  const [view, setView] = useState<View>(() => ({ name: sectionFromHash() }));
  const [visit, setVisit] = useState(0);
  const [filters, setFilters] = useState(noFilters); // kept here, so coming back from a campaign finds the same list
  const [expanded, setExpanded] = useState<string[]>([]); // campaigns showing their coupons, kept for the same reason
  const [toast, setToast] = useState('');
  const [pause, setPause] = useState<ClaimsPause | null>(null);
  const [waiting, setWaiting] = useState(0); // shops asking to join
  const countWaiting = useCallback(() => void api.applicationsWaiting().then((r) => setWaiting(r.waiting), () => undefined), []);

  const notify = useCallback((msg: string) => {
    setToast(msg);
    window.setTimeout(() => setToast(''), 2500);
  }, []);

  const go = useCallback((v: View) => {
    const path = inCampaigns(v) ? `#/campaigns/${v.name}` : `#/${v.name}`;
    if (location.hash !== path) history.pushState(null, '', path);
    setView(v);
    setVisit((n) => n + 1);
    window.scrollTo(0, 0);
  }, []);
  // Back, forward, or an address typed in. A form or a claims list needs its
  // campaign, which the address does not carry: those go to the campaign list.
  useEffect(() => {
    const onPop = () => {
      setView({ name: sectionFromHash() });
      setVisit((n) => n + 1);
    };
    window.addEventListener('popstate', onPop);
    return () => window.removeEventListener('popstate', onPop);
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

  // Pages follow the account's permissions; the API checks them again.
  const allowed = useCallback((s: Section) => !!me && (!SECTION_PERM[s] || can(me, SECTION_PERM[s])), [me]);
  const viewAllowed = (v: View) =>
    v.name === 'form' || v.name === 'import' ? !!me && can(me, 'campaigns.edit') : v.name === 'claims' ? !!me && can(me, 'claims.view') : allowed(v.name);
  const blocked = !!me && !viewAllowed(view);
  useEffect(() => {
    if (blocked) {
      history.replaceState(null, '', `#/${firstAllowed(allowed)}`);
      setView({ name: firstAllowed(allowed) });
    }
  }, [blocked, allowed]);

  // Every page says so while claims are stopped, or it might be forgotten.
  const signedIn = !!me;
  useEffect(() => {
    if (!signedIn) return;
    const load = () => api.claimsPause().then(setPause, () => undefined);
    load();
    countWaiting();
    const t = window.setInterval(() => {
      if (document.hidden) return;
      load();
      countWaiting();
    }, 30_000);
    return () => window.clearInterval(t);
  }, [signedIn, visit, countWaiting]);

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

  const page = { notify, onAuthError };
  const list = () => go({ name: 'campaigns' });
  const open = (name: Section) => {
    setFilters(noFilters);
    go({ name });
  };
  return (
    <Shell
      section={inCampaigns(view) ? ((view.name === 'claims' && view.from) || 'campaigns') : view.name}
      go={open}
      email={me.email}
      allowed={allowed}
      waiting={waiting}
      logout={async () => {
        await auth.logout().catch(() => undefined);
        setMe(null);
        history.replaceState(null, '', location.pathname); // the next sign-in starts at the overview
        setView({ name: 'overview' });
      }}
    >
      {me.recoveryCodesLeft !== undefined && me.recoveryCodesLeft <= 3 && !me.viaToken && view.name !== 'account' && (
        <div className="page" style={{ paddingBottom: 0 }}>
          <p className="notice">
            เหลือ recovery code {me.recoveryCodesLeft} ชุด{' '}
            <button className="btn link small" onClick={() => open('account')}>
              ออกชุดใหม่
            </button>
          </p>
        </div>
      )}
      {pause?.paused && view.name !== 'system' && (
        <div className="page" style={{ paddingBottom: 0 }}>
          <p className="notice" role="status">
            หยุดรับคูปองชั่วคราวอยู่ทุกร้าน{' '}
            <button className="btn link small" onClick={() => open('system')}>
              ดูสถานะระบบ
            </button>
          </p>
        </div>
      )}
      {/* visit: choosing a page in the menu opens it afresh, also from one of its own sub-pages */}
      {/* A page this account may not open is never mounted, so it asks the API for nothing. */}
      {blocked && <p className="page muted">บัญชีนี้ไม่มีสิทธิ์เปิดหน้านี้</p>}
      <Fragment key={visit}>
        {!blocked && (
          <>
        {view.name === 'overview' && (
          <Overview
            create={() => go({ name: 'form' })}
            edit={(campaign) => go({ name: 'form', campaign })}
            claims={(campaign) => go({ name: 'claims', campaign })}
            toCampaigns={() => open('campaigns')}
            toShops={() => go({ name: 'shops' })}
            toWanted={() => go({ name: 'coupons', tab: 'all' })}
            onAuthError={onAuthError}
          />
        )}
        {view.name === 'groups' && (
          <Campaigns
            open={(series) => {
              setFilters({ ...noFilters, series });
              list();
            }}
            add={(series) => go({ name: 'form', series })}
            claims={(campaign) => go({ name: 'claims', campaign, from: 'groups' })}
            expanded={expanded}
            setExpanded={setExpanded}
            notify={notify}
            onAuthError={onAuthError}
          />
        )}
        {view.name === 'campaigns' && <CampaignList go={go} filters={filters} setFilters={setFilters} {...page} />}
        {view.name === 'form' && (
          <CampaignForm
            campaign={view.campaign}
            inSeries={view.series}
            notify={notify}
            onDone={(msg) => {
              notify(msg);
              if (!view.campaign) setFilters(noFilters); // or the new one might be hidden
              list();
            }}
            onCancel={list}
            onAuthError={onAuthError}
          />
        )}
        {view.name === 'import' && (
          <ImportCoupons
            back={list}
            toDrafts={() => {
              setFilters({ ...noFilters, phase: 'draft' });
              list();
            }}
            {...page}
          />
        )}
        {view.name === 'claims' && <Claims campaign={view.campaign} back={view.from ? () => go({ name: 'groups' }) : list} {...page} />}
        {view.name === 'shops' && (
          <Shops
            manage={can(me, 'shops.accounts')}
            edit={can(me, 'shops.edit')}
            actAs={can(me, 'shops.act_as') && !me.viaToken}
            {...page}
          />
        )}
        {view.name === 'usage' && <UsagePage canClose={can(me, 'shops.edit')} {...page} />}
        {view.name === 'join' && <JoinDesk reviewed={countWaiting} {...page} />}
        {view.name === 'search' && <SearchAdmin {...page} />}
        {view.name === 'coupons' && <ShopCoupons first={view.tab} {...page} />}
        {view.name === 'screens' && <Screens {...page} />}
        {view.name === 'home' && <HomeAdmin {...page} />}
        {view.name === 'texts' && <AppTexts {...page} />}
        {view.name === 'seo' && <Seo {...page} />}
        {view.name === 'customers' && <Customers me={me} {...page} />}
        {view.name === 'reports' && <Reports {...page} />}
        {view.name === 'login' && can(me, 'admins.manage') && <LoginSettings {...page} />}
        {view.name === 'system' && <System owner={can(me, 'system.pause') && !me.viaToken} pause={pause} setPause={setPause} {...page} />}
        {view.name === 'users' && <Users me={me} {...page} />}
        {view.name === 'roles' && <Roles me={me} {...page} />}
        {view.name === 'account' && <Account me={me} refresh={() => auth.me().then(setMe, () => undefined)} />}
          </>
        )}
      </Fragment>
      {toast && <div className="toast">{toast}</div>}
    </Shell>
  );
}

function CampaignList({
  go,
  filters,
  setFilters,
  notify,
  onAuthError,
}: {
  go: (v: View) => void;
  filters: Filters;
  setFilters: (f: Filters) => void;
  notify: (m: string) => void;
  onAuthError: (e: unknown) => boolean;
}) {
  const [items, setItems] = useState<Campaign[] | null>(null);
  const [exporting, setExporting] = useState(false);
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
      notify(status === 'closed' ? 'ปิดคูปองแล้ว' : 'เปิดคูปองแล้ว');
      load();
    } catch (e) {
      if (!onAuthError(e)) window.alert((e as Error).message);
    }
  }

  async function copy(c: Campaign) {
    await copyLink(campaignLink(c.id), notify);
  }

  const shown = items && fits(items, filters);
  async function download() {
    setExporting(true);
    try {
      await exportCoupons(shown!);
    } catch (e) {
      if (!onAuthError(e)) window.alert((e as Error).message);
    } finally {
      setExporting(false);
    }
  }
  return (
    <main className="page">
      <div className="head">
        <h1>จัดการคูปอง</h1>
        <div className="row">
          {!!shown?.length && (
            <button className="btn ghost" onClick={download} disabled={exporting}>
              Export JSON ({num(shown.length)})
            </button>
          )}
          <button className="btn ghost" onClick={() => go({ name: 'import' })}>
            Import JSON
          </button>
          <button className="btn" onClick={() => go({ name: 'form' })}>
            + สร้างคูปอง
          </button>
        </div>
      </div>
      {err && <p className="err">{err}</p>}
      {items === null && !err && <p className="muted">กำลังโหลด…</p>}
      {items?.length === 0 && (
        <div className="card empty">
          <p>ยังไม่มีคูปอง</p>
          <p className="muted small">กด "สร้างคูปอง" เพื่อเริ่ม</p>
        </div>
      )}
      {!!items?.length && <CampaignFilters list={items} value={filters} onChange={setFilters} />}
      {!!items?.length && isFiltered(filters) && (
        <div className="row small" role="status">
          {shown?.length ? `พบ ${num(shown.length)} จาก ${num(items.length)} คูปอง` : 'ไม่พบคูปองที่ตรงกับตัวกรอง'}
          <button className="btn ghost small" onClick={() => setFilters(noFilters)}>
            ล้างตัวกรอง
          </button>
        </div>
      )}
      <div className="list">
        {shown?.map((c) => {
          const pct = Math.min(100, (c.granted / c.capacity) * 100);
          return (
            <div className="item" key={c.id}>
              <img className="thumb" src={c.imageUrl || noImage} alt="" onError={noImageOnError} />
              <div className="grow">
                <div className="row">
                  <span className={`pill ${c.phase}`}>{phaseLabel[c.phase]}</span>
                  {c.boost && <BoostPill level={c.boost.level} until={c.boost.until} />}
                  <span className="title">{c.title}</span>
                </div>
                <p className="muted small">
                  {c.workspaceName}
                  {c.category && ` · ${categoryName(c.category)}`}
                  {c.series && ` · ${c.series}`}
                  {c.provinces.length > 0 && ` · ${c.provinces.join(', ')}`} · {fmt(c.opensAt)} – {fmt(c.closesAt)}
                </p>
                <div className="row small">
                  <div className="meter">
                    <span style={{ width: `${pct}%` }} />
                  </div>
                  <span>
                    ได้สิทธิ์ <b>{num(c.granted)}</b> / {num(c.capacity)}
                  </span>
                  <span className="muted">· เข้าคิว {num(c.queued)}</span>
                  <span className="muted">· ใช้แล้ว {num(c.redeemed)}</span>
                </div>
                {c.branches.length > 0 && (
                  <p className="muted small">
                    {c.byBranch
                      ? c.branches.map((b) => `${b.name} ${num(b.granted)}/${num(b.quota ?? 0)}`).join(' · ')
                      : `ใช้ได้ที่สาขา ${c.branches.map((b) => b.name).join(', ')}`}
                  </p>
                )}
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
                {c.status === 'open' && c.phase !== 'closed' && (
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


function CampaignForm({
  campaign,
  inSeries = '',
  notify,
  onDone,
  onCancel,
  onAuthError,
}: {
  campaign?: Campaign;
  inSeries?: string;
  notify: (m: string) => void;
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
  const [conditions, setConditions] = useState(campaign?.conditions ?? '');
  const [textTab, setTextTab] = useState<'details' | 'conditions'>('details');
  const [lang, setLang] = useState<Lang>('th');
  const [imageUrl, setImageUrl] = useState(campaign?.imageUrl ?? '');
  const [i18n, setI18n] = useState(campaign?.i18n ?? {});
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
  const [useN, setUseN] = useState(() => (campaign?.useMinutes ? String(splitMinutes(campaign.useMinutes)[0]) : ''));
  const [useUnit, setUseUnit] = useState(() => (campaign?.useMinutes ? splitMinutes(campaign.useMinutes)[1] : 60));
  // Whether there is a time limit: a new coupon has to say (null = not chosen yet).
  const [useLimit, setUseLimit] = useState<boolean | null>(campaign ? !!campaign.useMinutes : null);
  const useOk = Number.isInteger(Number(useN)) && Number(useN) >= 1 && Number(useN) * useUnit <= 3650 * 1440;
  const useMinutes = useLimit ? (Number(useN) || 0) * useUnit : 0; // 0 = until it closes
  const [codes, setCodes] = useState(() => initialCodeState(campaign));
  const [showOnHome, setShowOnHome] = useState(campaign?.showOnHome ?? true);
  const [category, setCategory] = useState(campaign?.category ?? '');
  const [tags, setTags] = useState((campaign?.tags ?? []).join(', '));
  const [series, setSeries] = useState(campaign?.series ?? inSeries);
  const [allSeries, setAllSeries] = useState<string[]>([]); // names in use, to choose from
  const [provinces, setProvinces] = useState(campaign?.provinces ?? []);
  const store = useBranches(onAuthError);
  const [branches, setBranches] = useState(() => initialPick(campaign));
  const [addingBranch, setAddingBranch] = useState(false);
  const branchTotal = pickTotal(branches); // null = the seats are typed
  const [claimMode, setClaimMode] = useState<ClaimMode>(campaign?.claimMode ?? 'queue');
  const [useMode, setUseMode] = useState<UseMode>(campaign?.useMode ?? 'qr');
  const [useUrl, setUseUrl] = useState(campaign?.useUrl ?? '');
  const [confirmBy, setConfirmBy] = useState<ConfirmBy>(campaign?.confirmBy ?? 'both');
  const [linkDomains, setLinkDomains] = useState<string[] | null>(null);
  useEffect(() => {
    api.linkDomains().then(
      (ds) => setLinkDomains(ds.map((d) => d.domain)),
      () => setLinkDomains([]), // the API checks again when saving
    );
  }, []);
  // Imported codes decide the seats: one per code.
  const importSeats = codes.mode === 'import' ? (codes.imported?.codes.length ?? (campaign?.codeMode === 'import' ? campaign.codesTotal : 0)) : null;
  const seats = importSeats ?? branchTotal ?? Number(capacity);
  const [err, setErr] = useState(''); // from the server
  const [tried, setTried] = useState(false); // saving was tried: what is missing shows in red
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (editing) return;
    api
      .workspaces()
      .then((ws) => {
        setWorkspaces(ws);
        setWsChoice(ws.length ? '' : NEW_WS); // chosen on purpose, never by default
      })
      .catch((e) => {
        if (!onAuthError(e)) setErr((e as Error).message);
      });
  }, [editing, onAuthError]);

  useEffect(() => {
    Promise.all([api.campaigns(), api.series()]).then(
      ([list, infos]) => setAllSeries([...new Set([...infos.map((s) => s.name), ...list.map((c) => c.series)].filter(Boolean))].sort((a, b) => a.localeCompare(b, 'th'))),
      () => {}, // only suggestions
    );
  }, []);

  async function makeShop() {
    const bad = badSlug();
    if (bad) return bad;
    try {
      const shop = await api.createWorkspace(newSlug, newName.trim());
      setWorkspaces((ws) => [...ws, shop]);
      setWsChoice(shop.id);
      notify(`บันทึกร้าน ${shop.name} แล้ว`);
      return '';
    } catch (e) {
      onAuthError(e);
      return (e as Error).message;
    }
  }
  const badSlug = () => (/^[a-z0-9][a-z0-9-]{1,40}$/.test(newSlug) ? '' : 'รหัสร้านใช้ a-z, 0-9 และ - (2–41 ตัว)');

  const imageOk = useMemo(() => {
    if (!imageUrl) return true;
    try {
      return new URL(imageUrl).protocol === 'https:';
    } catch {
      return false;
    }
  }, [imageUrl]);

  function validate(): string {
    if (!editing && !wsChoice) return 'กรุณาเลือกร้าน หรือเพิ่มร้านใหม่';
    if (!editing && wsChoice === NEW_WS && !newName.trim()) return 'กรุณาใส่ชื่อร้าน';
    if (!title.trim()) return 'กรุณาใส่ชื่อคูปอง';
    if (tagList.length > 10) return 'แท็กใส่ได้ไม่เกิน 10 คำ';
    if (tagList.some((t) => t.length > 30)) return 'แท็กแต่ละคำยาวได้ไม่เกิน 30 ตัวอักษร';
    if (addingBranch) return 'มีสาขาที่กรอกค้างอยู่ กด "บันทึกสาขา" หรือ "ยกเลิก" ก่อน';
    const branchErr = validatePick(branches, importSeats);
    if (branchErr) return branchErr;
    if (importSeats == null && branchTotal == null && (!(Number(capacity) > 0) || !Number.isInteger(Number(capacity))))
      return 'จำนวนสิทธิ์ต้องเป็นจำนวนเต็มมากกว่า 0';
    const codeErr = locked ? '' : validateCodes(codes, seats, campaign);
    if (codeErr) return codeErr;
    if (!imageOk) return 'ลิงก์รูปต้องขึ้นต้นด้วย https://';
    const useErr = validateUse(useMode, useUrl, linkDomains);
    if (useErr) return useErr;
    if (!opensAt || !closesAt || new Date(closesAt) <= new Date(opensAt)) return 'เวลาปิดต้องอยู่หลังเวลาเปิด';
    if (useLimit === null) return 'เลือกระยะเวลาหลังกดรับ: จำกัดเวลา หรือใช้ได้จนถึงเวลาปิดรับ';
    if (useLimit && !useOk) return 'ใส่ระยะเวลาหลังกดรับเป็นจำนวนเต็มตั้งแต่ 1 (ไม่เกิน 3,650 วัน)';
    return !editing && wsChoice === NEW_WS ? badSlug() : '';
  }

  const tagList = useMemo(
    () => [...new Set(tags.split(',').map((t) => t.trim().toLowerCase()).filter(Boolean))],
    [tags],
  );

  async function save(status?: 'draft' | 'open') {
    const v = validate();
    setTried(true);
    setErr('');
    if (v) return;
    setBusy(true);
    try {
      if (editing) {
        const body: Record<string, unknown> = {};
        if (title !== campaign.title) body.title = title.trim();
        if (description !== campaign.description) body.description = description;
        if (conditions !== (campaign.conditions ?? '')) body.conditions = conditions;
        if (imageUrl !== campaign.imageUrl) body.imageUrl = imageUrl.trim();
        if (JSON.stringify(i18n) !== JSON.stringify(campaign.i18n)) body.i18n = i18n;
        if (!locked && importSeats == null && branchTotal == null && Number(capacity) !== campaign.capacity) body.capacity = Number(capacity);
        if (!locked && fromLocalInput(opensAt) !== new Date(campaign.opensAt).toISOString())
          body.opensAt = fromLocalInput(opensAt);
        if (fromLocalInput(closesAt) !== new Date(campaign.closesAt).toISOString()) body.closesAt = fromLocalInput(closesAt);
        if (useMinutes !== (campaign.useMinutes ?? 0)) body.useMinutes = useMinutes;
        if (showOnHome !== campaign.showOnHome) body.showOnHome = showOnHome;
        if (category !== campaign.category) body.category = category;
        if (series.trim() !== campaign.series) body.series = series.trim();
        const chosen = pickBody(branches);
        if (JSON.stringify(chosen) !== JSON.stringify(pickBody(initialPick(campaign)))) body.branches = chosen;
        // Branches decide the provinces.
        if (!chosen.length && [...provinces].sort().join() !== [...campaign.provinces].sort().join()) body.provinces = provinces;
        if (!locked && claimMode !== campaign.claimMode) body.claimMode = claimMode;
        if (tagList.join(',') !== (campaign.tags ?? []).join(',')) body.tags = tagList;
        const link = useMode === 'qr' ? '' : useUrl.trim();
        if (useMode !== campaign.useMode || link !== campaign.useUrl) Object.assign(body, { useMode, useUrl: link });
        if (confirmBy !== campaign.confirmBy) body.confirmBy = confirmBy;
        const cb = codeBody(codes, campaign);
        Object.assign(body, locked ? (cb.codeDisplay ? { codeDisplay: cb.codeDisplay } : {}) : cb);
        if (Object.keys(body).length) await api.update(campaign, body);
        onDone('บันทึกแล้ว');
      } else {
        const ws = workspaces.find((w) => w.id === wsChoice);
        await api.create({
          workspaceSlug: ws ? ws.slug : newSlug,
          workspaceName: ws ? ws.name : newName.trim() || newSlug,
          title: title.trim(),
          description,
          conditions,
          imageUrl: imageUrl.trim(),
          i18n,
          capacity: seats,
          opensAt: fromLocalInput(opensAt),
          closesAt: fromLocalInput(closesAt),
          useMinutes,
          status,
          showOnHome,
          category,
          series: series.trim(),
          provinces: picked(branches) ? [] : provinces,
          branches: pickBody(branches),
          claimMode,
          tags: tagList,
          useMode,
          useUrl: useMode === 'qr' ? '' : useUrl.trim(),
          confirmBy,
          ...codeBody(codes),
        });
        onDone(status === 'draft' ? 'บันทึกฉบับร่างแล้ว' : 'สร้างคูปองแล้ว');
      }
    } catch (e) {
      if (!onAuthError(e)) setErr((e as Error).message);
    } finally {
      setBusy(false);
    }
  }

  const problem = validate();
  const shopName = editing
    ? campaign.workspaceName || campaign.workspaceId
    : wsChoice === NEW_WS
      ? newName.trim()
      : (workspaces.find((w) => w.id === wsChoice)?.name ?? '');
  const timesOk = !!opensAt && !!closesAt && new Date(closesAt) > new Date(opensAt);
  const checks: Check[] = [
    ...(editing ? [] : [{ label: 'ร้าน', done: !!shopName, to: 'sec-what', must: true }]),
    { label: 'ชื่อคูปอง', done: !!title.trim(), to: 'sec-what', must: true },
    { label: imageUrl && !imageOk ? 'รูป: ลิงก์ต้องขึ้นต้นด้วย https://' : 'รูป', done: !!imageUrl && imageOk, to: 'sec-what', must: !!imageUrl && !imageOk },
    { label: 'รายละเอียด', done: !!description.trim(), to: 'sec-what' },
    { label: 'เงื่อนไข', done: !!conditions.trim(), to: 'sec-what' },
    { label: 'ภาษาอังกฤษ / จีน', done: !!(i18n.en?.title || i18n.zh?.title), to: 'sec-what' },
    { label: 'จำนวนสิทธิ์และเวลาเปิด–ปิดรับ', done: timesOk && seats > 0, to: 'sec-when', must: true },
    { label: 'ระยะเวลาหลังกดรับ', done: useLimit === false || (!!useLimit && useOk), to: 'sec-within', must: true },
    ...(useMode === 'qr' ? [] : [{ label: 'ลิงก์วิธีใช้คูปอง', done: !validateUse(useMode, useUrl, linkDomains), to: 'sec-use', must: true }]),
    { label: 'หมวดหมู่', done: !!category, to: 'sec-find' },
  ];
  const closeAfter = (days: number) => {
    const d = new Date(opensAt);
    if (Number.isNaN(d.getTime())) return;
    setClosesAt(toLocalInput(new Date(d.getTime() + days * 86400_000).toISOString()));
  };

  return (
    <main className="page form-page">
      <div className="head">
        <div>
          <h1>{editing ? 'แก้ไขคูปอง' : 'สร้างคูปอง'}</h1>
          {editing && <p className="muted small">{campaign.title}</p>}
        </div>
        <button className="btn ghost" onClick={onCancel}>
          ยกเลิก
        </button>
      </div>
      <div className="form-layout">
        <form
          className="form-main"
          noValidate
          onSubmit={(e) => {
            e.preventDefault();
            save(editing ? undefined : 'open');
          }}
        >
          <FormSection id="sec-what" need="must" title="คูปองนี้คืออะไร" text="ร้าน ชื่อ รูป และเงื่อนไขที่ลูกค้าอ่านก่อนกดรับ">
            {editing ? (
              <div className="field">
                ร้าน
                <div className="shop-chosen">
                  <span className="grow">
                    <b>{shopName}</b>
                  </span>
                  <span className="muted small">ร้านของคูปองที่สร้างแล้วเปลี่ยนไม่ได้</span>
                </div>
              </div>
            ) : (
              <ShopPicker
                shops={workspaces}
                value={wsChoice}
                onChange={(id) => {
                  setWsChoice(id);
                  setBranches(initialPick()); // another shop's branches
                  setAddingBranch(false);
                  setErr('');
                }}
                newSlug={newSlug}
                setNewSlug={setNewSlug}
                newName={newName}
                setNewName={setNewName}
              />
            )}
            <LangSwitch lang={lang} setLang={setLang} done={(l) => !!i18n[l]?.title} />
            {lang === 'th' ? (
              <>
                <label className="field">
                  ชื่อคูปอง <span className="hint">บอกสิ่งที่ลูกค้าได้ เช่น ลด 50 บาท เมนูเย็นทุกแก้ว · {num(title.length)} / 120</span>
                  <input value={title} onChange={(e) => setTitle(e.target.value)} maxLength={120} />
                </label>
                <ImageField value={imageUrl} onChange={setImageUrl} hint="สี่เหลี่ยมจัตุรัส 1:1 เช่น 1080×1080 · รูปสัดส่วนอื่นแสดงเต็มรูปบนพื้นเบลอ" />
              </>
            ) : (
              <>
                <label className="field">
                  <span>
                    ชื่อคูปอง ({lang === 'en' ? 'อังกฤษ' : 'จีนตัวย่อ'}) <span className="hint">ภาษาไทย: {title.trim() || '–'}</span>
                  </span>
                  <input
                    key={lang}
                    lang={lang}
                    value={i18n[lang]?.title ?? ''}
                    onChange={(e) => setI18n({ ...i18n, [lang]: { ...i18n[lang], title: e.target.value } })}
                    maxLength={200}
                  />
                </label>
                <ImageField
                  key={lang}
                  value={i18n[lang]?.imageUrl ?? ''}
                  onChange={(url) => setI18n({ ...i18n, [lang]: { ...i18n[lang], imageUrl: url } })}
                  hint="ไม่บังคับ ใส่เมื่อรูปภาษาไทยมีตัวหนังสือไทย · ไม่ใส่ = ใช้รูปเดิม"
                />
              </>
            )}
            <TextTabs
              lang={lang}
              tab={textTab}
              setTab={setTextTab}
              details={description}
              setDetails={setDescription}
              conditions={conditions}
              setConditions={setConditions}
              i18n={i18n}
              setI18n={setI18n}
            />
          </FormSection>

          <FormSection id="sec-where" need="optional" title="ใช้ได้ที่ไหน" text="สาขาที่รับคูปองนี้ หรือจังหวัดที่ลูกค้าเห็นคูปองนี้">
            {editing || wsChoice ? (
              <BranchesField
                shopId={campaign?.workspaceId ?? (wsChoice === NEW_WS ? '' : wsChoice)}
                store={store}
                value={branches}
                onChange={setBranches}
                started={locked}
                wasPerBranch={campaign?.byBranch ?? false}
                makeShop={makeShop}
                adding={addingBranch}
                setAdding={(on) => {
                  setAddingBranch(on);
                  setErr(''); // it may have been about the unfinished branch
                }}
                notify={notify}
                onAuthError={onAuthError}
              />
            ) : (
              <p className="muted small">เลือกร้านก่อน แล้วจึงเลือกสาขา</p>
            )}
            {!picked(branches) && <ProvincesField value={provinces} onChange={setProvinces} />}
          </FormSection>

          <FormSection id="sec-how" need="default" locked={!locked} title="วิธีรับสิทธิ์และรหัสคูปอง" text="ลูกค้าได้คูปองอย่างไร และพนักงานเห็นรหัสแบบไหน">
            <div className="choices" role="radiogroup" aria-label="วิธีรับสิทธิ์">
              {(
                [
                  ['queue', 'เข้าคิว', 'ได้เลขคิว แล้วระบบแจกตามลำดับ เหมาะกับคูปองที่คนแย่งกันกด'],
                  ['instant', 'รับทันที', 'กดแล้วได้คูปองเลย เหมาะกับคูปองที่คนไม่แย่งกัน'],
                ] as const
              ).map(([id, label, text]) => (
                <label key={id} className={`choice${claimMode === id ? ' on' : ''}`}>
                  <input type="radio" name="claim-mode" checked={claimMode === id} disabled={locked} onChange={() => setClaimMode(id)} />
                  <span>
                    <b>{label}</b>
                    <span className="hint">{text}</span>
                  </span>
                </label>
              ))}
            </div>
            <CodeFields value={codes} onChange={setCodes} locked={locked} campaign={campaign} />
          </FormSection>

          <FormSection id="sec-when" need="must" locked={!locked} title="จำนวนสิทธิ์และเวลาเปิด–ปิดรับ" text="แจกกี่สิทธิ์ และลูกค้ากดรับได้ช่วงไหน">
            {locked && <p className="notice">มีคนกดรับสิทธิ์แล้ว {num(campaign.queued)} คน จึงแก้จำนวนสิทธิ์ เวลาเปิด และวิธีรับสิทธิ์ไม่ได้</p>}
            <div className="grid2">
              <label className="field">
                จำนวนสิทธิ์{' '}
                {importSeats != null ? (
                  <span className="hint">= จำนวนรหัสที่นำเข้า</span>
                ) : branchTotal != null ? (
                  <span className="hint">= รวมทุกสาขา</span>
                ) : (
                  <span className="hint">ลูกค้าหนึ่งคนรับได้หนึ่งสิทธิ์</span>
                )}
                <input
                  type="number"
                  min={1}
                  step={1}
                  value={importSeats ?? branchTotal ?? capacity}
                  onChange={(e) => setCapacity(e.target.value)}
                  disabled={locked || importSeats != null || branchTotal != null}
                />
              </label>
              <label className="field">
                เปิดให้กดรับ <span className="hint">เวลาไทย</span>
                <input type="datetime-local" value={opensAt} onChange={(e) => setOpensAt(e.target.value)} disabled={locked} />
              </label>
              <label className="field">
                ปิดรับ <span className="hint">เวลาไทย</span>
                <input type="datetime-local" value={closesAt} onChange={(e) => setClosesAt(e.target.value)} />
              </label>
            </div>
            <div className="quick">
              <span className="muted small">ปิดรับหลังเปิด</span>
              {[1, 7, 14, 30].map((d) => (
                <button key={d} type="button" className="chip" onClick={() => closeAfter(d)}>
                  {d} วัน
                </button>
              ))}
            </div>
            <p className={`sum${timesOk ? '' : ' bad'}`}>
              {timesOk ? (
                <>
                  ลูกค้ากดรับได้ <b>{fmtLocal(opensAt)}</b> ถึง <b>{fmtLocal(closesAt)}</b> ({howLong(opensAt, closesAt)})
                </>
              ) : (
                'เวลาปิดรับต้องอยู่หลังเวลาเปิด'
              )}
            </p>
          </FormSection>

          <FormSection id="sec-within" need="must" title="ระยะเวลาหลังกดรับ" text="ลูกค้ากดรับแล้วต้องมาใช้ภายในเท่าไร แยกจากเวลาเปิด–ปิดรับด้านบน">
            <div className="choices" role="radiogroup" aria-label="ระยะเวลาหลังกดรับ">
              <label className={`choice${useLimit ? ' on' : ''}`}>
                <input type="radio" name="use-limit" checked={useLimit === true} onChange={() => setUseLimit(true)} />
                <span>
                  <b>ต้องใช้ภายในเวลาที่กำหนด</b>
                  <span className="hint">ใช้ไม่ทันขึ้น "หมดเวลา" สิทธิ์กลับเข้าคูปอง</span>
                </span>
              </label>
              <label className={`choice${useLimit === false ? ' on' : ''}`}>
                <input type="radio" name="use-limit" checked={useLimit === false} onChange={() => setUseLimit(false)} />
                <span>
                  <b>ไม่จำกัดเวลา</b>
                  <span className="hint">กดรับแล้วใช้ได้จนถึงเวลาปิดรับ</span>
                </span>
              </label>
            </div>
            {useLimit && (
              <>
                <div className="field">
                  <label htmlFor="use-n">กดรับแล้วต้องใช้ภายใน</label>
                  <span className="use-within">
                    <input id="use-n" type="number" min={1} step={1} value={useN} onChange={(e) => setUseN(e.target.value)} placeholder="เช่น 2" />
                    <select value={useUnit} onChange={(e) => setUseUnit(Number(e.target.value))} aria-label="หน่วยเวลา">
                      {USE_UNITS.map(([m, label]) => (
                        <option key={m} value={m}>
                          {label}
                        </option>
                      ))}
                    </select>
                  </span>
                </div>
                <div className="quick">
                  <span className="muted small">เลือกเร็ว</span>
                  {[30, 60, 180, 1440, 4320, 10080].map((m) => (
                    <button
                      key={m}
                      type="button"
                      className="chip"
                      onClick={() => {
                        const [n, unit] = splitMinutes(m);
                        setUseN(String(n));
                        setUseUnit(unit);
                      }}
                    >
                      {withinText(m)}
                    </button>
                  ))}
                </div>
                {useOk && (
                  <p className="sum">
                    ก่อนรับ ลูกค้าจะเห็นข้อความว่าต้องใช้ภายใน <b>{withinText(useMinutes)}</b> (ไม่เกินเวลาปิดรับ) ใช้ไม่ทันแล้วรับคูปองนี้ซ้ำไม่ได้
                    {locked && (
                      <>
                        <br />
                        การแก้มีผลกับคนที่กดรับหลังจากนี้
                      </>
                    )}
                  </p>
                )}
              </>
            )}
          </FormSection>

          <FormSection id="sec-use" need="default" title="วิธีใช้คูปอง" text="ลูกค้ากดปุ่มบนคูปองในกระเป๋าแล้วไปที่ไหน: แสดงที่ร้าน เปิดเว็บไซต์ หรือเปิดแอปของร้าน">
            <UseFields mode={useMode} url={useUrl} setMode={setUseMode} setUrl={setUseUrl} domains={linkDomains} confirmBy={confirmBy} setConfirmBy={setConfirmBy} />
          </FormSection>

          <div className="form-divider">
            <h2>ตัวเลือกเพิ่มเติม</h2>
            <p className="muted small">ไม่บังคับ ข้ามได้ ช่วยให้ลูกค้าเจอคูปองนี้ง่ายขึ้น</p>
          </div>

          <FormSection id="sec-find" need="optional" title="ให้ลูกค้าเจอ" text="หมวด แคมเปญ และคำค้นหาที่พาลูกค้ามาที่คูปองนี้">
            <div className="grid2">
              <label className="field">
                หมวดหมู่ <span className="hint">ใช้แนะนำคูปองที่คล้ายกัน</span>
                <select value={category} onChange={(e) => setCategory(e.target.value)}>
                  {categories.map(([id, label]) => (
                    <option key={id} value={id}>
                      {label}
                    </option>
                  ))}
                </select>
              </label>
              <label className="field">
                แคมเปญ <span className="hint">ไม่บังคับ · เลือกชื่อเดิมหรือพิมพ์ชื่อใหม่</span>
                <input value={series} onChange={(e) => setSeries(e.target.value)} maxLength={60} list="series-names" placeholder="เช่น ปีใหม่ 2570" />
                <datalist id="series-names">
                  {allSeries.map((s) => (
                    <option key={s} value={s} />
                  ))}
                </datalist>
              </label>
            </div>
            <label className="field">
              คำค้นหาเพิ่มเติม <span className="hint">คั่นด้วยจุลภาค ไม่เกิน 10 คำ · ลูกค้าค้นคำเหล่านี้แล้วเจอคูปองนี้</span>
              <input value={tags} onChange={(e) => setTags(e.target.value)} placeholder="นวดเท้า, ผ่อนคลาย" />
            </label>
            <label className="check-line">
              <input type="checkbox" checked={showOnHome} onChange={(e) => setShowOnHome(e.target.checked)} />
              <span>
                แสดงในหน้าแรกของแอป
                <span className="hint">ขึ้นใน Shelf อัตโนมัติ เช่น เปิดรับอยู่ หรือ เร็ว ๆ นี้ · ปิดไว้ถ้าแจกผ่านลิงก์อย่างเดียว</span>
              </span>
            </label>
          </FormSection>

          <FormSection id="sec-rank" need="later" title="ลำดับในหน้าแรก" text="ดันคูปองนี้ขึ้นก่อนใบอื่นในแถวที่ระบบเรียงให้ ช่วงเวลาหนึ่ง">
            {editing && campaign.status === 'open' && campaign.phase !== 'closed' ? (
              <BoostPanel kind="coupon" id={campaign.id} workspaceId={campaign.workspaceId} onAuthError={onAuthError} />
            ) : (
              <p className="muted small">ตั้งได้หลังเผยแพร่คูปองแล้ว และยังไม่ปิด</p>
            )}
          </FormSection>

          <SaveBar problem={problem} err={err} loud={tried}>
            {!editing && (
              <button type="button" className="btn ghost" disabled={busy} onClick={() => save('draft')}>
                บันทึกฉบับร่าง
              </button>
            )}
            <button className="btn" disabled={busy}>
              {busy ? 'กำลังบันทึก…' : editing ? 'บันทึก' : 'เผยแพร่'}
            </button>
          </SaveBar>
        </form>
        <aside className="form-rail">
          <CouponPreview
            shop={shopName}
            title={(lang !== 'th' && i18n[lang]?.title) || title}
            imageUrl={(lang !== 'th' && i18n[lang]?.imageUrl) || imageUrl}
            description={(lang !== 'th' && i18n[lang]?.description) || description}
            conditions={(lang !== 'th' && i18n[lang]?.conditions) || conditions}
            seats={seats}
            opensAt={opensAt}
            closesAt={closesAt}
          />
          <Checklist items={checks} />
        </aside>
      </div>
    </main>
  );
}

const couponLabel = (r: Claim) =>
  r.state === 'used' ? 'ใช้แล้ว' : r.state === 'expired' ? (r.timedOut ? 'หมดเวลา' : 'หมดอายุ') : r.state === 'ready' ? 'ยังไม่ใช้' : '-';

function Claims({
  campaign,
  back,
  notify,
  onAuthError,
}: {
  campaign: Campaign;
  back: () => void;
  notify: (m: string) => void;
  onAuthError: (e: unknown) => boolean;
}) {
  const [status, setStatus] = useState('granted');
  const [rows, setRows] = useState<Claim[] | null>(null);
  const [q, setQ] = useState('');
  // Search by coupon code, as scanned or typed (spaces and case ignored).
  const needle = q.replace(/\s+/g, '').toUpperCase();
  const shown = needle ? rows?.filter((r) => r.code?.toUpperCase().includes(needle)) : rows;
  const [err, setErr] = useState('');
  const [history, setHistory] = useState<{ id: string; events: RedeemEvent[] | null } | null>(null);

  useEffect(() => {
    setRows(null);
    setErr('');
    api
      .claims(campaign, status)
      .then(setRows)
      .catch((e) => {
        if (!onAuthError(e)) setErr((e as Error).message);
      });
  }, [campaign, status, onAuthError]);

  const used = rows?.filter((r) => r.state === 'used').length;

  async function toggle(r: Claim) {
    const toUsed = r.state !== 'used';
    const text = toUsed
      ? `ทำเครื่องหมายว่าคิวที่ ${r.queueNo} (${r.name}) ใช้สิทธิ์แล้ว\n\nเหตุผล (เก็บไว้ในประวัติ เช่น "ร้านแจ้งว่าลูกค้าใช้แล้วแต่ลืมกด")`
      : `เปลี่ยนคิวที่ ${r.queueNo} (${r.name}) กลับเป็น "ยังไม่ใช้" ลูกค้าจะใช้สิทธิ์ได้อีกครั้ง\n\nเหตุผล (เก็บไว้ในประวัติ เช่น "พนักงานกดผิดคน")`;
    const note = window.prompt(text)?.trim();
    if (note === undefined) return;
    if (note.length < 3) return window.alert('กรุณาใส่เหตุผลอย่างน้อย 3 ตัวอักษร');
    try {
      const next = await api.setRedeemed(campaign.workspaceId, r.id, toUsed, note);
      setRows((rs) => rs?.map((x) => (x.id === r.id ? next : x)) ?? null);
      if (history?.id === r.id) showHistory(r.id, true);
      notify(toUsed ? 'บันทึกว่าใช้แล้ว' : 'เปลี่ยนเป็นยังไม่ใช้แล้ว');
    } catch (e) {
      if (!onAuthError(e)) window.alert((e as Error).message);
    }
  }

  async function showHistory(id: string, keepOpen = false) {
    if (history?.id === id && !keepOpen) return setHistory(null);
    setHistory({ id, events: null });
    try {
      const events = await api.redeemEvents(campaign.workspaceId, id);
      setHistory((h) => (h?.id === id ? { id, events } : h));
    } catch (e) {
      if (!onAuthError(e)) window.alert((e as Error).message);
    }
  }

  async function downloadCodes() {
    try {
      downloadPool(campaign, await api.codes(campaign));
    } catch (e) {
      if (!onAuthError(e)) window.alert((e as Error).message);
    }
  }

  function downloadCsv() {
    if (!rows) return;
    const esc = (v: string | number) => `"${String(v).replaceAll('"', '""')}"`;
    const lines = [
      ['คิว', 'รหัสคูปอง', 'สถานะ', 'ชื่อ LINE', 'เบอร์ (ปิดบางส่วน)', 'เวลารับสิทธิ์', 'การใช้', 'เวลาที่ใช้', 'ยืนยันด้วย', 'สาขาที่เลือก', 'สาขาที่ใช้', 'จังหวัดที่ใช้', 'หมดอายุ'].map(esc).join(','),
      ...rows.map((r) =>
        [
          r.queueNo,
          r.status === 'granted' ? r.code : '',
          r.status,
          r.name,
          r.phone,
          fmt(r.claimedAt),
          couponLabel(r),
          r.redeemedAt ? fmt(r.redeemedAt) : '',
          r.redeemedAt ? usedHow(r.usedHow) : '',
          r.branch,
          r.usedBranch,
          r.usedProvince,
          r.status === 'granted' ? fmt(r.expiresAt) : '',
        ]
          .map(esc)
          .join(','),
      ),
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
          <p className="muted small">
            {campaign.workspaceName} · คูปอง
            {campaign.useMinutes ? `ต้องใช้ภายใน ${withinText(campaign.useMinutes)}หลังกดรับ` : 'ใช้ได้จนถึงเวลาปิดรับ'} · รหัส
            {campaign.codeMode === 'shared'
              ? ` ${campaign.sharedCode} (ทุกคน)`
              : campaign.codeMode === 'import'
                ? `นำเข้า ${num(campaign.codesTotal)} รหัส (ใช้ไป ${num(campaign.codesAssigned)})`
                : `สุ่ม${campaign.codePrefix ? ` ${campaign.codePrefix}…` : ''} ${campaign.codeLength} ตัว`}
          </p>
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
          <div className="muted small">ใช้สิทธิ์แล้ว</div>
          <div className="v">
            {num(status === 'granted' && used !== undefined ? used : campaign.redeemed)} / {num(campaign.granted)}
          </div>
        </div>
        {(campaign.useMinutes || campaign.released > 0) && (
          <div className="stat">
            <div className="muted small">หมดเวลา คืนสิทธิ์แล้ว</div>
            <div className="v">{num(campaign.released)}</div>
          </div>
        )}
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
        {campaign.byBranch &&
          campaign.branches.map((b) => (
            <div className="stat" key={b.id}>
              <div className="muted small">ได้สิทธิ์ สาขา{b.name}</div>
              <div className="v">
                {num(b.granted)} / {num(b.quota ?? 0)}
              </div>
            </div>
          ))}
      </div>
      <div className="card">
        <div className="head" style={{ marginBottom: 12 }}>
          <select value={status} onChange={(e) => setStatus(e.target.value)} style={{ width: 'auto' }}>
            <option value="granted">ได้สิทธิ์ทั้งหมด</option>
            <option value="unused">ได้สิทธิ์ · ยังไม่ใช้</option>
            <option value="used">ได้สิทธิ์ · ใช้แล้ว</option>
            <option value="timeout">ได้สิทธิ์ · หมดเวลา</option>
            <option value="full">ไม่ได้ (เต็ม)</option>
            <option value="all">ทั้งหมด</option>
          </select>
          <input
            type="search"
            placeholder="ค้นหารหัสคูปอง"
            value={q}
            onChange={(e) => setQ(e.target.value)}
            style={{ width: 'auto', flex: 1, maxWidth: 220 }}
          />
          {campaign.codeMode !== 'shared' && campaign.codesTotal > 0 && (
            <button className="btn ghost small" onClick={downloadCodes}>
              ดาวน์โหลดรหัสทั้งหมด ({num(campaign.codesTotal)})
            </button>
          )}
          <button className="btn ghost small" onClick={downloadCsv} disabled={!rows?.length}>
            ดาวน์โหลด CSV
          </button>
        </div>
        {err && <p className="err">{err}</p>}
        {rows === null && !err && <p className="muted">กำลังโหลด…</p>}
        {rows?.length === 0 && <p className="muted">ยังไม่มีรายการ</p>}
        {!!rows?.length && shown?.length === 0 && <p className="muted">ไม่พบรหัสนี้</p>}
        {!!shown?.length && (
          <div style={{ overflowX: 'auto' }}>
            <table>
              <thead>
                <tr>
                  <th>คิว</th>
                  <th>รหัสคูปอง</th>
                  <th>ชื่อ LINE</th>
                  <th>เบอร์</th>
                  <th>สถานะ</th>
                  <th>เวลารับสิทธิ์</th>
                  <th>การใช้สิทธิ์</th>
                  <th />
                </tr>
              </thead>
              <tbody>
                {shown!.map((r) => (
                  <Fragment key={r.id}>
                    <tr>
                      <td className="num">{num(r.queueNo)}</td>
                      <td className="mono">{r.status === 'granted' ? r.code : ''}</td>
                      <td>{r.name}</td>
                      <td className="num">{r.phone}</td>
                      <td>{r.status === 'granted' ? 'ได้สิทธิ์' : r.status === 'full' ? 'เต็ม' : 'ไม่ผ่าน'}</td>
                      <td>
                        {fmt(r.claimedAt)}
                        {r.branch && <div className="muted small">เลือกสาขา{r.branch}</div>}
                      </td>
                      <td>
                        {r.state && <span className={`pill coupon-${r.state}`}>{couponLabel(r)}</span>}
                        {r.redeemedAt && (
                          <div className="muted small">
                            {fmt(r.redeemedAt)} · {usedHow(r.usedHow)}
                          </div>
                        )}
                        {(r.usedBranch || r.usedProvince) && (
                          <div className="muted small">{[r.usedBranch && `สาขา${r.usedBranch}`, r.usedProvince].filter(Boolean).join(' ')}</div>
                        )}
                        {(r.state === 'ready' || r.timedOut) && <div className="muted small">ถึง {fmt(r.expiresAt)}</div>}
                      </td>
                      <td>
                        {r.state && (
                          <div className="actions">
                            {!r.timedOut && (
                              <button className="btn ghost small" onClick={() => toggle(r)}>
                                {r.state === 'used' ? 'เปลี่ยนเป็นยังไม่ใช้' : 'ทำเครื่องหมายว่าใช้แล้ว'}
                              </button>
                            )}
                            <button className="btn link small" onClick={() => showHistory(r.id)}>
                              {history?.id === r.id ? 'ซ่อนประวัติ' : 'ประวัติ'}
                            </button>
                          </div>
                        )}
                      </td>
                    </tr>
                    {history?.id === r.id && (
                      <tr className="history">
                        <td colSpan={8}>
                          {history.events === null && <span className="muted small">กำลังโหลด…</span>}
                          {history.events?.length === 0 && <span className="muted small">ยังไม่เคยใช้สิทธิ์</span>}
                          {history.events?.map((e, i) => (
                            <div key={i} className="small">
                              {fmt(e.createdAt)} · <b>{e.action === 'used' ? 'ใช้แล้ว' : 'เปลี่ยนเป็นยังไม่ใช้'}</b> ·{' '}
                              {eventBy(e)}
                              {e.ip && <span className="muted"> · IP {e.ip}</span>}
                            </div>
                          ))}
                        </td>
                      </tr>
                    )}
                  </Fragment>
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

// Places, shops and their branches, and the codes staff type on the customer's
// phone to use a coupon.
function Shops({
  manage,
  edit,
  actAs,
  notify,
  onAuthError,
}: {
  manage: boolean; // may change shop teams
  edit: boolean; // may change branch codes and close branches
  actAs: boolean; // may act as the shop in its back office
  notify: (m: string) => void;
  onAuthError: (e: unknown) => boolean;
}) {
  const [items, setItems] = useState<Workspace[] | null>(null);
  const store = useBranches(onAuthError);
  const [err, setErr] = useState('');

  useEffect(() => {
    api
      .workspaces()
      .then(setItems)
      .catch((e) => {
        if (!onAuthError(e)) setErr((e as Error).message);
      });
  }, [onAuthError]);

  return (
    <main className="page narrow">
      <div className="head">
        <div>
          <h1>ร้านค้า / สาขา</h1>
          <p className="muted small">
            พนักงานกรอกรหัสของสาขาบนมือถือลูกค้าเพื่อใช้สิทธิ์ ระบบรู้เองว่าใช้ที่ไหน รหัสกลางใช้กับคูปองที่ไม่ผูกกับสาขา
            ตัวพิมพ์เล็ก-ใหญ่ถือว่าต่างกัน เปลี่ยนได้ตลอด
          </p>
        </div>
      </div>
      {err && <p className="err">{err}</p>}
      {items === null && !err && <p className="muted">กำลังโหลด…</p>}
      {items && <PlacesCard store={store} notify={notify} onAuthError={onAuthError} />}
      {items?.map((w) => (
        <ShopCode
          store={store}
          manage={manage}
          edit={edit}
          actAs={actAs}
          notify={notify}
          key={w.id}
          shop={w}
          onSaved={(next) => {
            setItems((xs) => xs?.map((x) => (x.id === next.id ? next : x)) ?? null);
            notify(`บันทึก ${next.name} แล้ว`);
          }}
          onAuthError={onAuthError}
        />
      ))}
    </main>
  );
}

function ShopCode({
  shop,
  store,
  manage,
  edit,
  actAs,
  notify,
  onSaved,
  onAuthError,
}: {
  shop: Workspace;
  store: BranchStore;
  manage: boolean;
  edit: boolean;
  actAs: boolean;
  notify: (m: string) => void;
  onSaved: (w: Workspace) => void;
  onAuthError: (e: unknown) => boolean;
}) {
  const [code, setCode] = useState(shop.redeemCode);
  const [err, setErr] = useState('');
  const [busy, setBusy] = useState(false);
  const dirty = code !== shop.redeemCode;
  const [i18n, setI18n] = useState(shop.i18n);
  const renamed = JSON.stringify(i18n) !== JSON.stringify(shop.i18n);
  const hasBranches = store.data?.branches.some((b) => b.workspaceId === shop.id);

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
    <section className="card form">
      <div className="row" style={{ justifyContent: 'space-between' }}>
        <div>
          <h2>{shop.name}</h2>
          <p className="muted small">{shop.slug}</p>
        </div>
        {!shop.redeemCode && !hasBranches && <span className="pill draft">ยังไม่ตั้งรหัส ลูกค้าใช้สิทธิ์ไม่ได้</span>}
      </div>
      <form
        className="row"
        onSubmit={(e) => {
          e.preventDefault();
          saveCode();
        }}
      >
        <input
          className="grow"
          aria-label={`รหัสกลางของ ${shop.name}`}
          value={code}
          onChange={(e) => setCode(e.target.value)}
          autoComplete="off"
          spellCheck={false}
          maxLength={32}
          placeholder="เช่น Siam2026"
          style={{ width: 'auto' }}
        />
        <button className="btn" disabled={busy || !dirty}>
          {busy ? 'กำลังบันทึก…' : 'บันทึกรหัสกลาง'}
        </button>
      </form>
      <LangFields
        i18n={i18n}
        setI18n={setI18n}
        title={{ label: 'ชื่อร้าน', hint: 'ชื่อภาษาไทยตั้งตอนสร้างร้าน', value: shop.name }}
      />
      {renamed && (
        <div className="row" style={{ justifyContent: 'flex-end' }}>
          <button type="button" className="btn small" disabled={busy} onClick={() => save({ i18n })}>
            บันทึกชื่อร้านภาษาอื่น
          </button>
        </div>
      )}
      {err && <p className="err">{err}</p>}
      <ShopBranches shop={shop} store={store} notify={notify} onAuthError={onAuthError} />
      <ShopTeam shop={shop} manage={manage} notify={notify} onAuthError={onAuthError} />
      <ShopHelpCard shop={shop} edit={edit} actAs={actAs} notify={notify} onCodeChanged={() => void store.reload()} onAuthError={onAuthError} />
    </section>
  );
}
