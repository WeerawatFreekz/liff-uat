// Build-time pieces of the site: every page is plain HTML with markers such as
// <!--@header--> that are filled in here, so search engines and visitors get
// the full page without JavaScript. Used by the Vite plugin in vite.config.ts.
import { RULE, fmt, baht, baht2, maxClaims, type Plan } from '../src/plans';
import { ic, qrSvg } from '../src/icons';
import { head } from './seo';

// contactEmail / contactLine: how companies and partners reach the team; empty = not set yet.
export type Links = { site: string; app: string; account: string; contactEmail: string; contactLine: string };

// Pages that exist. A link to a page that is not built yet is left out.
const NAV: [string, string][] = [
  ['/business/', 'หน้าแรก'],
  ['/solutions/', 'โซลูชัน'],
  ['/pricing/', 'แพ็กเกจและราคา'],
  ['/enterprise/', 'สำหรับองค์กร'],
  ['/partners/', 'พาร์ตเนอร์'],
  ['/about/', 'เกี่ยวกับเรา'],
  ['/', 'ดูคูปอง'], // the customers' side: index.html, with its own header, footer and style
];

// Every "start" button: the short form, read by the team first.
const SIGNUP = '/apply/?as=shop';

function header(path: string, l: Links) {
  const cur = (p: string) => (p === path ? ' aria-current="page"' : '');
  const links = NAV.map(([p, t]) => `<a href="${p}"${cur(p)}>${t}</a>`).join('');
  return `<header class="site" id="hdr"><div class="wrap hdr">
    <a class="logo" href="/business/" aria-label="SLUXPOP สำหรับธุรกิจ"><img class="logo-img" src="/logo.webp" width="106" height="37" alt=""></a>
    <nav class="nav" aria-label="เมนูหลัก">${links}</nav>
    <div class="hdr-act">
      <a class="btn quiet" href="${l.account}/">เข้าสู่ระบบร้าน</a>
      <a class="btn cta" href="${SIGNUP}">เริ่มทดลองใช้ฟรี</a>
      <button class="btn ghost menu-btn" type="button" id="menuBtn" aria-expanded="false" aria-controls="mnav" aria-label="เปิดเมนู">${ic('menu')}</button>
    </div>
  </div>
  <nav class="mnav" id="mnav" aria-label="เมนูหลัก (มือถือ)">${links}<a href="${l.account}/">เข้าสู่ระบบร้าน</a><a class="btn block lg" href="${SIGNUP}">เริ่มทดลองใช้ฟรี ${RULE.trialDays} วัน</a></nav>
  </header>`;
}

function footer(path: string, l: Links) {
  return `<footer class="site" id="ftr"><div class="wrap"><div class="f-grid">
    <div><a class="logo" href="/business/"><img class="logo-img" src="/logo.webp" width="129" height="45" alt="SLUXPOP"></a><p class="muted" style="margin-top:14px;max-width:32ch">แพลตฟอร์มสิทธิพิเศษสำหรับธุรกิจ ลูกค้ากดรับผ่าน LINE และมาใช้ที่ร้านของคุณ</p></div>
    <div><h4>ผลิตภัณฑ์</h4><a href="/solutions/">โซลูชัน</a><a href="/pricing/">แพ็กเกจและราคา</a><a href="/pricing/#calc">คำนวณค่าใช้จ่าย</a><a href="/enterprise/">สำหรับองค์กร</a></div>
    <div><h4>สำหรับร้านค้า</h4><a href="${SIGNUP}">เริ่มทดลองใช้ฟรี</a><a href="${l.account}/">เข้าสู่ระบบร้าน</a><a href="/partners/">ร่วมเป็นพาร์ตเนอร์</a></div>
    <div><h4>SLUXPOP</h4><a href="/about/">เกี่ยวกับเรา</a><a href="/">ดูคูปองทั้งหมด</a></div>
    <div><h4>ข้อตกลงและนโยบาย</h4>${LEGAL.map(([p, t]) => `<a href="/legal/${p}/">${t}</a>`).join('')}</div>
  </div>
  <div class="f-bottom"><span>© 2569 SLUXPOP</span><span>ราคาบนหน้านี้เป็นราคาช่วงเปิดตัว อาจเปลี่ยนก่อนเปิดขายแพ็กเกจ</span></div></div></footer>
  ${path === '/apply/' ? '' : `<div class="mcta show" id="mcta"><a class="btn ghost" href="/pricing/">ดูแพ็กเกจ</a><a class="btn" href="${SIGNUP}">เริ่มทดลองใช้ฟรี ${RULE.trialDays} วัน</a></div>`}`;
}

function planCard(p: Plan, l: Links) {
  const i = RULE.plans.indexOf(p);
  return `<article class="tk${p.tag ? ' best' : ''}" aria-label="แพ็ก ${p.name}">
    <div class="tk-top">
      <div class="plan-name"><h3>${p.name}</h3>${p.tag ? `<span class="badge">${p.tag}</span>` : ''}</div>
      <p class="small muted" style="margin-top:4px">${p.for}</p>
      <div class="price">${baht(p.price)}<small>/เดือน</small></div>
      <p class="avg">เฉลี่ย ${baht2(p.price / p.quota)} ต่อสิทธิ์ เมื่อใช้ครบ ${fmt(p.quota)} สิทธิ์</p>
    </div>
    <div class="stub"></div>
    <div class="tk-bot">
      <div class="quota">${fmt(p.quota)} สิทธิ์ต่อเดือน</div>
      <ul class="plan-list">
        <li>${ic('check')}<span>แคมเปญและคูปองไม่จำกัด</span></li>
        <li>${ic('check')}<span>สแกน QR ได้ทุกสาขา ทุกพนักงาน</span></li>
        <li>${ic('check')}<span>เกินโควตาคิดเท่าราคาเฉลี่ย ${baht2(p.over)} ต่อสิทธิ์</span></li>
        <li>${ic('check')}<span>ใช้เกินได้อีก ${fmt(maxClaims(p) - p.quota)} สิทธิ์ต่อเดือน</span></li>
        ${i >= 3 ? `<li>${ic('check')}<span>ใบแจ้งหนี้รายเดือนสำหรับองค์กร</span></li>` : ''}
      </ul>
      <a class="btn${p.tag ? '' : ' ghost'} block" href="${SIGNUP}">เริ่มทดลองใช้ฟรี</a>
    </div>
  </article>`;
}

function entCard() {
  return `<article class="tk" aria-label="แพ็ก Enterprise">
    <div class="tk-top"><div class="plan-name"><h3>Enterprise</h3></div><p class="small muted" style="margin-top:4px">ห้าง เชนใหญ่ และองค์กร</p>
      <div class="price" style="font-size:30px;margin-top:20px">ราคาตามตกลง</div><p class="avg">เกิน ${fmt(RULE.enterpriseFrom)} สิทธิ์ต่อเดือน หรือต้องการบริการเฉพาะ</p></div>
    <div class="stub"></div>
    <div class="tk-bot"><div class="quota">โควตาตามตกลง</div>
      <ul class="plan-list"><li>${ic('check')}<span>White Label และเชื่อม API</span></li><li>${ic('check')}<span>ระบบแยกเฉพาะองค์กร</span></li><li>${ic('check')}<span>SLA และผู้ดูแลเฉพาะ</span></li></ul>
    </div>
  </article>`;
}

function dashMock() {
  const bars = [28, 34, 30, 46, 40, 52, 49, 58, 55, 66, 61, 72, 70, 88];
  return `<div class="dmock">
    <div class="dm-top"><div class="dm-dots"><i></i><i></i><i></i></div><span>ภาพรวมร้าน (ข้อมูลตัวอย่าง)</span></div>
    <div class="dm-body">
      <div class="dm-kpis">
        <div class="dm-kpi"><b data-count="1284">1,284</b><span>กดรับ</span></div>
        <div class="dm-kpi"><b data-count="612">612</b><span>ใช้ที่ร้าน</span></div>
        <div class="dm-kpi"><b data-count="48" data-suffix="%">48%</b><span>มาใช้จริง</span></div>
      </div>
      <div class="dm-chart">${bars.map((h) => `<i style="height:${h}%"></i>`).join('')}</div>
      <div class="dm-axis"><span>1 ธ.ค.</span><span>วันนี้</span></div>
      <div class="dm-meter">แพ็ก Business ใช้ไป 1,284 จาก 3,000 สิทธิ์<div class="meter"><i style="width:43%"></i></div>เหลือ 1,716 สิทธิ์ ต่ออายุ 1 ม.ค.</div>
    </div></div>`;
}

function phoneMock() {
  return `<div class="phone"><div class="ph-screen">
    <div class="ph-bar">SLUXPOP <span>LINE</span></div>
    <div class="coupon">
      <div class="c-top" id="cTop"><div class="c-shop">ร้านกาแฟตัวอย่าง สาขาอารีย์</div><div class="c-off">ลด 20%</div><div class="c-what">เครื่องดื่มทุกเมนู ใช้ที่ร้าน</div></div>
      <div class="stub"></div>
      <div class="c-bot">${qrSvg(11)}<span class="ph-btn" id="phBtn">กดรับสิทธิ์</span></div>
    </div></div></div>`;
}

export const LEGAL: [string, string][] = [
  ['terms', 'ข้อตกลงร้านค้า'],
  ['billing', 'การต่ออายุ ยกเลิก และคืนเงิน'],
  ['privacy', 'นโยบายความเป็นส่วนตัว'],
  ['partner', 'ข้อตกลงพาร์ตเนอร์'],
];

// Business types: the home page tiles (n, d) and the solutions page, where
// each type shows its problem, two example coupons as the customer sees them,
// and the settings that make it work (only things the system does today).
type Coupon = { shop: string; off: string; what: string; cond: string; left?: [number, number] };
type Seg = { k: string; i: string; n: string; d: string; to?: string; pain?: string; how?: string; coupons?: Coupon[]; setup?: string[] };
const SEG: Seg[] = [
  {
    k: 'food', i: 'food', n: 'ร้านอาหารและเครื่องดื่ม', d: 'เติมโต๊ะว่างช่วงบ่ายวันธรรมดา',
    pain: 'บ่ายวันธรรมดาโต๊ะว่างครึ่งร้าน แต่ค่าเช่าและค่าแรงยังเท่าเดิม',
    how: 'เปิดคูปองเฉพาะช่วงคนน้อย ชวนลูกค้ากลุ่มเล็กมาลองก่อน แล้วปิดรับเองเมื่อครบจำนวน',
    coupons: [
      { shop: 'ร้านข้าวมันไก่ตัวอย่าง', off: 'ลด 15%', what: 'มื้อกลางวันทุกเมนู', cond: 'จันทร์–พฤหัส 13:00–17:00', left: [38, 100] },
      { shop: 'ร้านหมูกระทะตัวอย่าง', off: 'น้ำฟรี 4 แก้ว', what: 'เมื่อมา 4 คนขึ้นไป', cond: '1 สิทธิ์ต่อโต๊ะ' },
    ],
    setup: ['จำนวนสิทธิ์ต่อรอบ', 'วันเปิดและปิดรับ', 'ใช้ได้ทุกสาขาหรือบางสาขา'],
  },
  {
    k: 'cafe', i: 'cafe', n: 'คาเฟ่', d: 'ให้ลูกค้าใหม่ลองแก้วแรก แล้วกลับมาอีก',
    pain: 'คนเดินผ่านทุกวัน แต่ไม่กล้าลองร้านที่ไม่เคยกิน',
    how: 'ให้แก้วแรกคุ้มพอจะเดินเข้าร้าน แล้วใช้คูปองใบถัดไปชวนกลับมาอีกครั้ง',
    coupons: [
      { shop: 'คาเฟ่ตัวอย่าง สาขาอารีย์', off: 'แก้วที่สอง ครึ่งราคา', what: 'เครื่องดื่มทุกเมนู', cond: 'ใช้ภายใน 7 วันหลังกดรับ', left: [64, 200] },
      { shop: 'คาเฟ่ตัวอย่าง สาขาอารีย์', off: 'เค้กฟรี 1 ชิ้น', what: 'เมื่อสั่งเครื่องดื่ม 2 แก้ว', cond: 'คนละ 1 สิทธิ์' },
    ],
    setup: ['คนละ 1 สิทธิ์ ยืนยันเบอร์แล้ว', 'เวลาใช้หลังกดรับ', 'สแกนด้วยมือถือพนักงาน'],
  },
  {
    k: 'retail', i: 'retail', n: 'ร้านค้าปลีก', d: 'พาคนมาจับสินค้าจริงที่หน้าร้าน',
    pain: 'ลูกค้าดูสินค้าในร้าน แล้วไปกดซื้อออนไลน์ที่อื่น',
    how: 'ให้สิทธิ์ที่ใช้ได้เฉพาะหน้าร้าน ลูกค้าได้จับของจริง และร้านได้ปิดการขายเอง',
    coupons: [
      { shop: 'ร้านรองเท้าตัวอย่าง', off: 'ลด ฿300', what: 'เมื่อซื้อครบ ฿2,000', cond: 'ใช้ที่หน้าร้านเท่านั้น' },
      { shop: 'ร้านรองเท้าตัวอย่าง', off: 'ถุงผ้ารุ่นพิเศษ', what: 'ของแถมเมื่อซื้อคู่ใดก็ได้', cond: 'จำนวนจำกัด', left: [12, 50] },
    ],
    setup: ['จำกัดจำนวน ครบแล้วปิดเอง', 'เลือกสาขาที่ใช้ได้', 'ยอดกดรับและใช้แยกสาขา'],
  },
  {
    k: 'beauty', i: 'beauty', n: 'Beauty & Wellness', d: 'เติมคิวว่าง และให้ลูกค้าใหม่ลองครั้งแรก',
    pain: 'คิวกลางสัปดาห์ว่าง และลูกค้าใหม่ลังเลกับราคาเต็ม',
    how: 'ตั้งราคาทดลองสำหรับครั้งแรก ให้ลูกค้าได้ลองฝีมือจริงก่อนตัดสินใจซื้อคอร์ส',
    coupons: [
      { shop: 'สปาตัวอย่าง ทองหล่อ', off: 'นวด 30 นาที ฿199', what: 'ราคาทดลองสำหรับลูกค้าใหม่', cond: 'โทรจองคิวก่อนมา', left: [9, 40] },
      { shop: 'คลินิกผิวตัวอย่าง', off: 'ลด 20%', what: 'ทรีตเมนต์ครั้งแรก', cond: 'ใช้ภายใน 14 วัน' },
    ],
    setup: ['แบ่งจำนวนสิทธิ์ต่อสาขา', 'เวลาใช้หลังกดรับ', 'คนละ 1 สิทธิ์'],
  },
  {
    k: 'hotel', i: 'hotel', n: 'โรงแรมและบริการ', d: 'ขายห้องและบริการช่วงคนน้อย',
    pain: 'ห้องพักและสปาว่างช่วงวันธรรมดา แต่ไม่อยากลดราคาหน้าเว็บจอง',
    how: 'ให้สิทธิ์พิเศษกับคนที่มาที่โรงแรมจริง โดยราคาห้องที่ประกาศไว้ไม่ต้องเปลี่ยน',
    coupons: [
      { shop: 'โรงแรมตัวอย่าง เชียงใหม่', off: 'อัปเกรดห้องฟรี', what: 'เมื่อเข้าพักอาทิตย์–พฤหัส', cond: 'แสดง QR ตอนเช็กอิน' },
      { shop: 'โรงแรมตัวอย่าง เชียงใหม่', off: 'ลด 25%', what: 'สปาในโรงแรม', cond: 'สำหรับผู้เข้าพัก', left: [21, 60] },
    ],
    setup: ['วันเปิดและปิดรับ', 'จำนวนสิทธิ์ต่อรอบ', 'พนักงานสแกนที่เคาน์เตอร์'],
  },
  {
    k: 'franchise', i: 'franchise', n: 'Franchise', d: 'แคมเปญเดียวทุกสาขา ดูผลแยกสาขา',
    pain: 'แคมเปญเดียวกัน แต่ละสาขาได้ผลไม่เท่ากัน และไม่รู้ว่าสาขาไหนต้องช่วย',
    how: 'ออกคูปองใบเดียวให้ทุกสาขา แบ่งจำนวนสิทธิ์ต่อสาขา แล้วดูผลแยกสาขาเพื่อปรับรอบถัดไป',
    coupons: [
      { shop: 'ชานมตัวอย่าง ทุกสาขา', off: 'ลด 30%', what: 'ฉลองเปิดสาขาใหม่', cond: 'สาขาละ 100 สิทธิ์', left: [140, 500] },
      { shop: 'ชานมตัวอย่าง สาขาบางนา', off: 'ท็อปปิ้งฟรี', what: 'เฉพาะสาขานี้', cond: 'จันทร์–ศุกร์' },
    ],
    setup: ['แบ่งจำนวนสิทธิ์ต่อสาขา', 'พนักงานเห็นเฉพาะสาขาตัวเอง', 'ทุกการสแกนมีบันทึก'],
  },
  {
    k: 'mall', i: 'mall', n: 'Shopping Mall', d: 'ชวนคนเดินห้าง และกระจายคนไปทุกร้าน',
    pain: 'คนมาห้างแต่เดินแค่บางโซน ร้านชั้นบนแทบไม่มีคนผ่าน',
    how: 'ลูกค้าเปิดดูคูปองของทุกร้านในห้างได้ที่เดียว คูปองดีๆ ของร้านชั้นบนชวนคนเดินไปถึง ห้างที่อยากวางแผนทั้งห้างคุยกับทีมธุรกิจได้',
    coupons: [
      { shop: 'ร้านอาหารชั้น 4 ห้างตัวอย่าง', off: 'ลด 20%', what: 'ทุกเมนู', cond: 'ใช้ที่ร้านในห้างนี้' },
      { shop: 'ร้านแว่นชั้น 3 ห้างตัวอย่าง', off: 'ล้างแว่นฟรี', what: 'ไม่ต้องซื้อสินค้า', cond: 'คนละ 1 สิทธิ์', left: [33, 80] },
    ],
    setup: ['ระบุห้างหรือตลาดที่ร้านตั้งอยู่', 'แต่ละร้านดูแลคูปองของตัวเอง', 'จำนวนสิทธิ์ต่อรอบ'],
  },
  { k: 'ent', i: 'ent', n: 'Enterprise', d: 'เชื่อมระบบเดิม และใช้แบรนด์ของคุณเอง', to: '/enterprise/' },
];

const QR_ICON = `<svg class="ic" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M4 4h6v6H4zM14 4h6v6h-6zM4 14h6v6H4zM14 14h2v2h-2zM18 18h2v2h-2zM14 18h2M18 14h2"/></svg>`;

// One coupon as the customer sees it in LINE, on the site's ticket stub.
function coupon(c: Coupon) {
  const meter = c.left
    ? `<div class="sc-left"><div class="meter"><i style="width:${Math.round((1 - c.left[0] / c.left[1]) * 100)}%"></i></div><span>เหลือ ${fmt(c.left[0])} จาก ${fmt(c.left[1])} สิทธิ์</span></div>`
    : '';
  return `<div class="tk sc">
    <div class="sc-top"><p class="sc-shop">${c.shop}</p><p class="sc-off">${c.off}</p><p class="sc-what">${c.what}</p>${meter}</div>
    <div class="stub"></div>
    <div class="sc-bot"><span>${c.cond}</span><span class="sc-qr">${QR_ICON}ใช้ที่ร้าน</span></div>
  </div>`;
}

function solutions() {
  const rows = SEG.filter((s) => s.coupons);
  return rows
    .map(
      (s, i) => `<section class="band${i % 2 ? '' : ' white'} sol-band" id="${s.k}" aria-labelledby="h-${s.k}"><div class="wrap sol">
      <div class="sol-text">
        <div class="sol-name"><span class="ico">${ic(s.i)}</span><h2 id="h-${s.k}">${s.n}</h2></div>
        <p class="sol-pain">${s.pain}</p>
        <p class="sol-how">${s.how}</p>
        <p class="sol-label">ตั้งได้เองในหลังบ้านร้าน</p>
        <ul class="sol-setup">${s.setup!.map((x) => `<li>${ic('check')}${x}</li>`).join('')}</ul>
      </div>
      <div class="sol-coupons" aria-label="ตัวอย่างคูปอง ${s.n}">${s.coupons!.map(coupon).join('')}</div>
    </div></section>`,
    )
    .join('');
}

// Quick links to each business type on the solutions page.
const solNav = () =>
  `<nav class="sol-nav" aria-label="ประเภทธุรกิจ">${SEG.map((s) => `<a href="${s.to || `#${s.k}`}">${ic(s.i)}${s.n}</a>`).join('')}</nav>`;

// How a company or a partner reaches the team: the form, and the direct
// channels once they are set (VITE_CONTACT_EMAIL / VITE_CONTACT_LINE).
function contact(l: Links, as: 'partner' | 'company', label: string, subject: string) {
  const ways = [
    `<a class="btn lg" href="/apply/?as=${as}">${label}</a>`,
    l.contactLine ? `<a class="btn lg ghost" href="${l.contactLine}" rel="noopener">${ic('phone')}ทักทีมงานทาง LINE</a>` : '',
    l.contactEmail ? `<a class="btn lg ghost" href="mailto:${l.contactEmail}?subject=${encodeURIComponent(subject)}">ส่งอีเมลถึงทีมงาน</a>` : '',
  ].join('');
  return `<div class="cta-row">${ways}</div>${l.contactEmail ? `<p class="small muted fine">อีเมล ${l.contactEmail}</p>` : ''}`;
}

const FEAT_READY: [string, string, string][] = [
  ['ticket', 'Digital Coupon และ Voucher', 'คูปองส่วนลด ของแถม และบัตรกำนัล ลูกค้ากดรับผ่าน LINE'],
  ['qr', 'สแกน QR ยืนยันที่หน้าร้าน', 'พนักงานสแกนจากมือถือ QR ของลูกค้าเปลี่ยนตลอด ถ่ายรูปไปใช้ซ้ำไม่ได้'],
  ['lock', 'จำกัดจำนวนสิทธิ์', 'ตั้งจำนวน ช่วงเวลา และสาขาที่ใช้ได้ ครบแล้วปิดรับเอง'],
  ['chart', 'ดูการกดรับแบบเรียลไทม์', 'เห็นจำนวนกดรับและใช้ที่ร้าน แยกตามคูปองและสาขา'],
  ['users', 'หลายสาขา หลายพนักงาน', 'ให้สิทธิ์พนักงานแต่ละคนตามหน้าที่ ทุกการกระทำมีบันทึก'],
];
const FEAT_SOON: [string, string, string][] = [
  ['layers', 'สร้างแคมเปญเองครบวงจร', 'ตั้งคูปองหลายใบเป็นแคมเปญเดียว จากหลังบ้านร้าน'],
  ['zap', 'Flash Campaign', 'เปิดสิทธิ์สั้นๆ ตามช่วงเวลา พร้อมนับถอยหลัง'],
  ['bell', 'ส่งข้อความถึงกลุ่มลูกค้า', 'ชวนลูกค้าเก่ากลับมา ตามความยินยอมของลูกค้า'],
  ['chart', 'รายงานเชิงลึก', 'เทียบแคมเปญ ลูกค้าใหม่กับลูกค้าเก่า และช่วงเวลาที่ได้ผล'],
];

function features() {
  const f = (a: [string, string, string][]) =>
    a.map(([i, t, d]) => `<div class="feat"><div class="ico">${ic(i)}</div><div><h4>${t}</h4><p>${d}</p></div></div>`).join('');
  return `<div class="g2" style="gap:40px">
    <div class="feat-col"><h3><span class="badge ok">${ic('check')}พร้อมใช้</span>ใช้ได้วันนี้</h3>${f(FEAT_READY)}</div>
    <div class="feat-col soon"><h3><span class="badge warn">กำลังพัฒนา</span>อยู่ในแผนงาน</h3>${f(FEAT_SOON)}<p class="small muted" style="margin-top:14px">ฟีเจอร์ในแผนงานยังไม่มีกำหนดวันเปิดที่แน่นอน แพ็กเกจไม่ได้รวมสิ่งที่ยังไม่เปิด</p></div>
  </div>`;
}

function calc() {
  return `<div class="card calc">
    <div class="calc-in">
      <label for="cn">สิทธิ์ที่คาดว่าจะมีคนกดรับต่อเดือน</label>
      <div class="calc-row"><input type="range" id="cr" min="0" max="30000" step="50" value="1200" aria-label="เลื่อนเพื่อเลือกจำนวนสิทธิ์"><input type="number" id="cn" inputmode="numeric" min="0" max="200000" value="1200" class="num"></div>
      <div class="presets" aria-label="ตัวเลขตัวอย่าง">${[80, 300, 1200, 2500, 12000, 25000].map((n) => `<button type="button" data-n="${n}">${fmt(n)}</button>`).join('')}</div>
      <p class="hint" style="margin-top:16px">ไม่แน่ใจ? ร้านที่มีลูกค้าวันละ 50 คน และให้สิทธิ์ 1 ใน 3 คน จะมีคนกดรับประมาณ 500 สิทธิ์ต่อเดือน</p>
    </div>
    <div class="calc-out" id="cout" aria-live="polite"></div>
  </div>`;
}

// Fills every <!--@name--> marker in a page.
export function layout(html: string, path: string, l: Links) {
  const page = path.replace(/index\.html$/, '');
  const blocks: Record<string, () => string> = {
    head: () => head(page, l),
    header: () => header(page, l),
    footer: () => footer(page, l),
    hero: () => `${dashMock()}${phoneMock()}`,
    segments: () =>
      `<div class="g4 keep2">${SEG.map((s) => `<a class="tile" href="${s.to || `/solutions/#${s.k}`}"><div class="ico">${ic(s.i)}</div><h3>${s.n}</h3><p>${s.d}</p></a>`).join('')}</div>`,
    solutions,
    'sol-nav': solNav,
    'contact-ent': () => contact(l, 'company', 'ให้ทีมธุรกิจติดต่อกลับ', 'SLUXPOP สำหรับองค์กร'),
    'contact-partner': () => contact(l, 'partner', 'กรอกใบสมัคร', 'สมัครเป็น SLUXPOP Partner'),
    features,
    'plans-home': () => [...RULE.plans].sort((a, b) => a.price - b.price).slice(0, 3).map((p) => planCard(p, l)).join(''), // the three cheapest
    'plans-small': () => RULE.plans.filter((p) => p.small).map((p) => planCard(p, l)).join(''),
    'plans-big': () => RULE.plans.filter((p) => !p.small).map((p) => planCard(p, l)).join('') + entCard(),
    calc,
  };
  return html
    .replace(/<!--@([\w-]+)-->/g, (m, name) => (blocks[name] ? blocks[name]() : m))
    .replace(/%(\w+)%/g, (m, k) => {
      const v: Record<string, string | number> = {
        SITE: l.site,
        SIGNUP,
        ACCOUNT: l.account,
        APP: l.app,
        TRIAL_DAYS: RULE.trialDays,
        TRIAL_CAP: RULE.trialCap,
        PLAN_COUNT: RULE.plans.length + 1,
        ACTIVATION_DAYS: RULE.activationDays,
        PRICE_LOCK: RULE.priceLockMonths,
        LIMIT_PCT: RULE.overLimitPct,
        LIMIT_ALERTS: RULE.limitAlerts.join('% และ ') + '%',
        PRICE_FROM: fmt(Math.min(...RULE.plans.map((p) => p.price))),
        ENT_FROM: fmt(RULE.enterpriseFrom),
      };
      return k in v ? String(v[k]) : m;
    });
}
