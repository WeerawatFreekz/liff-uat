// Makes public/share/*.jpg from card.html with Chrome or Edge on this computer:
//   node share/make.mjs            all of them
//   node share/make.mjs pricing    one
//   node share/make.mjs frame plain   the ones for shared coupons, kept with the API (coupon.html)
// CHROME=/path/to/chrome if it is installed somewhere else.
import { execFileSync } from 'node:child_process';
import { existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, resolve } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

const here = fileURLToPath(new URL('.', import.meta.url));
const chrome = [
  process.env.CHROME,
  'C:/Program Files/Google/Chrome/Application/chrome.exe',
  'C:/Program Files (x86)/Microsoft/Edge/Application/msedge.exe',
  '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',
  '/usr/bin/google-chrome',
].find((p) => p && existsSync(p));
if (!chrome) throw new Error('Chrome not found, set CHROME');

const all = [...readFileSync(join(here, 'card.html'), 'utf8').matchAll(/^ {4}(\w+): \[/gm)].map((m) => m[1]);
const names = process.argv.length > 2 ? process.argv.slice(2) : all;
const out = resolve(here, '../public/share');
const profile = mkdtempSync(join(tmpdir(), 'share-')); // never the person's own Chrome profile
mkdirSync(out, { recursive: true });

const run = (url, ...more) =>
  execFileSync(
    chrome,
    [
      '--headless=new',
      '--disable-gpu',
      '--no-first-run',
      `--user-data-dir=${profile}`,
      '--allow-file-access-from-files',
      '--virtual-time-budget=4000',
      ...more,
      url,
    ],
    { encoding: 'utf8', maxBuffer: 1 << 26, stdio: ['ignore', 'pipe', 'ignore'] },
  );

for (const name of names) {
  if (name === 'frame' || name === 'plain') {
    const png = resolve(here, `../../api/internal/images/share/${name}.png`);
    run(
      `${pathToFileURL(join(here, 'coupon.html'))}#${name}`,
      `--screenshot=${png}`,
      '--window-size=1200,630',
      '--hide-scrollbars',
      '--default-background-color=00000000',
    );
    console.log(name);
    continue;
  }
  const png = join(profile, `${name}.png`);
  run(`${pathToFileURL(join(here, 'card.html'))}#${name}`, `--screenshot=${png}`, '--window-size=1200,630', '--hide-scrollbars');
  // PNG to JPEG in the browser as well: no image library needed.
  const page = join(profile, 'jpg.html');
  writeFileSync(
    page,
    `<body><script>const i=new Image();i.onload=()=>{const c=document.createElement('canvas');c.width=1200;c.height=630;c.getContext('2d').drawImage(i,0,0);document.body.textContent=c.toDataURL('image/jpeg',.88)};i.src='data:image/png;base64,${readFileSync(png, 'base64')}'</script>`,
  );
  const jpg = run(pathToFileURL(page).href, '--dump-dom').match(/data:image\/jpeg;base64,([\w+/=]+)/)[1];
  writeFileSync(join(out, `${name}.jpg`), Buffer.from(jpg, 'base64'));
  console.log(name);
}
try {
  rmSync(profile, { recursive: true, force: true, maxRetries: 5, retryDelay: 300 });
} catch {
  // Chrome may still hold a file; the temp folder is cleaned by the system
}
