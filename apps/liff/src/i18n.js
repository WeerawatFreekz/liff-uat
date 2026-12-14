// The texts of the app in three languages. The Thai text is the key: it stands
// in the code where it is shown, and the API's error messages (Thai) are looked
// up here too. Coupons, shops and places are translated by the API (X-Lang).
// The list is in the API's folder, which makes the translators' Excel file of it.
import liff from '@line/liff';
import sections from '../../api/internal/apptexts/texts.json';

const TEXTS = { ', ': [', ', '、'] }; // between the names in a list
for (const s of sections) for (const x of s.texts) TEXTS[x.th] = [x.en, x.zh];

export const LANGS = [
  ['th', 'ไทย'],
  ['en', 'English'],
  ['zh', '简体中文'],
];
const LOCALES = { th: 'th-TH', en: 'en-GB', zh: 'zh-CN' };
const STORE = 'lang'; // only once they chose one themselves

// The LINE app's language until they choose. Chinese of any kind reads
// simplified; a language we do not have gets English.
function appLang() {
  let tag = '';
  try {
    tag = liff.getAppLanguage();
  } catch {
    // an older LINE
  }
  const id = (tag || navigator.language || 'th').toLowerCase().split(/[-_]/)[0];
  return LOCALES[id] ? id : 'en';
}

function saved() {
  try {
    const id = localStorage.getItem(STORE);
    return LOCALES[id] ? id : null;
  } catch {
    return null;
  }
}

let current = saved() ?? appLang();

export const lang = () => current;
export const locale = () => LOCALES[current];

// showLang: the page itself says which language it is in (screen readers, fonts).
export function showLang() {
  document.documentElement.lang = current === 'zh' ? 'zh-Hans' : current;
  // On the web the title is the one set in Admin, "SEO และการแชร์".
  if (import.meta.env?.VITE_WEB !== '1') document.title = t('รับสิทธิ์');
}

// What admins changed since this version was built (Admin, ข้อความในแอป). Never in
// the way: without an answer soon, our own texts are shown.
const changed = {};
export async function loadTexts() {
  const id = current;
  if (changed[id]) return;
  try {
    const res = await fetch(`/v1/texts/${id}`, { signal: AbortSignal.timeout?.(2500) });
    if (res.ok) changed[id] = await res.json();
  } catch {
    // offline or slow
  }
  showLang();
}

export function setLang(id) {
  current = id;
  try {
    localStorage.setItem(STORE, id);
  } catch {
    // private mode: until the app is closed
  }
  showLang();
}

// t('เหลือ {n} ครั้ง', { n: 2 }). English: [one|more] by n. A text that is not
// here (a coupon's own) comes back as it is.
export function t(thai, vars = {}) {
  let found = thai;
  if (Object.hasOwn(TEXTS, thai)) {
    const own = changed[current];
    if (own && Object.hasOwn(own, thai)) found = own[thai];
    else if (current !== 'th') found = TEXTS[thai][current === 'en' ? 0 : 1];
  }
  return found
    .replace(/\[([^|\]]*)\|([^\]]*)\]/g, (_, one, more) => (String(vars.n) === '1' ? one : more))
    .replace(/\{(\w+)\}/g, (all, k) => vars[k] ?? all);
}
