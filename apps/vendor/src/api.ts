// Calls to the API on this same origin. The session is the web cookie the
// API sets at sign-in (this host only).

export class ApiError extends Error {
  status: number;
  code: string;
  ref?: string;
  extra?: Record<string, number>;
  constructor(status: number, body: { error?: string; message?: string; ref?: string; extra?: Record<string, number> } | null) {
    const ref = body?.ref;
    let msg = body?.message || 'ระบบขัดข้อง ลองใหม่อีกครั้ง';
    if (status >= 500 && ref) msg += ` (รหัสอ้างอิง ${ref})`;
    super(msg);
    this.status = status;
    this.code = body?.error ?? '';
    this.ref = ref;
    this.extra = body?.extra;
  }
}

// Names one sign-in before there is a session (the API keys the OTP to it).
let loginId = sessionStorage.getItem('login') ?? '';
export function newLoginId() {
  loginId = crypto.randomUUID().replaceAll('-', '');
  sessionStorage.setItem('login', loginId);
}
if (!loginId) newLoginId();

// An Admin acting as the shop: the pass comes in the address's #part (never
// sent to a server), is kept for this tab only, and goes with every call.
const ACT = 'actPass';
const actInLink = location.hash.match(/^#\/act\/([A-Za-z0-9_-]{40,64})$/);
if (actInLink) {
  sessionStorage.setItem(ACT, actInLink[1]);
  history.replaceState(null, '', `${location.pathname}#/`);
}
export const acting = () => !!sessionStorage.getItem(ACT);
export const forgetAct = () => sessionStorage.removeItem(ACT);

export async function api<T>(path: string, { method = 'GET', body }: { method?: string; body?: unknown } = {}): Promise<T> {
  const headers: Record<string, string> = { 'X-Lang': 'th', 'X-Login': loginId };
  if (body !== undefined) headers['Content-Type'] = 'application/json';
  const pass = sessionStorage.getItem(ACT);
  if (pass) headers['X-Act-As'] = pass;
  let res: Response;
  try {
    res = await fetch(`/v1${path}`, { method, headers, body: body === undefined ? undefined : JSON.stringify(body) });
  } catch {
    throw new ApiError(0, { error: 'network', message: 'เชื่อมต่อไม่ได้ ตรวจสอบอินเทอร์เน็ตแล้วลองใหม่' });
  }
  const data = await res.json().catch(() => null);
  if (!res.ok) throw new ApiError(res.status, data);
  return data as T;
}

// Coming from the shop's other website (account. or vendor.) already signed in:
// the link brings a one-time pass, traded for a session here when there is none.
const ENTER = /^#\/enter\/([A-Za-z0-9_-]{40,64})$/;
let pass = location.hash.match(ENTER)?.[1] ?? '';
if (pass) history.replaceState(null, '', `${location.pathname}#/`);
let entering: Promise<unknown> | null = null;

async function me(): Promise<Me> {
  try {
    return await api<Me>('/vendor/me');
  } catch (e) {
    if ((e as ApiError).status !== 401 || (!pass && !entering)) throw e;
    entering ??= api('/auth/pass/use', { method: 'POST', body: { pass } });
    pass = '';
    try {
      await entering;
    } catch {
      throw e; // expired: sign in as usual
    } finally {
      entering = null;
    }
    return api<Me>('/vendor/me');
  }
}

// cross goes to the shop's other website without a second OTP. When no pass
// can be had, that website asks for the sign-in itself.
export async function cross(url: string, replace = false) {
  const to = await api<{ pass: string }>('/auth/pass', { method: 'POST' }).then(
    (r) => `${url.replace(/\/$/, '')}/#/enter/${r.pass}`,
    () => url,
  );
  if (replace) location.replace(to);
  else location.assign(to);
}

export type Perm =
  | 'shop.overview'
  | 'shop.coupons'
  | 'shop.coupons_edit'
  | 'shop.redeem'
  | 'shop.branches'
  | 'shop.branches_edit'
  | 'shop.all_branches'
  | 'shop.team'
  | 'shop.billing'
  | 'shop.page';

export interface Branch {
  id: string;
  name: string;
}

export interface MyShop {
  id: string;
  name: string;
  role: string;
  roleName: string;
  permissions: Perm[];
  allBranches: boolean;
  branches: Branch[];
}

export interface Me {
  name: string;
  phone: string;
  shops: MyShop[];
  act?: { admin: string; roleName: string; reason: string; endsAt: string }; // an Admin acting as the shop
}

export interface ShopLink {
  code: string;
  channel: 'rich_menu' | 'facebook' | 'sign' | 'other';
  branchId: string; // a sign's; "" = the shop
  note: string; // "" = one of those every shop has
  url: string;
  opens: number; // last 30 days
  claims: number;
}

export interface ShopPageInput {
  logoUrl: string;
  coverUrl: string;
  about: string;
  i18n: { en?: { description?: string }; zh?: { description?: string } }; // the introduction in other languages
  lineOa: string;
}

export interface ShopPageData extends ShopPageInput {
  name: string;
  photoUrl: string; // the shopfront, shown while there is no cover
  private: boolean;
  nameUrl: string; // "" = no named link
  branches: Branch[];
  links: ShopLink[];
}

export interface HelpBranch {
  id: string;
  name: string;
  paused: boolean;
  pausedNote: string;
  code?: string; // only for those who may see branch codes
}

export interface ShopNotice {
  id: string;
  kind: 'code_reset' | 'branch_paused' | 'branch_resumed' | 'act_start' | 'act_end';
  branchId: string;
  title: string;
  body: string;
  byAdmin: string;
  createdAt: string;
}

export interface ActVisit {
  id: string;
  admin: string;
  role: string;
  branch: string;
  reason: string;
  startedAt: string;
  endsAt: string;
  endedAt: string | null;
  actions: string[];
}

export interface UsageRow {
  branchId: string; // "" = coupons not tied to a branch
  branch: string;
  used: number;
  methods: Record<string, number>;
  undone: number;
  timedOut: number;
}

export interface Overview {
  days: number;
  openCoupons: number;
  branches: { id: string; name: string; claimed: number; used: number }[];
}

// A shop's free time (apps/api/internal/httpapi/trial.go).
export interface Trial {
  lastDay: string | null; // 2027-02-04; null = no time limit
  daysLeft: number | null; // after today; 0 = today is the last, -1 = over
  cap: number | null;
  taken: number;
  state: 'running' | 'soon' | 'ended'; // soon: time to say which package fits
  days: number; // days of use the advice rests on; 0 = no claims yet
  claimed: number;
  used: number;
  monthly: number; // claims a month at this pace
  plan: { name: string; price: number; quota: number; total: number } | null;
}

// The shop's account website: its free time and a month's numbers.
export interface Account {
  month: string; // 2026-12
  trial: Trial | null; // null = no limit
  claimed: number;
  used: number;
  coupons: { id: string; title: string; claimed: number; used: number }[];
}

export interface Member {
  userId: string;
  name: string;
  phone: string;
  role: string;
  roleName: string;
  branches: Branch[];
  joinedAt: string;
  you: boolean;
}

export interface Invite {
  id: string;
  role: string;
  roleName: string;
  branches: Branch[];
  note: string;
  createdAt: string;
  expiresAt: string;
}

export interface ShopRole {
  id: string;
  name: string;
  description: string;
}

export interface Team {
  members: Member[];
  invites: Invite[];
  roles: ShopRole[];
  branches: Branch[];
}

export type ScanOutcome = 'ok' | 'used' | 'expired' | 'wrong_branch' | 'other_shop' | 'not_found' | 'no_scan' | 'branch_paused';

export interface ScanResult {
  result: ScanOutcome;
  message: string;
  say: string;
  title?: string;
  claimId?: string;
  usedAt?: string;
  branch?: string;
  undoUntil?: string;
}

export interface RecentUse {
  claimId: string;
  title: string;
  branch: string; // "" = the main branch
  method: string;
  redeemedAt: string;
  canUndo: boolean;
}

export interface OwnBranch {
  id: string;
  name: string;
  place: string; // the mall or market; "" = on its own
  province: string;
  district: string;
  floor: string;
  hours: string; // "" = the shop's
  code: string;
  paused: boolean;
  pausedNote: string;
  byShop: boolean; // closed by the shop, which may open it again
  coupons: number; // being given out there now
}

export interface NewBranch {
  name: string;
  placeId: string; // "" = an address
  mall: string; // the name of one not in the list
  floor: string;
  province: string;
  district: string;
  lat: number | null;
  lng: number | null;
  hours: string;
}

export interface Mall {
  id: string;
  name: string;
  province: string;
}

export type Words = { title?: string; description?: string; conditions?: string; imageUrl?: string };

export interface Coupon {
  id: string;
  title: string;
  description: string;
  conditions: string;
  imageUrl: string;
  i18n: Partial<Record<'en' | 'zh', Words>>;
  capacity: number;
  granted: number;
  redeemed: number;
  opensAt: string;
  closesAt: string;
  state: 'on' | 'soon' | 'full' | 'stopped' | 'held' | 'ended'; // held: stopped by SLUXPOP
  started: boolean; // a customer has one: the offer is fixed
  seatsFixed: boolean; // SLUXPOP adds seats to it
  everyBranch: boolean;
  branchNames: string[];
  answers: unknown; // CouponSteps' answers; null = made by SLUXPOP
}

export interface CouponList {
  coupons: Coupon[];
  branches: Branch[]; // open ones
  name: string;
  category: string;
  full: boolean; // the shop takes no new claims for now
  upload: boolean;
}

export interface CouponInput {
  title: string;
  description: string;
  conditions: string;
  imageUrl: string;
  i18n: Coupon['i18n'];
  capacity: number;
  opensAt: string;
  closesAt: string;
  useMinutes: number;
  useBy: 'staff' | 'self' | 'web';
  timerMinutes: number;
  useUrl: string;
  branchIds: string[]; // empty = every branch, and those opened later
  answers: unknown;
}

export interface CouponChange {
  title?: string;
  titles?: Partial<Record<'en' | 'zh', string>>;
  imageUrl?: string;
  addSeats?: number;
  closesAt?: string;
  stopped?: boolean;
}

export interface InviteView {
  shop: string;
  roleName: string;
  branches: Branch[];
  main: boolean;
  expiresAt: string;
  member: boolean;
}

export interface AuthConfig {
  turnstileSiteKey: string;
  termsUrl: string;
  privacyUrl: string;
}

const shop = (ws: string) => `/vendor/shops/${encodeURIComponent(ws)}`;

export const vendor = {
  config: () => api<AuthConfig>('/auth/config'),
  sendCode: (phone: string) =>
    api<{ expiresIn: number; resendIn: number }>('/auth/otp', { method: 'POST', body: { phone, terms: true, offers: false } }),
  verify: (code: string, remember: boolean) => api<unknown>('/auth/verify', { method: 'POST', body: { code, remember } }),
  logout: () => api<unknown>('/auth/logout', { method: 'POST' }),
  human: (token: string) => api<{ validFor: number }>('/human', { method: 'POST', body: { token } }),
  me,
  overview: (ws: string, days: number) => api<Overview>(`${shop(ws)}/overview?days=${days}`),
  account: (ws: string, month: string) => api<Account>(`${shop(ws)}/account?month=${month}`),
  team: (ws: string) => api<Team>(`${shop(ws)}/team`),
  invite: (ws: string, role: string, branchIds: string[], note: string) =>
    api<{ id: string; token: string; expiresAt: string }>(`${shop(ws)}/invites`, { method: 'POST', body: { role, branchIds, note } }),
  revokeInvite: (ws: string, id: string) => api<unknown>(`${shop(ws)}/invites/${encodeURIComponent(id)}`, { method: 'DELETE' }),
  updateMember: (ws: string, user: string, role: string, branchIds: string[]) =>
    api<unknown>(`${shop(ws)}/members/${encodeURIComponent(user)}`, { method: 'PATCH', body: { role, branchIds } }),
  removeMember: (ws: string, user: string) => api<unknown>(`${shop(ws)}/members/${encodeURIComponent(user)}`, { method: 'DELETE' }),
  help: (ws: string) => api<{ branches: HelpBranch[]; notices: ShopNotice[]; visits: ActVisit[] }>(`${shop(ws)}/help`),
  branches: (ws: string) => api<{ hours: string; branches: OwnBranch[] }>(`${shop(ws)}/branches`),
  malls: (ws: string) => api<{ places: Mall[] }>(`${shop(ws)}/branches/options`),
  provinces: () => api<{ name: string; provinces: string[] }[]>('/provinces'),
  districts: (province: string) =>
    api<{ unit: string; districts: { name: string }[] }>(`/apply/options?province=${encodeURIComponent(province)}`),
  openBranch: (ws: string, b: NewBranch) => api<OwnBranch>(`${shop(ws)}/branches`, { method: 'POST', body: b }),
  changeBranch: (ws: string, id: string, b: { name?: string; hours?: string; paused?: boolean }) =>
    api<OwnBranch>(`${shop(ws)}/branches/${encodeURIComponent(id)}`, { method: 'PATCH', body: b }),
  coupons: (ws: string) => api<CouponList>(`${shop(ws)}/coupons`),
  saveCoupon: (ws: string, id: string, c: CouponInput) =>
    api<Coupon>(`${shop(ws)}/coupons${id ? `/${encodeURIComponent(id)}` : ''}`, { method: id ? 'PUT' : 'POST', body: c }),
  changeCoupon: (ws: string, id: string, c: CouponChange) =>
    api<Coupon>(`${shop(ws)}/coupons/${encodeURIComponent(id)}`, { method: 'PATCH', body: c }),
  uploadCouponPicture: (ws: string, data: string) => api<{ url: string }>(`${shop(ws)}/coupons/images`, { method: 'POST', body: { data } }),
  usage: (ws: string, days: number) => api<{ days: number; branches: UsageRow[] }>(`${shop(ws)}/usage?days=${days}`),
  page: (ws: string) => api<ShopPageData>(`${shop(ws)}/page`),
  savePage: (ws: string, p: ShopPageInput) => api<unknown>(`${shop(ws)}/page`, { method: 'PUT', body: p }),
  setVisibility: (ws: string, hidden: boolean) => api<unknown>(`${shop(ws)}/visibility`, { method: 'PUT', body: { private: hidden } }),
  uploadPicture: (ws: string, data: string) => api<{ url: string }>(`${shop(ws)}/images`, { method: 'POST', body: { data } }),
  logo: (ws: string) => api<{ data: string }>(`${shop(ws)}/logo`),
  actEnd: () => api<unknown>('/vendor/act/end', { method: 'POST' }),
  scan: (ws: string, code: string, branchId: string) => api<ScanResult>(`${shop(ws)}/scan`, { method: 'POST', body: { code, branchId } }),
  recent: (ws: string) => api<{ uses: RecentUse[]; undoMinutes: number }>(`${shop(ws)}/recent`),
  undoUse: (ws: string, claim: string) => api<unknown>(`${shop(ws)}/uses/${encodeURIComponent(claim)}/undo`, { method: 'POST' }),
  checkInvite: (token: string) => api<null>('/vendor/invites/check', { method: 'POST', body: { token } }),
  previewInvite: (token: string) => api<InviteView>('/vendor/invites/preview', { method: 'POST', body: { token } }),
  acceptInvite: (token: string) => api<{ shop: string; name: string }>('/vendor/invites/accept', { method: 'POST', body: { token } }),
};

export const can = (s: MyShop | undefined, p: Perm) => !!s?.permissions.includes(p);
