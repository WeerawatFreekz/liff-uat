// npm run check:i18n: every Thai text customers can see, in the app and in the
// API's answers, has its English and Chinese in
// apps/api/internal/apptexts/texts.json. The staff screen
// is in Thai on purpose.
import { readFileSync } from 'node:fs';

const read = (p) => readFileSync(new URL(p, import.meta.url), 'utf8').replaceAll('\r\n', '\n');
const api = (name) => read(`../api/internal/httpapi/${name}.go`);
const thai = (s) => /[฀-๿]/.test(s);
const all = (s, re) => [...s.matchAll(re)].map((m) => m[1]);
const noComments = (s) => s.replace(/^\s*\/\/.*$/gm, '');

const texts = {};
for (const s of JSON.parse(read('../api/internal/apptexts/texts.json'))) for (const x of s.texts) texts[x.th] = [x.en, x.zh];

const need = new Map(); // text -> where
const add = (where, list) => list.filter(thai).forEach((s) => need.set(s, where));

const main = noComments(read('src/main.js'));
const staff = main.slice(main.indexOf('const STAFF'), main.indexOf('const homeSeen'));
const app = main.replace(staff, '') + noComments(read('src/human.js')) + noComments(read('src/shoppage.js')) + noComments(read('src/badges.js'));
add('app', all(app, /'((?:[^'\\\n]|\\.)*)'/g));
add('app', all(staff, /[^\w]t\('([^']*)'/g));
// Written into a template they would never be translated.
for (const line of app.split('\n')) if (thai(line.replace(/'(?:[^'\\]|\\.)*'/g, '').replace(/\s\/\/ .*/, ''))) need.set(line.trim(), 'app, not in quotes');

for (const f of ['users', 'picture', 'human', 'middleware']) add(f, all(noComments(api(f)).replace(/\s\/\/ .*/g, ''), /"([^"\n]*)"/g).map((s) => s.replace('%d', '2')).filter((s) => !s.includes('%s'))); // %s: the SMS, sent in English from there
for (const f of ['campaigns', 'home', 'search', 'near', 'redeem', 'provinces', 'shoppage']) {
  // Admin endpoints are in some of these files: only the customers' part.
  const s = api(f).replace(/\nfunc \([^)]*\) admin[\s\S]*?\n}\n/g, '\n');
  add(f, all(s, /writeErr\(.*"([^"]*)"\)/g));
}
add('provinces', all(api('provinces').split('var regions')[1].split('var provinceOrder')[0], /"([^"]*)"/g));
add('home', all(api('home').split('var defaultShelves')[1].split('\n}')[0], /Title: "([^"]*)"/g));

const problems = [];
for (const [s, where] of need) if (!Object.hasOwn(texts, s)) problems.push(`no translation (${where}): ${s}`);
for (const [s, list] of Object.entries(texts)) {
  if (list.length !== 2 || list.some((x) => !x || thai(x))) problems.push(`not translated: ${s}`);
  for (const v of s.match(/\{\w+\}/g) ?? []) if (!list.every((x) => x.includes(v))) problems.push(`${v} is missing: ${s}`);
}
console.log(problems.length ? problems.join('\n') : `${need.size} texts, all in English and Chinese`);
process.exitCode = problems.length ? 1 : 0;
