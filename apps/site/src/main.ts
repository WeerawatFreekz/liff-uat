import '@fontsource-variable/anuphan';
import '@fontsource/ibm-plex-sans-thai/600.css';
import './styles.css';
import { ic } from './icons';
import { fmt } from './plans';

const $ = <T extends Element = HTMLElement>(s: string) => document.querySelector<T>(s);
const reduce = matchMedia('(prefers-reduced-motion: reduce)').matches;

// Mobile menu.
const hdr = $('#hdr');
const mb = $('#menuBtn');
mb?.addEventListener('click', () => {
  const open = hdr!.classList.toggle('open');
  mb.setAttribute('aria-expanded', String(open));
  mb.innerHTML = ic(open ? 'x' : 'menu');
});
if ($('#mcta')) document.body.classList.add('has-mcta');

// Hero: numbers count up once, then the coupon is "claimed".
function heroMotion() {
  const btn = $('#phBtn');
  if (!btn) return;
  const done = () => {
    btn.classList.add('got');
    btn.innerHTML = ic('check') + 'รับสิทธิ์แล้ว';
  };
  if (reduce) return done();
  document.querySelectorAll<HTMLElement>('[data-count]').forEach((el) => {
    const to = Number(el.dataset.count);
    const suf = el.dataset.suffix || '';
    const t0 = performance.now();
    const step = (now: number) => {
      const k = Math.min(1, (now - t0) / 1000);
      el.textContent = fmt(Math.round(to * (1 - Math.pow(1 - k, 3)))) + suf;
      if (k < 1) requestAnimationFrame(step);
    };
    el.textContent = '0' + suf;
    requestAnimationFrame(step);
  });
  setTimeout(() => {
    $('#cTop')?.classList.add('tear');
    done();
  }, 1300);
}
heroMotion();

const applyForm = $<HTMLFormElement>('#apply');
if (applyForm) import('./apply').then((m) => m.bindApply(applyForm));

if ($('#cout')) import('./calc').then((m) => m.bindCalc(document.body.dataset.signup || ''));
