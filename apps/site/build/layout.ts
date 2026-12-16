// Build-time pieces of the site: every page is plain HTML with markers such as
// <!--@header--> that are filled in here, so search engines and visitors get
// the full page without JavaScript. Used by the Vite plugin in vite.config.ts.
import { RULE, fmt, baht, baht2, maxClaims, type Plan } from '../src/plans';
import { ic, qrSvg } from '../src/icons';

export type Links = { site: string; app: string; vendor: string };

// Pages that exist. A link to a page that is not built yet is left out.
const NAV: [string, string][] = [
  ['/', 'หน้าแรก'],
  ['/pricing/', 'แพ็กเกจและราคา'],
];

const signup = (l: Links) => `${l.app}/?shop`;

function header(path: string, l: Links) {
  const cur = (p: string) => (p === path ? ' aria-current="page"' : '');
  const links = NAV.map(([p, t]) => `<a href="${p}"${cur(p)}>${t}</a>`).join('');
  return `<header class="site" id="hdr"><div class="wrap hdr">
    <a class="logo" href="/" aria-label="SLUXPOP หน้าแรก"><img class="logo-img" src="/logo.webp" width="106" height="37" alt=""></a>
    <nav class="nav" aria-label="เมนูหลัก">${links}</nav>
    <div class="hdr-act">
      <a class="btn quiet" href="${l.vendor}/">เข้าสู่ระบบร้าน</a>
      <a class="btn cta" href="${signup(l)}">เริ่มทดลองใช้ฟรี</a>
      <button class="btn ghost menu-btn" type="button" id="menuBtn" aria-expanded="false" aria-controls="mnav" aria-label="เปิดเมนู">${ic('menu')}</button>
    </div>
  </div>
  <nav class="mnav" id="mnav" aria-label="เมนูหลัก (มือถือ)">${links}<a href="${l.vendor}/">เข้าสู่ระบบร้าน</a><a class="btn block lg" href="${signup(l)}">เริ่มทดลองใช้ฟรี ${RULE.trialDays} วัน</a></nav>
  </header>`;
}

function footer(l: Links) {
  return `<footer class="site" id="ftr"><div class="wrap"><div class="f-grid">
    <div><a class="logo" href="/"><img class="logo-img" src="/logo.webp" width="129" height="45" alt="SLUXPOP"></a><p class="muted" style="margin-top:14px;max-width:32ch">แพลตฟอร์มสิทธิพิเศษสำหรับธุรกิจ ลูกค้ากดรับผ่าน LINE และมาใช้ที่ร้านของคุณ</p></div>
    <div><h4>ผลิตภัณฑ์</h4><a href="/pricing/">แพ็กเกจและราคา</a><a href="/pricing/#calc">คำนวณค่าใช้จ่าย</a></div>
    <div><h4>สำหรับร้านค้า</h4><a href="${signup(l)}">เริ่มทดลองใช้ฟรี</a><a href="${l.vendor}/">เข้าสู่ระบบร้าน</a></div>
    <div><h4>สำหรับลูกค้า</h4><a href="${l.app}/">ดูสิทธิพิเศษทั้งหมด</a></div>
  </div>
  <div class="f-bottom"><span>© 2569 SLUXPOP</span><span>ราคาบนหน้านี้เป็นราคาช่วงเปิดตัว อาจเปลี่ยนก่อนเปิดขายแพ็กเกจ</span></div></div></footer>
  <div class="mcta show" id="mcta"><a class="btn ghost" href="/pricing/">ดูแพ็กเกจ</a><a class="btn" href="${signup(l)}">เริ่มทดลองใช้ฟรี ${RULE.trialDays} วัน</a></div>`;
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
      <a class="btn${p.tag ? '' : ' ghost'} block" href="${signup(l)}">เริ่มทดลองใช้ฟรี</a>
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

const SEG = [
  { i: 'food', n: 'ร้านอาหารและเครื่องดื่ม', d: 'เติมโต๊ะว่างช่วงบ่ายวันธรรมดา' },
  { i: 'cafe', n: 'คาเฟ่', d: 'ให้ลูกค้าใหม่ลองแก้วแรก แล้วกลับมาอีก' },
  { i: 'retail', n: 'ร้านค้าปลีก', d: 'พาคนมาจับสินค้าจริงที่หน้าร้าน' },
  { i: 'beauty', n: 'Beauty & Wellness', d: 'เติมคิวว่าง และให้ลูกค้าใหม่ลองครั้งแรก' },
  { i: 'hotel', n: 'โรงแรมและบริการ', d: 'ขายห้องและบริการช่วงคนน้อย' },
  { i: 'franchise', n: 'Franchise', d: 'แคมเปญเดียวทุกสาขา ดูผลแยกสาขา' },
  { i: 'mall', n: 'Shopping Mall', d: 'ชวนคนเดินห้าง และกระจายคนไปทุกร้าน' },
  { i: 'ent', n: 'Enterprise', d: 'เชื่อมระบบเดิม และใช้แบรนด์ของคุณเอง' },
];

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
    header: () => header(page, l),
    footer: () => footer(l),
    hero: () => `${dashMock()}${phoneMock()}`,
    segments: () => `<div class="g4 keep2">${SEG.map((s) => `<div class="tile"><div class="ico">${ic(s.i)}</div><h3>${s.n}</h3><p>${s.d}</p></div>`).join('')}</div>`,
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
        SIGNUP: signup(l),
        VENDOR: l.vendor,
        TRIAL_DAYS: RULE.trialDays,
        TRIAL_CAP: RULE.trialCap,
        PLAN_COUNT: RULE.plans.length + 1,
        ACTIVATION_DAYS: RULE.activationDays,
        PRICE_LOCK: RULE.priceLockMonths,
        LIMIT_PCT: RULE.overLimitPct,
        LIMIT_ALERTS: RULE.limitAlerts.join('% และ ') + '%',
        ENT_FROM: fmt(RULE.enterpriseFrom),
      };
      return k in v ? String(v[k]) : m;
    });
}
