const API_URL = import.meta.env.VITE_API_URL ?? '';

export type Phase = 'draft' | 'upcoming' | 'open' | 'full' | 'closed';
export type Status = 'draft' | 'open' | 'closed';

// What customers read in another language; nothing = Thai. title is also the
// name of a shop, a branch, a place or a campaign.
export interface Translation {
  title?: string;
  description?: string;
  conditions?: string; // a coupon's
  imageUrl?: string;
}
export type I18n = Partial<Record<'en' | 'zh', Translation>>;

export interface Workspace {
  id: string;
  slug: string;
  name: string;
  redeemCode: string; // '' = not set yet
  i18n: I18n;
}

// A shop's page in the app, and the links and QR signs that lead to it.
export type LinkChannel = 'rich_menu' | 'facebook' | 'sign' | 'other';
export interface ShopLink {
  code: string;
  channel: LinkChannel;
  branchId: string; // a sign's; '' = the shop
  note: string; // '' = one of those every shop has
  url: string;
  opens: number; // last 30 days
  claims: number;
}
export interface ShopPageInput {
  logoUrl: string;
  coverUrl: string;
  about: string;
  i18n: I18n; // the introduction in other languages, as description
  lineOa: string;
}
export interface ShopPageData extends ShopPageInput {
  name: string;
  photoUrl: string; // the shopfront, shown while there is no cover
  private: boolean;
  nameUrl: string; // '' = no named link
  branches: { id: string; name: string }[];
  links: ShopLink[];
}

// A level on the Homepage while it lasts (Boost.tsx); null = normal.
export interface Boost {
  level: 1 | 2; // 1 recommended, 2 pinned
  until: string;
  by: string;
}
export type BoostKind = 'coupon' | 'series';
export interface Boosted extends Boost {
  kind: BoostKind;
  id: string; // coupon id or the campaign's name
  title: string;
  shop?: string;
  workspaceId?: string;
}
export interface Campaign {
  id: string;
  workspaceId: string;
  boost: Boost | null;
  workspaceName: string;
  title: string;
  description: string;
  conditions: string;
  imageUrl: string;
  i18n: I18n;
  capacity: number;
  granted: number;
  queued: number;
  opensAt: string;
  closesAt: string;
  status: Status;
  phase: Phase;
  createdAt: string;
  useMinutes: number | null; // to use it after claiming; null = until the campaign closes
  released: number; // claims not used in time: seats given back
  redeemed: number;
  codeMode: CodeMode;
  codePrefix: string;
  codeLength: number;
  sharedCode: string;
  codeDisplay: CodeDisplay;
  codesTotal: number; // codes in the pool (random / import)
  codesAssigned: number;
  showOnHome: boolean; // listed on the LIFF Homepage's automatic shelves
  category: string; // one of categories; '' = not set
  claimMode: ClaimMode;
  tags: string[]; // extra words the campaign is found by in LIFF search
  series: string; // แคมเปญ: the group it belongs to, across shops; '' = none
  provinces: string[]; // where it can be used; empty = everywhere
  byBranch: boolean; // seats per branch
  branches: CampaignBranch[]; // where it can be used; empty = not tied to branches
  useMode: UseMode;
  useUrl: string; // link | app: https, on an allowed domain; {code} becomes the customer's code
  confirmBy: ConfirmBy;
  timerMinutes: number; // a time from the customer's "use this coupon"; 0 = none
  timerEnd: TimerEnd; // what happens when it ends
}

// How the customer uses the coupon: shown at the shop (staff confirm), on the
// shop's website, or in the shop's app (an https Universal Link / App Link).
export type UseMode = 'qr' | 'link' | 'app';
// How staff confirm it at the counter: scan the QR on the phone or type the branch code | branch code only.
export type ConfirmBy = 'both' | 'code';
// When the time after "use this coupon" ends: stamped used | it has run out
// and the seat goes back to the coupon | run out, the seat does not go back.
export type TimerEnd = 'used' | 'expired' | 'expired_keep';

export interface LinkDomain {
  domain: string;
  addedBy: string;
  addedAt: string;
  coupons: number; // coupons linking there now
}

export interface CampaignBranch {
  id: string;
  name: string;
  place: string;
  quota: number | null; // null = shares the coupon's seats
  granted: number;
}

// queue: presses join a queue and the worker hands out seats in order (big drops).
// instant: the seat is handed out the moment the person presses.
export type ClaimMode = 'queue' | 'instant';

export type CodeMode = 'random' | 'shared' | 'import';
export type CodeDisplay = 'all' | 'qr' | 'barcode' | 'text';

export interface PoolCode {
  code: string;
  queueNo: number | null; // null = not handed out yet
  redeemed: boolean;
}

export type CouponState = 'ready' | 'used' | 'expired';

export interface Claim {
  id: string;
  queueNo: number;
  code: string; // coupon code (QR / barcode in LIFF)
  status: 'granted' | 'full' | 'rejected';
  name: string;
  phone: string;
  claimedAt: string;
  expiresAt: string;
  redeemedAt: string | null;
  usedProvince: string; // '' = not known
  branch: string; // chosen when claiming; '' = none
  usedBranch: string; // '' = not known
  usedHow: string; // how it was confirmed (see redeemHow.ts); '' = not known
  state?: CouponState; // granted claims only
  timedOut: boolean; // expired: not used in time after claiming
  usingUntil: string | null; // ready, and the customer tapped "use": its time runs until then
  seatKept: boolean; // timed out, and its seat does not go back to the coupon
}

export interface RedeemEvent {
  action: 'used' | 'unused' | 'started';
  actor: string;
  method: string; // see redeemHow.ts
  branch: string; // '' = none
  note: string;
  ip: string;
  createdAt: string;
}

export class ApiError extends Error {
  constructor(
    public status: number,
    public code: string,
    message: string,
    public ref = '', // the request's reference code: search it in the logs
  ) {
    // A fault on our side carries the code, so a screenshot is enough to trace it.
    super(status >= 500 && ref ? `${message} (รหัสอ้างอิง ${ref})` : message);
  }
}

// Signed-in state is an HttpOnly cookie set by the API: this code never sees
// it. A 401 from any call means "show the login page".
let onUnauthorized: () => void = () => {};
export const setUnauthorizedHandler = (fn: () => void) => {
  onUnauthorized = fn;
};

async function request<T>(method: string, path: string, body?: unknown, read?: (res: Response) => Promise<T>): Promise<T> {
  let res: Response;
  try {
    res = await fetch(`${API_URL}/v1/admin${path}`, {
      method,
      credentials: 'same-origin',
      // JSON on every change: the API refuses cookie-authenticated changes
      // without it (part of the cross-site request forgery guard).
      headers: method === 'GET' ? {} : { 'Content-Type': 'application/json' },
      body: method === 'GET' ? undefined : JSON.stringify(body ?? {}),
    });
  } catch {
    throw new ApiError(0, 'network', 'เชื่อมต่อ API ไม่ได้');
  }
  if (res.ok && read) return read(res);
  const data = await res.json().catch(() => null);
  if (!res.ok) {
    const err = new ApiError(
      res.status,
      data?.error ?? 'error',
      data?.message ?? `ผิดพลาด (${res.status})`,
      data?.ref ?? res.headers.get('X-Request-Id') ?? '',
    );
    if (res.status === 401 && !path.startsWith('/auth/')) onUnauthorized();
    throw err;
  }
  return data as T;
}

const call = request;

export type ShelfKind = 'manual' | 'open_now' | 'upcoming' | 'ending_soon' | 'newest' | 'popular' | 'for_you'
  | 'shops' | 'series_cards' | 'series' | 'category_cards' | 'category' | 'wallet';
export type BannerTarget = 'none' | 'coupon' | 'coupons' | 'series';

// Same ids as campaignCategories in the API.
export const categories: [string, string][] = [
  ['', '— ไม่ระบุ —'],
  ['food', 'อาหาร'],
  ['drink', 'เครื่องดื่ม / คาเฟ่'],
  ['dessert', 'ขนม / เบเกอรี่'],
  ['beauty', 'ความงาม / สปา'],
  ['fashion', 'แฟชั่น'],
  ['travel', 'ท่องเที่ยว / ที่พัก'],
  ['lifestyle', 'ไลฟ์สไตล์ / บันเทิง'],
  ['other', 'อื่นๆ'],
];

interface HomeItem {
  id: string;
  title: string;
  i18n: I18n;
  startsAt: string | null;
  endsAt: string | null;
  sort: number;
  active: boolean;
  views30: number; // people per day, summed over 30 days
  clicks30: number;
}
export interface HomeBanner extends HomeItem {
  imageUrl: string;
  target: BannerTarget;
  campaignId: string | null; // coupon
  campaignIds: string[]; // coupons, in order
  series: string; // series: the campaign's name
}
// A campaign's (series) picture and text. Not every campaign has a row: one
// typed in a coupon's form is only a name.
export interface SeriesInfo {
  name: string;
  imageUrl: string;
  description: string;
  i18n: I18n;
  boost?: Boost | null; // from the list only
}
// The "near me" campaign: its coupons come from the shops' branches.
export interface NearCampaign extends SeriesInfo {
  active: boolean;
  nearbyKm: number; // in no place: places this close show their coupons; 0 = off
  coupons: { id: string; places: string[]; hidden: boolean }[]; // those with a place
}
export const NEAR = '@near'; // stands for it where a campaign's name is kept
export interface HomeShelf extends HomeItem {
  kind: ShelfKind;
  maxItems: number;
  campaignIds: string[];
  series: string[]; // series_cards (none = all), series (one)
  category: string;
  buttons: HomeButton[] | null; // category_cards; null = one per category
}
export type HomeButtonTarget = 'category' | 'series' | 'coupon' | 'search';
export interface HomeButton {
  label: string; // '' = the category's name
  i18n?: I18n;
  icon: string; // one of the app's hand-drawn icons
  image: string; // a picture instead of the icon
  target: HomeButtonTarget;
  value: string; // category, campaign name, coupon id or words
}
export interface HomeStat {
  day: string; // YYYY-MM-DD, Thai time
  views: number;
  clicks: number;
}

export type SynonymKind = 'same' | 'related';
export interface SynonymGroup {
  id: string;
  words: string[];
  kind: SynonymKind; // same: names of one thing · related: goes together, ranks below
}
export interface SearchBrand {
  id: string;
  name: string;
  aliases: string[]; // other ways to write it: same thing
  sells: string[]; // what it offers: related
  category: string;
}
export interface Interpretation {
  // null from an API older than this page: the model named none
  keywords: string[] | null;
  brands?: string[];
  related: string[] | null;
  exclude?: string[];
  category: string;
  phase: string;
  intent?: string;
  soft?: string[];
  ambiguous?: { text: string; options: string[] }[];
}
export interface SearchInterp {
  query: string;
  result: Interpretation;
  times: number;
  clicked: number;
  claimed: number;
  model: string;
  version: string;
}
export interface SearchRefine {
  prev: string; // searched, found nothing
  next: string; // searched right after
  times: number;
  found: number; // of those, next found something
}
export interface SearchFunnel {
  searches: number;
  found: number;
  clicked: number;
  claimed: number;
}
export interface SearchHealth {
  day: string;
  searches: number;
  llmCalls: number;
  llmCached: number;
  llmFailed: number;
  llmLimited: number;
  llmBackup: number; // answered by a model behind the first
  llmTokens: number;
  searchP50: number; // ms
  searchP95: number;
  llmP50: number;
  llmP95: number;
}
export interface SearchStat {
  query: string;
  searches: number;
  zero: number; // searches that found nothing
  clicks: number;
}
export interface SearchAdminData {
  synonyms: SynonymGroup[];
  brands: SearchBrand[];
  interpretations: SearchInterp[];
  top: SearchStat[];
  zero: SearchStat[];
  refines: SearchRefine[];
  funnel: SearchFunnel;
  health: SearchHealth[]; // today, yesterday
  meaning: boolean; // search by meaning (embeddings) is on
  typhoon: boolean; // long texts are read by a language model
  llm: string; // which: host · model
}

export type AdminRole = string; // a role id; 'owner' is Super Admin

/** A permission, for the role editor. */
export interface PermDef {
  key: string;
  group: string;
  label: string;
  note?: string;
  superOnly?: boolean; // Super Admin only: cannot be given to another role
}
export interface RoleView {
  id: string;
  name: string;
  description: string;
  permissions: string[];
  builtin: boolean; // cannot be deleted
  locked: boolean; // Super Admin: has everything, cannot be changed
  users: number;
}
export interface RoleInput {
  name: string;
  description: string;
  permissions: string[];
  code: string;
}
export interface AdminUser {
  id: string;
  email: string;
  role: AdminRole;
  status: 'pending' | 'active' | 'disabled'; // pending: has not finished the setup link
  hasPassword: boolean;
  lastLoginAt: string | null;
  recoveryLeft: number;
  linkExpiresAt: string | null;
}
export interface SetupLink {
  email: string;
  token: string;
  expiresAt: string;
}

/** A customer (a phone number's wallet; in LINE and/or on the web), as the customer-care page shows them. */
export interface Customer {
  id: string;
  name: string;
  picture: string;
  phone: string; // masked
  lineId: string; // masked in search results, whole in the detail
  createdAt: string;
  blockedAt: string | null;
  deletedAt: string | null;
  coupons: number;
  used: number;
}
export interface CustomerClaim {
  claimId: string;
  workspaceId: string;
  campaignId: string;
  title: string;
  shopName: string;
  status: 'granted' | 'full' | 'rejected';
  state?: 'ready' | 'used' | 'expired';
  timedOut: boolean; // expired: not used in time after claiming
  code: string;
  useMode: UseMode;
  claimedAt: string;
  expiresAt: string;
  redeemedAt: string | null;
  usedAt: string; // branch
}
// A shop's team (Admin: Shops page, "ทีมร้าน"); people sign in on the shops' website.
export interface ShopBranchRef {
  id: string;
  name: string;
}
export interface ShopMember {
  userId: string;
  name: string;
  phone: string; // masked
  role: string;
  roleName: string;
  branches: ShopBranchRef[];
  joinedAt: string;
}
export interface ShopInvite {
  id: string;
  role: string;
  roleName: string;
  branches: ShopBranchRef[];
  note: string;
  createdAt: string;
  expiresAt: string;
}
export interface ShopTeam {
  members: ShopMember[];
  invites: ShopInvite[];
  roles: { id: string; name: string; description: string }[];
  branches: ShopBranchRef[];
  hasOwner: boolean;
}
/** Who the Admin checked before handing a shop to someone (all three for Owner Admin). */
export type OwnerCheck = 'request' | 'contact' | 'document';
export interface TeamChange {
  role: string;
  branchIds: string[];
  note?: string;
  reason: string;
  code: string;
  checks: OwnerCheck[];
}

export interface CustomerDetail extends Customer {
  phoneVerifiedAt: string | null;
  consentAt: string | null;
  offersAt: string | null;
  province: string;
  firstName: string;
  lastName: string;
  birthDate: string; // YYYY-MM-DD
  profileAt: string | null;
  lineFriend: boolean | null; // friend of the Official Account, when LINE last said; null = not known
  lastLoginAt: string | null;
  joinedVia: '' | 'line' | 'web'; // the first way in
  lineSeenAt: string | null; // last sign-in in LINE; null = never
  webSeenAt: string | null; // last sign-in on the web app; null = never
  sessions: number; // signed in on this many devices now
  otp: { cooldownLeft: number; sentToday: number; dailyLimit: number; changesToday: number; changeLimit: number; locked: boolean };
  claims: CustomerClaim[];
  actions: { action: string; actor: string; detail: Record<string, unknown>; createdAt: string }[];
  shops: { id: string; name: string; roleName: string; onlyOwner: boolean }[]; // shop teams they are in
}
export type CareAction = 'phone-reset' | 'block' | 'unblock' | 'delete';

/** How long a customer's sign-in lasts, and the consent links (owners). */
export interface SeoSettings {
  title: string;
  description: string;
  imageUrl: string; // '' = the app's own picture
  indexed: boolean; // search engines may list the site
  googleVerification: string;
}
export interface SeoView extends SeoSettings {
  siteUrl: string;
  updatedBy: string;
  updatedAt: string;
}
export interface LoginSettings {
  webIdleMinutes: number;
  webMaxDays: number;
  webShortMinutes: number;
  lineMaxDays: number;
  minAge: number; // 0 = no limit
  termsUrl: string;
  privacyUrl: string;
}
export interface LoginSettingsView extends LoginSettings {
  updatedBy: string;
  updatedAt: string;
  sms: { day: string; sent: number }[]; // the last 14 days, newest first
}

export interface Me {
  email: string;
  role: AdminRole | ''; // '' = signed in with the script token
  roleName?: string;
  permissions: string[]; // what this account may do; the API checks it again
  viaToken: boolean;
  recoveryCodesLeft?: number;
  imageUploads?: boolean; // the server stores uploaded pictures (R2)
}

/** Whether this account has permission p (the menu and buttons follow it; the API enforces it). */
export const can = (me: Pick<Me, 'permissions'>, p: string) => me.permissions?.includes(p) ?? false;

export const auth = {
  me: () => request<Me>('GET', '/auth/me'),
  login: (email: string, password: string) =>
    request<{ mfaToken: string; expiresIn: number }>('POST', '/auth/login', { email, password }),
  mfa: (mfaToken: string, code: string) =>
    request<{ email: string; recoveryCodesLeft: number }>('POST', '/auth/mfa', { mfaToken, code }),
  logout: () => request<{ ok: boolean }>('POST', '/auth/logout'),
  setupCheck: (token: string) => request<{ email: string; kind: 'full' | 'mfa'; minPassword: number }>('POST', '/auth/setup/check', { token }),
  setupStart: (token: string, password: string) =>
    request<{ email: string; secret: string; otpauthUri: string }>('POST', '/auth/setup/start', { token, password }),
  newRecovery: (code: string) => request<{ recoveryCodes: string[] }>('POST', '/auth/recovery', { code }),
  setupFinish: (token: string, code: string) =>
    request<{ email: string; recoveryCodes: string[] }>('POST', '/auth/setup/finish', { token, code }),
};

// A link that opens the executive dashboard on a TV (read only).
export interface ScreenLink {
  id: string;
  name: string;
  createdBy: string;
  createdAt: string;
  expiresAt: string;
  lastSeenAt: string | null;
}

// Where a search puts a coupon: pos from 1, 0 = not shown.
export interface WordPlace {
  pos: number;
  related: boolean; // under "ที่ใกล้เคียง"
}
export interface CouponWord extends WordPlace {
  word: string;
  tag: boolean; // added to this coupon
  searches: number; // 30 days, like the next two
  opened: number;
  claimed: number;
}
export interface ShopCoupon {
  id: string;
  shopId: string;
  shop: string; // only in allCoupons
  category: string;
  opensAt: string;
  title: string;
  imageUrl: string;
  phase: Phase;
  capacity: number;
  closesAt: string;
  tags: string[];
  searchable: boolean; // customers can find it now
  showOnHome: boolean;
  taken: number;
  used: number;
  waiting: number; // taken, can still be used
  soon: number; // of those, expiring within soonDays
  lapsed: number; // expired unused
  words: CouponWord[];
  series: string;
  provinces: string[]; // where it can be used; empty = everywhere
  // Coupons per province, where it is known.
  takenBy: Record<string, number>; // taken by customers who live there
  usedIn: Record<string, number>; // used there
}

export interface Region {
  name: string;
  provinces: string[];
}
export interface Place {
  id: string;
  name: string;
  province: string;
  tags: string[]; // besides the name and the province
  lat: number | null;
  lng: number | null;
  i18n: I18n;
  radius: number; // metres around it that count as being there
  kind: PlaceKind;
  areaId: string; // '' = by no known spot
  district: string; // '' = not known yet
  linkName: string; // kept from shops; '' = none yet. Saving '' leaves it as it is
}
export type PlaceKind = 'mall' | 'market' | 'store' | 'other';
export const placeKinds: [PlaceKind, string][] = [
  ['mall', 'ห้าง'],
  ['market', 'ตลาด'],
  ['store', 'ร้านเดี่ยวนอกห้าง'],
  ['other', 'ถนน ตึก หรืออื่นๆ'],
];

// Applications from the website, sluxpop.com/apply (SiteApplications.tsx).
export interface SiteApplication {
  id: string;
  ref: string; // AP-7K2MQD, what the applicant quotes
  status: 'new' | 'talking' | 'approved' | 'rejected';
  rev: number;
  role: 'shop' | 'partner' | 'company';
  kind: string;
  name: string;
  category: string;
  size: string;
  channel: string;
  profileUrl: string;
  province: string;
  where: string; // station, road and district: what customers would read; '' = in a mall, or not given
  place: string;
  nearPlace: boolean; // only near that place
  placeNew: boolean; // not in our list
  contactName: string;
  phone: string; // masked; "" = removed
  hasEmail: boolean;
  hasLine: boolean;
  samePhone: number;
  src: string;
  note: string;
  reviewedBy: string;
  reviewedAt: string | null;
  createdAt: string;
  invite: SiteInvite | null; // the latest link sent
}
export interface SiteInvite {
  expiresAt: string;
  by: string;
  claimedAt: string | null; // opened by an account
  usedAt: string | null; // the full form was sent
  shop: '' | 'pending' | 'changes' | 'approved' | 'rejected'; // that form's status
}
export interface SiteApplications {
  counts: Partial<Record<SiteApplication['status'], number>>;
  list: SiteApplication[];
  more: boolean;
}
export interface SiteApplicationChecks {
  samePhone: { ref: string; name: string; status: SiteApplication['status'] }[];
  ownerShops: number;
  similar: { name: string; place: string; metres: number | null }[];
}

// Shops joining (JoinDesk.tsx).
export interface Area {
  id: string;
  name: string;
  province: string;
  linkName: string;
  places: number;
  district: string; // '' = one from before districts
}
// The districts of a province and its railway stations: built in (httpapi/geo).
export interface ProvinceDetail {
  province: string;
  unit: string; // เขต | อำเภอ
  town: string; // the district customers call "ในเมือง…"
  districts: { name: string; tambons: string[] }[];
  stations: { id: string; title: string }[];
}
export interface Application {
  id: string;
  status: 'pending' | 'changes' | 'approved' | 'rejected';
  rev: number; // times it was sent; approving names the one that was read
  note: string;
  submittedAt: string;
  shopName: string;
  linkName: string;
  category: string;
  inPlace: boolean; // in a mall or market
  placeId: string;
  placeOther: string; // one not in our list
  placeName: string;
  floor: string;
  areaId: string;
  areaOther: string;
  areaName: string;
  where: string; // what customers read: stations, a spot, a district, or the mall
  nearPlace: boolean; // on the street, near placeId
  province: string;
  district: string;
  tambon: string;
  stations: string[]; // ids
  lat: number | null;
  lng: number | null;
  photoUrl: string; // its shopfront or logo
  coverUrl: string; // '' = none
  hours: string;
  contactName: string;
  lineOa: string;
  customerId: string;
  phone: string; // masked
  shopId: string; // once approved
  reviewedBy: string;
  reviewedAt: string | null;
}
export interface LinkCheck {
  state: 'free' | 'bad' | 'special' | 'brand' | 'taken' | '';
  message: string;
  warn?: string[]; // malls' and brands' names inside it
}
export interface ApplicationChecks {
  linkName: string; // one to give it, from its name; '' = none to be made
  ownerShops: number;
  similar: { name: string; place: string; metres: number | null }[];
  stations: { id: string; title: string; district: string; metres: number }[]; // within 1 km, and those it named
  site: { ref: string; samePhone: boolean | null } | null; // the website's form it began with
  trial: { days: number; cap: number }; // what it gets for free once approved
}
// A shop in its free time, or past it (Trials.tsx).
export interface Trial {
  shopId: string;
  shop: string;
  startedAt: string | null; // approved
  lastDay: string | null; // 2027-02-04; null = no time limit
  daysLeft: number | null; // after today; 0 = today is the last, -1 = over
  cap: number | null;
  taken: number;
  state: 'running' | 'soon' | 'ended';
  offeredAt: string | null;
  days: number; // days of use the advice rests on; 0 = no claims yet
  claimed: number;
  used: number;
  monthly: number; // claims a month at this pace
  plan: { name: string; price: number; quota: number; total: number } | null; // null = bigger than any
}
// Badges shops earn (Badges.tsx). In the order that decides which one shows.
export type BadgeKind = 'top' | 'hot' | 'area' | 'love' | 'people' | 'new';
export interface BadgeShop {
  id: string;
  name: string;
  out: '' | 'sample' | 'private'; // takes no part
  category: string;
  ever: number; // people whose use staff confirmed, each once
  lastMonth: number;
  thisMonth: number;
  days90: number;
  back90: number; // of those, came on more than one day
  badges: { kind: BadgeKind; got: boolean; note: string }[];
  front: '' | BadgeKind; // the one that shows where there is room for one
  used: string; // '500+': what its badge for people says; '' = under 100
}
export interface BadgeView {
  at: string;
  month: string; // 2026-11: the month the rankings are of
  needShops: number;
  demo: boolean; // the sample shops, among themselves
  shops: BadgeShop[];
  groups: { kind: 'category' | 'area'; id: string; name: string; shops: number; got: string[] }[];
}
export type SpecialKind = 'area' | 'place' | 'brand' | 'system' | 'rude';
export const linkKinds: [SpecialKind | 'shop', string][] = [
  ['shop', 'ร้าน'],
  ['area', 'จุดที่คนรู้จัก'],
  ['place', 'ห้างหรือตลาด'],
  ['brand', 'แบรนด์'],
  ['system', 'คำของระบบ'],
  ['rude', 'คำไม่เหมาะสม'],
];
export interface LinkName {
  name: string;
  kind: SpecialKind | 'shop';
  current: boolean; // false: a shop's earlier name
  note: string;
  owner: string; // the shop, area or place; '' = only reserved
  shopId: string;
  addedBy: string;
  at: string;
}
export interface Branch {
  id: string;
  workspaceId: string;
  placeId: string;
  name: string;
  i18n: I18n;
  redeemCode: string; // staff type it on the customer's phone: it says where
  taken: number; // claimed for this branch (seats per branch only)
  used: number; // used here
}
export interface BranchesData {
  places: Place[];
  branches: Branch[];
  tags: { tag: string; people: number; agreed: number }[]; // agreed: want offers over LINE
}
export interface CustomerProvinces {
  customers: number; // with a verified phone
  agreed: number; // of those, want offers over LINE, whether or not they told a province
  provinces: { province: string; people: number; agreed: number }[]; // agreed: want offers over LINE
}
// The app's own texts (menus, buttons, messages) in other languages.
export type TextLang = 'th' | 'en' | 'zh';
export interface AppText {
  thai: string; // as it stands in the code: names the text, also once the Thai is changed
  section: string;
  note: string;
  legal: boolean;
  ours: Record<TextLang, string>; // as the app was built
  changed: Partial<Record<TextLang, string>>; // shown instead
}
export interface TextsReport {
  dryRun: boolean;
  ready: number; // saved, or would be
  same: number;
  changes: {
    where: string; // sheet and row
    thai: string;
    lang: TextLang;
    was: string;
    text: string;
    error: string; // why it is left out
    long: boolean; // may not fit
    legal: boolean;
  }[];
  comments: { where: string; thai: string; text: string }[];
}
export interface MissedWord {
  word: string;
  searches: number;
  nobody: boolean; // no shop has a coupon for it
  campaignId: string; // the shop's closest coupon; '' = none is close
}
export interface ShopCouponsData {
  soonDays: number;
  maxTags: number;
  coupons: ShopCoupon[];
  missed: MissedWord[];
}
// Searched, but no shop has a coupon for it now.
export interface WantedCoupon {
  word: string;
  searches: number;
  was: number; // in the period before
  last: string; // YYYY-MM-DD
  brands: string[];
  related: { id: string; title: string; shop: string }[]; // shown instead
  next: string[]; // searched right after
}
export interface TriedWord {
  word: string; // as it would be saved
  searchable: boolean;
  before: WordPlace;
  after: WordPlace;
  top: { id: string; title: string; shop: string }[];
}

// One part of the platform, as it was just found.
export interface SystemPart {
  name: string;
  state: 'ok' | 'warn' | 'down' | 'off';
  text: string;
  todo?: string;
}
export interface OTPLimits {
  hour: number;
  day: number;
  month: number;
}
export interface OTPBudget {
  rows: { span: keyof OTPLimits; limit: number; used: number; left: number }[];
  limits: OTPLimits;
  alerts: number[];
  changedBy: string; // '' = the values in .env
  changedAt: string | null;
}

export interface SystemStatus {
  at: string;
  parts: SystemPart[];
}
// The switch that stops every new claim.
export interface ClaimsPause {
  paused: boolean;
  reason: string;
  changedBy: string;
  changedAt: string;
}

// What a JSON file of coupons makes, or would make (dryRun).
export interface ImportRow {
  title: string;
  campaign: string; // the group it goes to; '' = none
  shop: string;
  seats: number;
  opensAt: string; // '' = could not be read
  closesAt: string;
  branches: string[];
  creates: string[]; // shop, places and branches made for it
  errors: string[];
  warnings: string[];
  notes: string[]; // what the AI could not find in the document
  duplicate: boolean; // there is one like it: left out
  id: string;
}
export interface ImportReport {
  dryRun: boolean;
  ok: boolean;
  created: number; // dryRun: would be
  errors: string[]; // about the places
  coupons: ImportRow[];
}

export const api = {
  regions: async (): Promise<Region[]> => {
    const res = await fetch(`${API_URL}/v1/provinces`); // the same list the customers' app uses
    if (!res.ok) throw new Error(`provinces: ${res.status}`);
    return res.json();
  },
  provinceDetail: async (province: string): Promise<ProvinceDetail> => {
    const res = await fetch(`${API_URL}/v1/apply/options?province=${encodeURIComponent(province)}`); // the same list shops choose from
    if (!res.ok) throw new Error(`province: ${res.status}`);
    return res.json();
  },
  customerProvinces: () => call<CustomerProvinces>('GET', '/provinces'),
  branches: () => call<BranchesData>('GET', '/branches'),
  // id null = create
  savePlace: (id: string | null, body: Omit<Place, 'id'>) => call<Place>(id ? 'PATCH' : 'POST', id ? `/places/${id}` : '/places', body),
  trials: () => call<Trial[]>('GET', '/shops/trials'),
  badges: (demo: boolean) => call<BadgeView>('GET', `/shops/badges${demo ? '?demo=1' : ''}`),
  applications: () => call<Application[]>('GET', '/shops/applications'),
  applicationsWaiting: () => call<{ waiting: number; shops: number; site: number }>('GET', '/shops/applications/waiting'),
  siteApplications: (f: { status: string; role: string; q: string }) => call<SiteApplications>('GET', `/site-applications?${new URLSearchParams(f)}`),
  siteApplicationChecks: (id: string) => call<SiteApplicationChecks>('GET', `/site-applications/${id}/checks`),
  siteApplicationContact: (id: string) => call<{ phone: string; email: string; lineId: string }>('GET', `/site-applications/${id}/contact`),
  inviteSiteApplication: (id: string) => call<{ token: string; invite: SiteInvite }>('POST', `/site-applications/${id}/invite`),
  saveSiteApplication: (id: string, body: { rev: number; status: SiteApplication['status']; note: string }) =>
    call<{ ok: boolean }>('POST', `/site-applications/${id}`, body),
  applicationChecks: (id: string, at?: { lat: number; lng: number } | null) =>
    call<ApplicationChecks>('GET', `/shops/applications/${id}/checks${at ? `?lat=${at.lat}&lng=${at.lng}` : ''}`),
  replyApplication: (id: string, body: { rev: number; status: 'changes' | 'rejected'; note: string }) =>
    call<{ ok: boolean }>('POST', `/shops/applications/${id}/reply`, body),
  approveApplication: (
    id: string,
    body: {
      rev: number;
      placeId: string;
      province: string;
      district: string;
      areaId: string;
      lat: number | null; // the pin; null = the shop's own
      lng: number | null;
      branchName: string;
      linkName: string;
      brandProven: boolean;
    },
  ) => call<{ shopId: string }>('POST', `/shops/applications/${id}/approve`, body),
  areas: () => call<Area[]>('GET', '/areas'),
  saveArea: (id: string | null, body: Pick<Area, 'name' | 'province' | 'district' | 'linkName'>) =>
    call<Area>(id ? 'PATCH' : 'POST', id ? `/areas/${id}` : '/areas', body),
  deleteArea: (id: string) => call<{ ok: boolean }>('DELETE', `/areas/${id}`),
  linkNames: () => call<LinkName[]>('GET', '/link-names'),
  addLinkName: (body: { name: string; kind: SpecialKind; note: string }) => call<LinkName>('POST', '/link-names', body),
  deleteLinkName: (name: string) => call<{ ok: boolean }>('DELETE', `/link-names/${encodeURIComponent(name)}`),
  checkLinkName: (name: string, shop: string) =>
    call<LinkCheck>('GET', `/link-names/check?name=${encodeURIComponent(name)}&shop=${encodeURIComponent(shop)}`),
  setShopLink: (ws: string, name: string, brandProven: boolean) =>
    call<{ ok: boolean }>('PUT', `/workspaces/${ws}/link-name`, { name, brandProven }),
  deletePlace: (id: string) => call<{ ok: boolean }>('DELETE', `/places/${id}`),
  saveBranch: (ws: string, id: string | null, body: Pick<Branch, 'name' | 'placeId' | 'redeemCode' | 'i18n'>) =>
    call<Branch>(id ? 'PATCH' : 'POST', `/workspaces/${ws}/branches${id ? `/${id}` : ''}`, body),
  deleteBranch: (ws: string, id: string) => call<{ ok: boolean }>('DELETE', `/workspaces/${ws}/branches/${id}`),
  shopTeam: (ws: string) => call<ShopTeam>('GET', `/workspaces/${ws}/team`),
  shopInvite: (ws: string, c: TeamChange) => call<{ id: string; link: string; expiresAt: string }>('POST', `/workspaces/${ws}/team/invites`, c),
  shopRevokeInvite: (ws: string, id: string) => call<{ ok: boolean }>('POST', `/workspaces/${ws}/team/invites/${id}/revoke`, {}),
  shopPage: (ws: string) => call<ShopPageData>('GET', `/workspaces/${ws}/page`),
  saveShopPage: (ws: string, body: ShopPageInput) => call<{ ok: boolean }>('PUT', `/workspaces/${ws}/page`, body),
  setShopVisibility: (ws: string, hidden: boolean) => call<{ ok: boolean }>('PUT', `/workspaces/${ws}/visibility`, { private: hidden }),
  shopLogo: (ws: string) => call<{ data: string }>('GET', `/workspaces/${ws}/logo`),
  addShopLink: (ws: string, body: { channel: LinkChannel; branchId: string; note: string }) => call<{ code: string }>('POST', `/workspaces/${ws}/links`, body),
  closeShopLink: (ws: string, code: string, renew: boolean) => call<{ code: string }>('POST', `/workspaces/${ws}/links/${code}/close`, { renew }),
  shopHelp: (ws: string) => call<ShopHelp>('GET', `/workspaces/${ws}/help`),
  actAs: (ws: string, body: { role: string; branchId: string; reason: string }) => call<{ link: string; endsAt: string }>('POST', `/workspaces/${ws}/act-as`, body),
  resetBranchCode: (ws: string, id: string, body: { reason: string; note: string }) => call<{ redeemCode: string }>('POST', `/workspaces/${ws}/branches/${id}/reset-code`, body),
  pauseBranch: (ws: string, id: string, body: { paused: boolean; note: string }) => call<{ paused: boolean }>('POST', `/workspaces/${ws}/branches/${id}/pause`, body),
  usage: (days: number) => call<Usage>('GET', `/usage?days=${days}`),
  closeReview: (body: { workspaceId: string; branchId: string; kind: string; note: string }) => call<{ id: string }>('POST', '/usage/reviews', body),
  shopUpdateMember: (ws: string, user: string, c: TeamChange) => call<{ ok: boolean }>('PATCH', `/workspaces/${ws}/team/${user}`, c),
  shopRemoveMember: (ws: string, user: string, reason: string, code: string) =>
    call<{ ok: boolean }>('POST', `/workspaces/${ws}/team/${user}/remove`, { reason, code }),
  shopCoupons: (ws: string, all: boolean) => call<ShopCouponsData>('GET', `/workspaces/${ws}/coupons${all ? '?all=1' : ''}`),
  allCoupons: () => call<{ soonDays: number; coupons: ShopCoupon[] }>('GET', '/coupons'),
  wanted: (days: number) => call<WantedCoupon[]>('GET', `/search/wanted?days=${days}`),
  tryWord: (ws: string, id: string, word: string) =>
    call<TriedWord>('GET', `/workspaces/${ws}/campaigns/${id}/word?q=${encodeURIComponent(word)}`),
  changeWord: (ws: string, id: string, word: string, remove: boolean) =>
    call<{ tags: string[] }>('POST', `/workspaces/${ws}/campaigns/${id}/words`, { word, remove }),
  system: () => call<SystemStatus>('GET', '/system'),
  claimsPause: () => call<ClaimsPause>('GET', '/system/claims'),
  otpBudget: () => call<OTPBudget>('GET', '/system/otp-budget'),
  setOTPBudget: (limits: OTPLimits, reason: string, code: string) => call<OTPBudget>('PUT', '/system/otp-budget', { ...limits, reason, code }),
  linkDomains: () => call<LinkDomain[]>('GET', '/link-domains'),
  setLinkDomains: (domains: string[]) => call<LinkDomain[]>('PUT', '/link-domains', { domains }),
  setClaimsPause: (paused: boolean, reason: string, code: string) => call<ClaimsPause>('PUT', '/system/claims', { paused, reason, code }),
  users: () => call<AdminUser[]>('GET', '/users'),
  roles: () => call<{ roles: RoleView[]; permissions: PermDef[] }>('GET', '/roles'),
  createRole: (body: RoleInput) => call<{ id: string }>('POST', '/roles', body),
  updateRole: (id: string, body: RoleInput) => call<{ ok: boolean }>('PATCH', `/roles/${id}`, body),
  deleteRole: (id: string, code: string) => call<{ ok: boolean }>('POST', `/roles/${id}/delete`, { code }),
  inviteUser: (email: string, role: AdminRole, code: string) => call<SetupLink>('POST', '/users', { email, role, code }),
  resetUser: (id: string, kind: 'mfa' | 'full', code: string) => call<SetupLink>('POST', `/users/${id}/reset`, { kind, code }),
  updateUser: (id: string, body: { role?: AdminRole; disabled?: boolean; code: string }) =>
    call<{ ok: boolean }>('PATCH', `/users/${id}`, body),
  screens: () => request<ScreenLink[]>('GET', '/screens'),
  createScreen: (name: string) => request<{ token: string }>('POST', '/screens', { name }),
  revokeScreen: (id: string) => request<{ ok: boolean }>('DELETE', `/screens/${id}`),
  workspaces: () => call<Workspace[]>('GET', '/workspaces'),
  campaigns: () => call<Campaign[]>('GET', '/campaigns'),
  texts: () => call<AppText[]>('GET', '/texts'),
  saveText: (body: { thai: string } & Record<TextLang, string>) => call<{ ok: boolean }>('PUT', '/texts', body),
  importTexts: (data: string, dryRun: boolean) => call<TextsReport>('POST', '/texts/import', { dryRun, data }),
  exportTexts: () => request<Blob>('GET', '/texts/export', undefined, (res) => res.blob()),
  importCoupons: (file: unknown, dryRun: boolean) => call<ImportReport>('POST', '/coupons/import', { dryRun, file }),
  create: (body: Record<string, unknown>) => call<{ id: string; workspaceId: string }>('POST', '/campaigns', body),
  update: (c: Pick<Campaign, 'id' | 'workspaceId'>, body: Record<string, unknown>) =>
    call<Campaign>('PATCH', `/workspaces/${c.workspaceId}/campaigns/${c.id}`, body),
  claims: (c: Pick<Campaign, 'id' | 'workspaceId'>, status: string) =>
    call<Claim[]>('GET', `/workspaces/${c.workspaceId}/campaigns/${c.id}/claims?status=${encodeURIComponent(status)}`),
  createWorkspace: (slug: string, name: string) => call<Workspace>('POST', '/workspaces', { slug, name }),
  updateWorkspace: (id: string, body: { redeemCode?: string; i18n?: I18n; claimCap?: number; noCap?: boolean; trialLastDay?: string; trialOffered?: boolean }) => call<Workspace>('PATCH', `/workspaces/${id}`, body),
  setRedeemed: (workspaceId: string, claimId: string, used: boolean, note: string) =>
    call<Claim>('POST', `/workspaces/${workspaceId}/claims/${claimId}/redeem`, { used, note }),
  codes: (c: Pick<Campaign, 'id' | 'workspaceId'>) =>
    call<PoolCode[]>('GET', `/workspaces/${c.workspaceId}/campaigns/${c.id}/codes`),
  customers: (q: string) =>
    call<{ customers: Customer[]; more: boolean; by: 'phone' | 'line' | 'name' }>('GET', `/customers?q=${encodeURIComponent(q)}`),
  customer: (id: string) => call<CustomerDetail>('GET', `/customers/${id}`),
  customerPhone: (id: string) => call<{ phone: string }>('GET', `/customers/${id}/phone`),
  customerOTPUnlock: (id: string) => call<CustomerDetail>('POST', `/customers/${id}/otp-unlock`, {}),
  customerLogout: (id: string) => call<CustomerDetail>('POST', `/customers/${id}/logout`, {}),
  seo: () => call<SeoView>('GET', '/seo'),
  saveSeo: (s: SeoSettings) => call<SeoView>('PUT', '/seo', s),
  loginSettings: () => call<LoginSettingsView>('GET', '/login'),
  saveLoginSettings: (s: LoginSettings) => call<LoginSettingsView>('PUT', '/login', s),
  customerAction: (id: string, action: CareAction, code: string, reason: string) =>
    action === 'block' || action === 'unblock'
      ? call<CustomerDetail>('POST', `/customers/${id}/block`, { blocked: action === 'block', code, reason })
      : call<CustomerDetail>('POST', `/customers/${id}/${action}`, { code, reason }),
  customerBirthDate: (id: string, birthDate: string, code: string, reason: string) =>
    call<CustomerDetail>('POST', `/customers/${id}/birth-date`, { birthDate, code, reason }),
  customerRestore: (id: string, claimId: string, code: string, reason: string) =>
    call<CustomerDetail>('POST', `/customers/${id}/claims/${claimId}/restore`, { code, reason }),
  reports: () => call<{ reports: Report[]; mailReady: boolean }>('GET', '/reports'),
  reportOptions: () => call<{ shops: ReportOption[]; campaigns: ReportOption[] }>('GET', '/reports/options'),
  reportPreview: (r: ReportInput) => call<{ html: string; subject: string; period: string }>('POST', '/reports/preview', r),
  reportSave: (id: string | null, r: ReportInput) => call<Report>(id ? 'PUT' : 'POST', id ? `/reports/${id}` : '/reports', r),
  reportDelete: (id: string) => call<{ ok: boolean }>('DELETE', `/reports/${id}`),
  reportSends: (id: string) => call<{ sends: ReportSend[] }>('GET', `/reports/${id}/sends`),
  reportTest: (id: string) => call<{ to: string }>('POST', `/reports/${id}/test`, {}),
  redeemEvents: (workspaceId: string, claimId: string) =>
    call<RedeemEvent[]>('GET', `/workspaces/${workspaceId}/claims/${claimId}/events`),
  home: () => call<{ banners: HomeBanner[]; shelves: HomeShelf[] }>('GET', '/home'),
  // id null = create
  homeBanner: (id: string | null, body: Record<string, unknown>) =>
    call<{ id: string }>(id ? 'PATCH' : 'POST', id ? `/home/banners/${id}` : '/home/banners', body),
  homeShelf: (id: string | null, body: Record<string, unknown>) =>
    call<{ id: string }>(id ? 'PATCH' : 'POST', id ? `/home/shelves/${id}` : '/home/shelves', body),
  series: () => call<SeriesInfo[]>('GET', '/series'),
  boosts: () => call<{ items: Boosted[]; maxPinned: number; maxDays: number }>('GET', '/boosts'),
  setBoost: (body: { kind: BoostKind; id: string; workspaceId?: string; level: number; until: string | null }) =>
    call<{ ok: boolean }>('PUT', '/boosts', body),
  // was '' = a new campaign
  saveSeries: (was: string, body: SeriesInfo & { add: string[]; remove: string[] }) =>
    call<{ ok: boolean }>(was ? 'PUT' : 'POST', '/series', { ...body, was }),
  near: () => call<NearCampaign>('GET', '/near'),
  saveNear: (body: SeriesInfo & { active: boolean; nearbyKm: number; hide: string[]; show: string[] }) => call<{ ok: boolean }>('PUT', '/near', body),
  deleteSeries: (name: string) => call<{ ok: boolean }>('DELETE', `/series?name=${encodeURIComponent(name)}`),
  homeDelete: (kind: 'banners' | 'shelves', id: string) => call<{ ok: boolean }>('DELETE', `/home/${kind}/${id}`),
  homeOrder: (kind: 'banners' | 'shelves', ids: string[]) => call<{ ok: boolean }>('PUT', `/home/${kind}/order`, { ids }),
  uploadImage: (data: string) => call<{ url: string; width: number; height: number }>('POST', '/images', { data }),
  search: () => call<SearchAdminData>('GET', '/search'),
  saveSynonyms: (id: string | null, words: string[], kind: SynonymKind) =>
    call<SynonymGroup>(id ? 'PATCH' : 'POST', id ? `/search/synonyms/${id}` : '/search/synonyms', { words, kind }),
  deleteSynonyms: (id: string) => call<{ ok: boolean }>('DELETE', `/search/synonyms/${id}`),
  saveBrand: (b: Omit<SearchBrand, 'id'> & { id: string | null }) =>
    call<SearchBrand>(b.id ? 'PATCH' : 'POST', b.id ? `/search/brands/${b.id}` : '/search/brands', b),
  deleteBrand: (id: string) => call<{ ok: boolean }>('DELETE', `/search/brands/${id}`),
  markInterpretation: (query: string, status: 'promoted' | 'dismissed') =>
    call<{ ok: boolean }>('PATCH', '/search/interpretations', { query, status }),
  homeStats: (id: string, days: number) => call<HomeStat[]>('GET', `/home/stats/${id}?days=${days}`),
};

const LIFF_ID = import.meta.env.VITE_LIFF_ID ?? '';

function appLink(query: string): string {
  if (LIFF_ID) return `https://miniapp.line.me/${LIFF_ID}?${query}`;
  // Local / no LIFF ID: open the LIFF site directly (admin.x -> liff.x).
  return `${location.origin.replace('//admin', '//liff').replace(':5174', ':5173')}/?${query}`;
}
const WEB_URL =
  import.meta.env.VITE_APP_URL || location.origin.replace('//admin', '//app').replace(':5174', ':5173');
/**
 * The full form, for one shop, once. On the web, not in LINE: a shop can fill
 * it in on any phone or computer. From a LINE chat, openExternalBrowser makes
 * LINE hand it to the phone's own browser.
 */
export const shopInviteLink = (token: string) =>
  `${WEB_URL}/?shop=${encodeURIComponent(token)}&openExternalBrowser=1`;
/** The website's short form, where everyone starts. */
export const siteApplyLink = () => `${import.meta.env.VITE_SITE_URL || 'https://sluxpop.com'}/apply/`;
/** Where a shop's owner sees its use and its plan. */
export const accountLink = () => import.meta.env.VITE_ACCOUNT_URL || location.origin.replace('//admin', '//account').replace(':5174', ':5177');
export const campaignLink = (id: string) => appLink(`c=${id}`);
/** Straight to a campaign's page, or to "near me": for a rich menu or a message. */
export const seriesLink = (name: string) => appLink(name === NEAR ? 'near=1' : `s=${encodeURIComponent(name)}`);

// Admin, รายงานทางอีเมล (admin_reports.go, internal/reports).
export type ReportGroupBy = '' | 'shop' | 'campaign' | 'category' | 'source' | 'day' | 'branch' | 'province';
export type ReportMetric = 'views' | 'claims' | 'used' | 'rate';
export type ReportEvery = 'day' | 'week' | 'month';
export interface ReportSpec {
  shops: string[];
  campaigns: string[];
  categories: string[];
  sources: string[];
  groupBy: ReportGroupBy;
  metrics: ReportMetric[];
  top: number;
  compare: boolean;
  opens: boolean;
  searches: boolean;
  watch: boolean;
}
export interface ReportInput {
  name: string;
  spec: ReportSpec;
  every: ReportEvery;
  weekday: number; // 1 = Monday
  monthday: number;
  hour: number; // Thai time
  recipients: string[];
  enabled: boolean;
}
export interface ReportSend {
  at: string;
  from: string;
  to: string;
  recipients: string[];
  test: boolean;
  ok: boolean;
  error: string;
}
export interface Report extends ReportInput {
  id: string;
  nextAt: string | null;
  createdBy: string;
  updatedBy: string;
  updatedAt: string;
  last?: ReportSend | null;
}
export interface ReportOption {
  id: string;
  name: string;
  shop?: string;
  shopId?: string;
  category?: string;
  ended?: boolean;
}

// Helping a shop (part 5): its branches, what it was told, Admin visits.
export interface ShopHelp {
  branches: { id: string; name: string; paused: boolean; pausedNote: string }[];
  notices: { id: string; kind: string; branchId: string; title: string; body: string; byAdmin: string; createdAt: string }[];
  visits: { id: string; admin: string; role: string; branch: string; reason: string; startedAt: string; endsAt: string; endedAt: string | null; actions: string[] }[];
}

// How coupons were confirmed per branch, and checks worth a look (part 4).
export interface UsageRow {
  workspaceId: string;
  shop: string;
  branchId: string; // "" = not tied to a branch
  branch: string;
  used: number;
  methods: Record<string, number>;
  undone: number;
  timedOut: number;
}
export interface UsageCheck {
  workspaceId: string;
  shop: string;
  branchId: string;
  branch: string;
  kind: string;
  title: string;
  detail: string;
}
export interface UsageReview {
  id: string;
  workspaceId: string;
  shop: string;
  branchId: string;
  branch: string;
  kind: string;
  note: string;
  closedBy: string;
  closedAt: string;
}
export interface Usage {
  days: number;
  branches: UsageRow[];
  checks: UsageCheck[];
  reviews: UsageReview[];
}
