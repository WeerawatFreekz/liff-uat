// The head of every page: title and description for search results, the picture
// and words of a shared link, and who we are for search engines. One place, so
// no page is forgotten. Pages carry <!--@head--> where it goes.
//
// Title: the page first, the brand last, about 60 characters. Description: what
// the visitor gets, about 70-155 characters, different on every page. Say only
// what the page itself says. Pictures are made from share/card.html.
import { createHash } from 'node:crypto';
import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import type { Links } from './layout';

type Page = {
  title: string;
  description: string;
  share?: string; // a shorter headline for link previews; the title without the brand when empty
  image: string;
  alt: string;
  crumb?: string; // its name under "สำหรับธุรกิจ"
  noindex?: boolean; // drafts and errors
};

const BUSINESS = { image: '/share/business.jpg', alt: 'SLUXPOP แจกคูปองผ่าน LINE ให้ลูกค้ามาที่ร้าน' };
const DRAFT = { ...BUSINESS, noindex: true }; // until a lawyer has checked them

export const PAGES: Record<string, Page> = {
  '/': {
    title: 'SLUXPOP คูปองร้านดัง กดรับฟรี ใช้ที่ร้านได้เลย',
    description: 'รวมคูปองส่วนลดและของแถมจากร้านอาหาร คาเฟ่ ความงาม แฟชั่น และที่เที่ยว กดรับฟรีบนมือถือ แล้วโชว์ให้พนักงานที่ร้านได้เลย',
    share: 'คูปองร้านดัง กดรับฟรี ใช้ที่ร้านได้เลย',
    image: '/share/home.jpg',
    alt: 'คูปองร้านดัง กดรับฟรี ใช้ที่ร้านได้เลย กับ SLUXPOP',
  },
  '/business/': {
    title: 'แจกคูปองผ่าน LINE ให้ลูกค้ามาที่ร้าน | SLUXPOP สำหรับธุรกิจ',
    description: 'สร้างคูปอง แจกสิทธิพิเศษผ่าน LINE ให้ลูกค้ามาใช้ที่ร้าน สแกนรับที่หน้าร้าน และดูผลทุกแคมเปญในที่เดียว ทดลองใช้ฟรี %TRIAL_DAYS% วัน ไม่ต้องใช้บัตรเครดิต',
    share: 'แจกคูปองผ่าน LINE ให้ลูกค้ามาที่ร้าน',
    ...BUSINESS,
  },
  '/solutions/': {
    title: 'ตัวอย่างคูปองตามประเภทธุรกิจ | SLUXPOP',
    description: 'ดูตัวอย่างคูปองที่เหมาะกับร้านอาหาร คาเฟ่ ร้านค้าปลีก ความงาม โรงแรม แฟรนไชส์ และห้าง แจกผ่าน LINE ให้ลูกค้ามาใช้ที่หน้าร้าน',
    share: 'คูปองแบบไหนเหมาะกับธุรกิจคุณ',
    image: '/share/solutions.jpg',
    alt: 'ตัวอย่างคูปองตามประเภทธุรกิจ',
    crumb: 'โซลูชัน',
  },
  '/pricing/': {
    title: 'แพ็กเกจและราคา เริ่มต้น ฿%PRICE_FROM% ต่อเดือน | SLUXPOP',
    description: 'เลือกแพ็กรายเดือนตามจำนวนสิทธิ์ที่ลูกค้ากดรับ เริ่มต้น ฿%PRICE_FROM% สร้างคูปองได้ไม่จำกัด มีเครื่องคำนวณค่าใช้จ่าย ทดลองใช้ฟรี %TRIAL_DAYS% วัน',
    share: 'แพ็กเกจและราคา จ่ายตามสิทธิ์ที่ลูกค้ากดรับ',
    image: '/share/pricing.jpg',
    alt: 'แพ็กเกจและราคาของ SLUXPOP',
    crumb: 'แพ็กเกจและราคา',
  },
  '/enterprise/': {
    title: 'ระบบคูปองสำหรับห้าง เชนร้าน และองค์กร | SLUXPOP',
    description: 'ระบบคูปองและสิทธิพิเศษผ่าน LINE สำหรับห้าง เชนร้าน และองค์กร คุยได้ทั้ง White Label, การเชื่อม API กับ POS และ CRM, ระบบแยกเฉพาะ และ SLA',
    image: '/share/enterprise.jpg',
    alt: 'SLUXPOP สำหรับห้าง เชนร้าน และองค์กร',
    crumb: 'สำหรับองค์กร',
  },
  '/partners/': {
    title: 'ร่วมเป็นพาร์ตเนอร์ ช่วยร้านในพื้นที่เติบโต | SLUXPOP',
    description: 'พาร์ตเนอร์ช่วยร้านในพื้นที่เริ่มใช้คูปองผ่าน LINE และดูแลให้ได้ผลต่อเนื่อง ดูบทบาท ขั้นตอน และสมัครร่วมงานกับ SLUXPOP ได้ ไม่มีค่าสมัคร',
    image: '/share/partners.jpg',
    alt: 'ร่วมเป็นพาร์ตเนอร์กับ SLUXPOP',
    crumb: 'พาร์ตเนอร์',
  },
  '/about/': {
    title: 'เกี่ยวกับเรา SLUXPOP คือใคร | SLUXPOP',
    description: 'SLUXPOP ช่วยร้านที่มีหน้าร้านจริงดึงลูกค้าเข้าร้าน ด้วยคูปองและสิทธิพิเศษผ่าน LINE ที่วัดผลได้ รู้จักเราและวิธีที่เราทำงานกับร้านค้า',
    image: '/share/about.jpg',
    alt: 'เกี่ยวกับ SLUXPOP',
    crumb: 'เกี่ยวกับเรา',
  },
  '/apply/': {
    title: 'สมัครเปิดร้านหรือเป็นพาร์ตเนอร์ | SLUXPOP',
    description: 'สมัครเปิดร้าน เป็นพาร์ตเนอร์ หรือคุยเรื่ององค์กรกับ SLUXPOP กรอกข้อมูล 4 ขั้นสั้นๆ บนมือถือ ทีมงานตรวจแล้วติดต่อกลับ',
    image: '/share/apply.jpg',
    alt: 'สมัครร่วมกับ SLUXPOP',
    crumb: 'สมัคร',
  },
  '/legal/terms/': { title: 'ข้อตกลงร้านค้า | SLUXPOP', description: 'ข้อตกลงการใช้ SLUXPOP สำหรับร้านค้า', crumb: 'ข้อตกลงร้านค้า', ...DRAFT },
  '/legal/billing/': {
    title: 'การต่ออายุ ยกเลิก และคืนเงิน | SLUXPOP',
    description: 'รอบบิล การต่ออายุ การเปลี่ยนแพ็ก การยกเลิก และการคืนเงินของ SLUXPOP',
    crumb: 'การต่ออายุ ยกเลิก และคืนเงิน',
    ...DRAFT,
  },
  '/legal/privacy/': {
    title: 'นโยบายความเป็นส่วนตัว | SLUXPOP',
    description: 'SLUXPOP เก็บข้อมูลอะไร ใช้ทำอะไร เก็บนานแค่ไหน และสิทธิของคุณตาม PDPA',
    crumb: 'นโยบายความเป็นส่วนตัว',
    ...DRAFT,
  },
  '/legal/partner/': {
    title: 'ข้อตกลงพาร์ตเนอร์ | SLUXPOP',
    description: 'บทบาท สิ่งที่ห้ามทำ และค่าตอบแทนของ SLUXPOP Partner',
    crumb: 'ข้อตกลงพาร์ตเนอร์',
    ...DRAFT,
  },
  '/404.html': { title: 'ไม่พบหน้านี้ | SLUXPOP', description: 'ไม่พบหน้าที่คุณเปิด', ...DRAFT },
};

const esc = (s: string) => s.replace(/&/g, '&amp;').replace(/"/g, '&quot;').replace(/</g, '&lt;');

// schema.org: who runs the site (first page) and where a page sits (the rest).
// FAQ markup is left out on purpose: Google stopped showing it in May 2026.
function data(path: string, p: Page, l: Links) {
  const org = `${l.site}/#organization`;
  const graph: object[] = [];
  if (path === '/')
    graph.push(
      { '@type': 'Organization', '@id': org, name: 'SLUXPOP', url: `${l.site}/`, logo: `${l.site}/icon.png` },
      { '@type': 'WebSite', '@id': `${l.site}/#website`, name: 'SLUXPOP', url: `${l.site}/`, inLanguage: 'th', publisher: { '@id': org } },
    );
  if (p.crumb) {
    const at = (position: number, name: string, item: string) => ({ '@type': 'ListItem', position, name, item: l.site + item });
    graph.push({ '@type': 'BreadcrumbList', itemListElement: [at(1, 'SLUXPOP สำหรับธุรกิจ', '/business/'), at(2, p.crumb, path)] });
  }
  if (!graph.length) return '';
  const json = JSON.stringify({ '@context': 'https://schema.org', '@graph': graph }).replace(/</g, '\\u003c');
  return `\n  <script type="application/ld+json">${json}</script>`;
}

// Chats remember a picture by its address, so a changed picture gets a new one.
const picture = (file: string) =>
  `${file}?v=${createHash('sha256')
    .update(readFileSync(resolve(__dirname, '../public' + file)))
    .digest('hex')
    .slice(0, 8)}`;

export function head(path: string, l: Links) {
  const p = PAGES[path];
  if (!p) throw new Error(`build/seo.ts has no entry for ${path}`);
  const found = path !== '/404.html';
  const url = l.site + path;
  const meta = (k: 'name' | 'property', n: string, v: string) => `<meta ${k}="${n}" content="${esc(v)}">`;
  return [
    `<title>${esc(p.title)}</title>`,
    meta('name', 'description', p.description),
    meta('name', 'robots', p.noindex ? 'noindex' : 'max-image-preview:large'),
    found && `<link rel="canonical" href="${url}">`,
    meta('property', 'og:type', 'website'),
    meta('property', 'og:site_name', 'SLUXPOP'),
    meta('property', 'og:locale', 'th_TH'),
    found && meta('property', 'og:url', url),
    meta('property', 'og:title', p.share ?? p.title.replace(/ \| SLUXPOP$/, '')),
    meta('property', 'og:description', p.description),
    meta('property', 'og:image', l.site + picture(p.image)),
    meta('property', 'og:image:width', '1200'),
    meta('property', 'og:image:height', '630'),
    meta('property', 'og:image:alt', p.alt),
    meta('name', 'twitter:card', 'summary_large_image'), // X reads the rest from og:
    meta('name', 'theme-color', '#12091A'),
    '<link rel="icon" href="/favicon.png" type="image/png">',
    '<link rel="apple-touch-icon" href="/apple-touch-icon.png">',
  ]
    .filter(Boolean)
    .join('\n  ')
    .concat(found && !p.noindex ? data(path, p, l) : '');
}
