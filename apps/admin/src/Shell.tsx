// The console's frame: the menu on the left (a drawer on small screens) and the page beside it.
import { useEffect, useState, type MouseEvent, type ReactNode } from 'react';

export type Section = 'overview' | 'screens' | 'groups' | 'campaigns' | 'coupons' | 'shops' | 'places' | 'join' | 'trials' | 'badges' | 'usage' | 'home' | 'search' | 'texts' | 'seo' | 'customers' | 'login' | 'reports' | 'system' | 'users' | 'roles' | 'account';

const ICON: Record<Section | 'menu' | 'out', string> = {
  overview: 'M4 4h7v9H4zM13 4h7v5h-7zM13 11h7v9h-7zM4 15h7v5H4z',
  screens: 'M3 5h18v12H3zM8 21h8M12 17v4',
  groups: 'M4 10v4l11 5V5zM15 9.5a3 3 0 0 1 0 5M7 15.5V20h3v-3.2', // campaigns: coupons that belong together
  campaigns: 'M4 20l1-4L16 5l3 3L8 19zM13.5 7.5l3 3M13 20h7', // one coupon is a "campaign" in the code
  coupons: 'M3 6h18v4a2 2 0 0 0 0 4v4H3v-4a2 2 0 0 0 0-4zM14 6v2.5M14 11v2M14 15.5V18',
  shops: 'M4 10v10h16V10M3 10l2-6h14l2 6zM9.5 20v-6h5v6',
  places: 'M12 21s-7-6.2-7-11.5a7 7 0 0 1 14 0C19 14.8 12 21 12 21zM12 7a2.5 2.5 0 1 0 .01 0Z', // a map pin
  join: 'M4 10v10h9M4 10l2-6h12l2 6zM18 13v8M14 17h8', // a shop, and one more
  trials: 'M12 4a8 8 0 1 0 .01 0ZM12 8v4.5l3 2M9 2h6', // time running
  badges: 'M12 3a6 6 0 1 0 .01 0ZM8.5 13.8 7 21l5-2.6L17 21l-1.5-7.2', // a rosette
  usage: 'M4 20V10M10 20V4M16 20v-6M14 9a3 3 0 1 0 .01 0ZM16.2 11.2 20 15', // bars, looked at closely
  home: 'M7 2.5h10v19H7zM7 8h10M9.5 11.5h5M9.5 14.5h5',
  search: 'M10.5 4a6.5 6.5 0 1 0 .01 0ZM15.3 15.3 20.5 20.5',
  texts: 'M3 6h10M8 3v3M11 6c-1 4-4 7-8 8M5 9c1.5 3 4 4.5 6.5 5M12 21l4.5-11L21 21M13.7 17h5.6',
  seo: 'M12 3a9 9 0 1 0 .01 0ZM3 12h18M12 3c-5 5.5-5 12.5 0 18M12 3c5 5.5 5 12.5 0 18', // the web
  reports: 'M4 6h16v12H4zM4 7l8 6 8-6',
  customers: 'M10 4a3.5 3.5 0 1 0 .01 0ZM3.5 20a6.5 6.5 0 0 1 10-5.5M16.5 12.5a3 3 0 1 0 .01 0ZM18.8 16.8 21 19',
  login: 'M6 11h12v9H6zM8.5 11V8a3.5 3.5 0 0 1 7 0v3M12 15v2', // a padlock
  system: 'M2.5 12h4.5l2.5-7 5 14 2.5-7h4.5',
  roles: 'M12 3l7 3v5c0 4.5-3 8-7 10-4-2-7-5.5-7-10V6zM9 12l2 2 4-4', // a shield
  users: 'M9 4a3.5 3.5 0 1 0 .01 0ZM2.5 20a6.5 6.5 0 0 1 13 0M16 4.5a3.5 3.5 0 0 1 0 6.5M18 14a6.5 6.5 0 0 1 3.5 6',
  account: 'M12 4a4 4 0 1 0 .01 0ZM4.5 20.5a7.5 7.5 0 0 1 15 0',
  menu: 'M4 7h16M4 12h16M4 17h16',
  out: 'M14 4H5v16h9M10 12h11M17 8l4 4-4 4',
};
const Icon = ({ k }: { k: keyof typeof ICON }) => (
  <svg className="ico" viewBox="0 0 24 24" aria-hidden="true">
    <path d={ICON[k]} />
  </svg>
);

const MENU: { group: string; items: [Section, string][] }[] = [
  {
    group: 'รายงาน',
    items: [
      ['overview', 'ภาพรวม'],
      ['screens', 'จอผู้บริหาร (TV)'],
      ['reports', 'รายงานทางอีเมล'],
    ],
  },
  {
    group: 'คูปองและร้าน',
    items: [
      ['groups', 'แคมเปญ'],
      ['campaigns', 'จัดการคูปอง'],
      ['coupons', 'คูปองของร้าน'],
      ['places', 'สถานที่ / ห้าง'],
      ['shops', 'ร้านค้า / สาขา'],
      ['join', 'ใบสมัคร'],
      ['trials', 'ช่วงใช้ฟรี'],
      ['badges', 'ป้ายรางวัล'],
      ['usage', 'ตรวจการใช้'],
    ],
  },
  {
    group: 'แอปลูกค้า',
    items: [
      ['home', 'หน้า Homepage'],
      ['search', 'การค้นหา'],
      ['texts', 'ข้อความในแอป'],
      ['seo', 'SEO และการแชร์'],
    ],
  },
  {
    group: 'ลูกค้า',
    items: [
      ['customers', 'ค้นหาลูกค้า'],
      ['login', 'การเข้าสู่ระบบ'],
    ],
  },
  {
    group: 'ระบบ',
    items: [
      ['system', 'สถานะระบบ'],
      ['users', 'ผู้ใช้งาน'],
      ['roles', 'Role และสิทธิ์'],
      ['account', 'บัญชีของฉัน'],
    ],
  },
];
const names = new Map(MENU.flatMap((g) => g.items));

/** The permission each page needs; pages not listed are for everyone signed in. */
export const SECTION_PERM: Partial<Record<Section, string>> = {
  overview: 'campaigns.view',
  screens: 'screens.manage',
  reports: 'reports.manage',
  groups: 'campaigns.view',
  campaigns: 'campaigns.view',
  coupons: 'campaigns.view',
  shops: 'shops.view',
  places: 'shops.view',
  join: 'shops.approve',
  trials: 'shops.view',
  badges: 'shops.view',
  usage: 'shops.view',
  home: 'home.edit',
  search: 'search.edit',
  texts: 'content.edit',
  seo: 'content.edit',
  customers: 'customers.view',
  login: 'admins.manage',
  system: 'system.view',
  users: 'admins.manage',
  roles: 'admins.manage',
};

/** The first page in the menu this account may open. */
export const firstAllowed = (allowed: (s: Section) => boolean): Section =>
  MENU.flatMap((g) => g.items.map(([s]) => s)).find(allowed) ?? 'account';

/** The section named in the address, so a refresh or a bookmark opens the same page. */
export function sectionFromHash(): Section {
  const s = location.hash.split('/')[1] as Section;
  return names.has(s) ? s : 'overview';
}

export function Shell({
  section,
  go,
  email,
  allowed,
  waiting,
  offers,
  logout,
  children,
}: {
  section: Section;
  go: (s: Section) => void;
  email: string;
  allowed: (s: Section) => boolean; // pages this account has the permission for
  waiting: number; // shops asking to join
  offers: number; // shops to offer a package to
  logout: () => void;
  children: ReactNode;
}) {
  const [open, setOpen] = useState(false); // the drawer, small screens only

  useEffect(() => {
    document.title = `${names.get(section)} | Admin Console`;
  }, [section]);
  useEffect(() => {
    if (!open) return;
    const esc = (e: KeyboardEvent) => e.key === 'Escape' && setOpen(false);
    window.addEventListener('keydown', esc);
    return () => window.removeEventListener('keydown', esc);
  }, [open]);

  const pick = (e: MouseEvent, s: Section) => {
    if (e.ctrlKey || e.metaKey || e.shiftKey) return; // let the browser open a new tab
    e.preventDefault();
    setOpen(false);
    go(s);
  };

  return (
    <div className="shell">
      <header className="mobilebar">
        <button className="iconbtn" aria-label="เมนู" aria-expanded={open} aria-controls="menu" onClick={() => setOpen(!open)}>
          <Icon k="menu" />
        </button>
        <strong>{names.get(section)}</strong>
      </header>
      {open && <div className="scrim" onClick={() => setOpen(false)} />}
      <aside id="menu" className={`sidebar${open ? ' open' : ''}`}>
        <a className="brand" href="#/overview" onClick={(e) => pick(e, 'overview')}>
          <span className="dot" /> Admin Console
        </a>
        <nav aria-label="เมนูหลัก">
          {MENU.filter((g) => g.items.some(([s]) => allowed(s))).map((g) => (
            <div className="navgroup" key={g.group}>
              <p id={`nav-${g.items[0][0]}`}>{g.group}</p>
              <ul aria-labelledby={`nav-${g.items[0][0]}`}>
                {g.items.filter(([s]) => allowed(s)).map(([s, label]) => (
                  <li key={s}>
                    <a href={`#/${s}`} aria-current={s === section ? 'page' : undefined} onClick={(e) => pick(e, s)}>
                      <Icon k={s} />
                      {label}
                      {s === 'trials' && offers > 0 && (
                        <span className="count" aria-label={`รอเสนอแพ็ก ${offers} ร้าน`}>
                          {offers}
                        </span>
                      )}
                      {s === 'join' && waiting > 0 && (
                        <span className="count" aria-label={`รอตรวจ ${waiting} ใบ`}>
                          {waiting}
                        </span>
                      )}
                    </a>
                  </li>
                ))}
              </ul>
            </div>
          ))}
        </nav>
        <div className="account">
          <span title={email}>{email}</span>
          <button onClick={logout}>
            <Icon k="out" />
            ออกจากระบบ
          </button>
        </div>
      </aside>
      <div className="content">{children}</div>
    </div>
  );
}
