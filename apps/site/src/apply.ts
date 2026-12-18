// The form at /apply: one short step at a time. Each step is a history entry,
// so the phone's back button goes one step back instead of leaving the page.

type Place = { id: string; name: string; province: string };
type Options = { turnstileSiteKey: string; regions: { name: string; provinces: string[] }[]; places: Place[]; areas: Place[] };
type Picked = { kind: 'place' | 'area' | 'other'; id: string; name: string };
interface Turnstile {
  render(el: HTMLElement, opts: Record<string, unknown>): string;
  reset(id?: string | null): void;
}
declare global {
  interface Window {
    turnstile?: Turnstile;
  }
}

const LAST = 4;
const DRAFT = 'apply-draft';
const NO_NET = 'เชื่อมต่อไม่ได้ ตรวจสอบอินเทอร์เน็ตแล้วลองใหม่';
const SHOPS: [string, string][] = [
  ['1-10', '1–10'],
  ['11-50', '11–50'],
  ['51+', '51 ขึ้นไป'],
];
// What each kind of applicant is asked. 'creator' is a partner of that kind.
const WHO: Record<string, { biz: string; name: string; loc: string; size: string; sizes: [string, string][] }> = {
  shop: {
    biz: 'ร้านของคุณ',
    name: 'ชื่อร้าน',
    loc: 'ร้านอยู่ที่ไหน',
    size: 'มีกี่สาขา',
    sizes: [
      ['1', '1'],
      ['2-5', '2–5'],
      ['6+', '6 ขึ้นไป'],
    ],
  },
  creator: {
    biz: 'ช่องของคุณ',
    name: 'ชื่อที่ใช้ในโซเชียล',
    loc: 'ทำคอนเทนต์ที่ไหนบ่อยที่สุด',
    size: 'ผู้ติดตามประมาณ',
    sizes: [
      ['<10k', 'ไม่ถึง 10K'],
      ['10k-100k', '10K–100K'],
      ['100k+', '100K+'],
    ],
  },
  partner: { biz: 'ธุรกิจของคุณ', name: 'ชื่อบริษัทหรือชื่อของคุณ', loc: 'ดูแลพื้นที่ไหน', size: 'ดูแลหรือรู้จักร้านประมาณ', sizes: SHOPS },
  company: { biz: 'องค์กรของคุณ', name: 'ชื่อห้างหรือบริษัท', loc: 'สำนักงานหลักอยู่ที่ไหน', size: 'จำนวนร้านหรือสาขา', sizes: SHOPS },
};
const STEP_OF: Record<string, number> = { role: 1, kind: 1, name: 2, category: 2, channel: 2, profileUrl: 2, size: 2, province: 3, place: 3 };
const KEEP = ['role', 'kindP', 'kindC', 'name', 'category', 'channel', 'profileUrl', 'size', 'province'];

// randomUUID is missing in older in-app browsers.
const newId = () =>
  '10000000-1000-4000-8000-100000000000'.replace(/[018]/g, (c) =>
    (Number(c) ^ (crypto.getRandomValues(new Uint8Array(1))[0] & (15 >> (Number(c) / 4)))).toString(16),
  );

export function bindApply(form: HTMLFormElement) {
  const $ = <T extends HTMLElement = HTMLElement>(id: string) => document.getElementById(id) as T;
  const el = (name: string) => form.elements.namedItem(name) as HTMLInputElement; // radios: their group, .value is the chosen one
  const val = (name: string) => el(name)?.value.trim() ?? '';
  const next = $<HTMLButtonElement>('next');
  const back = $<HTMLButtonElement>('back');
  const params = new URLSearchParams(location.search);

  let step = 1;
  let options: Options | null = null;
  let picked: Picked | null = null;
  let token = '';
  let widget: string | null = null;
  let gotToken: ((t: string) => void) | null = null;
  let sending = false;
  let sendId = newId();

  const role = () => val('role');
  const kind = () => (role() === 'partner' ? val('kindP') : role() === 'company' ? val('kindC') : '');
  const who = () => (kind() === 'creator' ? 'creator' : role());

  function fit() {
    const w = who();
    for (const f of form.querySelectorAll<HTMLElement>('[data-for]')) f.hidden = f.dataset.for !== role() && f.dataset.for !== w;
    const t = WHO[w];
    if (!t) return;
    const many = w === 'shop' && ['2-5', '6+'].includes(val('size'));
    $('h2biz').textContent = t.biz;
    $('lName').textContent = t.name;
    $('h2loc').textContent = many ? 'สาขาแรกอยู่ที่ไหน' : t.loc;
    const box = $('sizes');
    if (box.dataset.of !== w) {
      box.dataset.of = w;
      $('lSize').textContent = t.size;
      box.innerHTML = t.sizes
        .map(([v, s]) => `<label class="opt"><input type="radio" name="size" value="${v.replace('<', '&lt;')}"><span>${s}</span></label>`)
        .join('');
    }
    $('sizeHint').textContent = !many
      ? ''
      : val('size') === '6+'
        ? 'ทีมงานจะโทรคุยเรื่องแพ็กเกจที่เหมาะกับหลายสาขา'
        : 'บอกแค่สาขาแรกก่อน สาขาอื่นเพิ่มได้หลังเปิดร้าน';
  }

  // ---- errors: next to the field, gone once it is changed
  function formErr(msg: string) {
    $('formErr').hidden = !msg;
    $('formErr').firstElementChild!.textContent = msg;
  }
  function showErr(name: string, msg: string) {
    const f = [...form.querySelectorAll<HTMLElement>(`[data-f="${name}"]`)].find((x) => !x.hidden);
    if (!f) return formErr(msg);
    f.classList.add('bad');
    f.querySelector('.err')!.textContent = msg;
    const more = f.closest('details');
    if (more) more.open = true;
    f.querySelector<HTMLElement>('input,select')?.focus();
  }
  function clearErr(f: Element | null) {
    f?.classList.remove('bad');
    const e = f?.querySelector('.err');
    if (e) e.textContent = '';
  }

  function check(n: number): [string, string] | null {
    const w = who();
    if (n === 1 && !role()) return ['role', 'เลือกหนึ่งข้อเพื่อไปต่อ'];
    if (n === 1 && w !== 'shop' && !kind()) return ['kind', 'เลือกหนึ่งข้อเพื่อไปต่อ'];
    if (n === 2) {
      if (!val('name')) return ['name', `กรุณาใส่${WHO[w].name}`];
      if (w === 'shop' && !val('category')) return ['category', 'กรุณาเลือกประเภทร้าน'];
      if (w === 'creator' && !val('channel')) return ['channel', 'กรุณาเลือกช่องทางหลัก'];
      if (w === 'creator' && !/^https:\/\/[^/\s]+\.[^/\s]+/.test(val('profileUrl'))) return ['profileUrl', 'กรุณาใส่ลิงก์ที่ขึ้นต้นด้วย https://'];
      if (!val('size')) return ['size', 'เลือกหนึ่งข้อ'];
    }
    if (n === 3 && !val('province')) return ['province', 'กรุณาเลือกจังหวัด'];
    if (n === 4) {
      if (!val('contactName')) return ['contactName', 'กรุณาใส่ชื่อผู้ติดต่อ'];
      if (!/^(\+?66|0)[689]\d{8}$/.test(val('phone').replace(/[\s()-]/g, '')))
        return ['phone', 'กรุณาใส่เบอร์มือถือ 10 หลัก เช่น 081 234 5678'];
      if (!el('consent').checked) return ['consent', 'กรุณาให้ความยินยอมก่อนส่ง'];
    }
    return null;
  }

  // ---- steps
  function show(n: number, focus = true) {
    step = n;
    $('flow').dataset.at = String(n);
    fit();
    formErr('');
    for (const s of form.querySelectorAll<HTMLElement>('[data-step]')) s.hidden = Number(s.dataset.step) !== n;
    [...$('stepper').children].forEach((li, i) => (li.className = i + 1 < n ? 'done' : i + 1 === n ? 'cur' : ''));
    $('stepOf').textContent = `ขั้นที่ ${n} จาก ${LAST}`;
    back.hidden = n === 1;
    next.textContent = n === LAST ? 'ส่งใบสมัคร' : 'ถัดไป';
    if (n === LAST) void mountHuman();
    if (!focus) return;
    scrollTo({ top: 0 });
    form.querySelector<HTMLElement>(`[data-step="${n}"] h2`)?.focus({ preventScroll: true });
  }
  function go(n: number) {
    history.pushState({ step: n }, '');
    show(n);
  }
  history.replaceState({ step: 1 }, '');
  addEventListener('popstate', (e) => {
    if (sending || form.hidden) return;
    const n = Number(e.state?.step) || 1;
    let to = 1; // forward again only through steps that are filled in
    while (to < n && !check(to)) to++;
    show(to);
  });
  back.addEventListener('click', () => history.back());

  // ---- places
  function pick(p: Picked | null) {
    picked = p;
    $('placePicked').hidden = !p;
    $('placeFind').hidden = !!p;
    $('placePicked').firstElementChild!.textContent = p?.name ?? '';
    $('placeList').hidden = true;
    el('aPlace').value = '';
    changed();
  }
  function find() {
    const box = $('placeList');
    const q = val('aPlace').replace(/\s+/g, ' ');
    const prov = val('province');
    box.replaceChildren();
    box.hidden = !q;
    if (!q) return;
    const add = (p: Picked, note: string) => {
      const b = document.createElement('button');
      b.type = 'button';
      const name = document.createElement('span');
      name.textContent = p.kind === 'other' ? `ใช้ชื่อ “${p.name}”` : p.name;
      const small = document.createElement('small');
      small.textContent = note;
      b.append(name, small);
      b.addEventListener('click', () => {
        pick(p);
        $('placeClear').focus();
      });
      box.append(b);
    };
    const hits = (list: Place[] = []) => list.filter((p) => (!prov || p.province === prov) && p.name.toLowerCase().includes(q.toLowerCase()));
    const places = hits(options?.places).slice(0, 5);
    const areas = hits(options?.areas).slice(0, 5 - places.length);
    for (const p of places) add({ kind: 'place', id: p.id, name: p.name }, p.province);
    for (const a of areas) add({ kind: 'area', id: a.id, name: a.name }, `ย่าน ${a.province}`);
    add({ kind: 'other', id: '', name: q }, places.length + areas.length ? 'ถ้าไม่ตรงกับรายการ' : 'ยังไม่มีในรายการ');
  }
  el('aPlace').addEventListener('input', find);
  $('placeClear').addEventListener('click', () => {
    pick(null);
    el('aPlace').focus();
  });
  el('province').addEventListener('change', () => {
    if (picked && picked.kind !== 'other') pick(null); // it was in the other province
    find();
  });

  // ---- a draft for this tab, without who to contact
  function changed() {
    sendId = newId(); // not the same form sent twice
    try {
      sessionStorage.setItem(DRAFT, JSON.stringify({ v: Object.fromEntries(KEEP.map((k) => [k, val(k)])), picked }));
    } catch {
      /* storage is off */
    }
  }
  function restore() {
    try {
      const d = JSON.parse(sessionStorage.getItem(DRAFT) || 'null');
      if (!d) return;
      for (const k of KEEP) {
        if (k === 'size') fit(); // its choices depend on the role
        if (d.v[k] && el(k)) el(k).value = d.v[k];
      }
      if (d.picked) pick(d.picked);
    } catch {
      /* an old or broken draft */
    }
  }
  form.addEventListener('input', (e) => {
    const t = e.target as HTMLInputElement;
    clearErr(t.closest('[data-f]'));
    formErr('');
    if (t.type === 'radio') fit();
    changed();
  });

  // ---- what the form chooses from, and the bot check
  let loading: Promise<void> | null = null;
  function load(): Promise<void> {
    if (options) return Promise.resolve();
    return (loading ??= fetch('/v1/apply/options')
      .then((r) => (r.ok ? r.json() : Promise.reject(new Error(String(r.status)))))
      .then((o: Options) => {
        options = o;
        for (const g of o.regions) {
          const og = document.createElement('optgroup');
          og.label = g.name;
          og.append(...g.provinces.map((p) => new Option(p, p)));
          $('aProv').append(og);
        }
      })
      .finally(() => (loading = null)));
  }
  async function mountHuman() {
    if (widget != null || !options?.turnstileSiteKey) return;
    widget = '';
    try {
      await new Promise<void>((ok, no) => {
        const s = document.createElement('script');
        s.src = 'https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit';
        s.onload = () => ok();
        s.onerror = () => {
          s.remove();
          no(new Error('turnstile'));
        };
        document.head.append(s);
      });
      widget = window.turnstile!.render($('human'), {
        sitekey: options.turnstileSiteKey,
        action: 'apply',
        appearance: 'interaction-only',
        size: 'flexible',
        theme: 'dark',
        language: 'th',
        callback: (t: string) => {
          token = t;
          gotToken?.(t);
        },
        'expired-callback': () => (token = ''),
      });
    } catch {
      widget = null; // tried again when sending
    }
  }
  function human(): Promise<string> {
    if (token) return Promise.resolve(token);
    void mountHuman();
    return new Promise((ok) => {
      const end = (t: string) => {
        clearTimeout(timer);
        gotToken = null;
        ok(t);
      };
      const timer = setTimeout(() => end(''), 25_000);
      gotToken = end;
    });
  }

  async function send() {
    sending = next.disabled = back.disabled = true;
    next.textContent = 'กำลังส่ง';
    formErr('');
    try {
      const t = options?.turnstileSiteKey ? await human() : '';
      if (options?.turnstileSiteKey && !t) return formErr('ยืนยันว่าไม่ใช่บอทไม่สำเร็จ กรุณาลองใหม่');
      const shop = role() === 'shop';
      const r = await fetch('/v1/apply', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          sendId,
          role: role(),
          kind: kind(),
          name: val('name'),
          category: val('category'),
          size: val('size'),
          channel: val('channel'),
          profileUrl: val('profileUrl'),
          province: val('province'),
          placeId: shop && picked?.kind === 'place' ? picked.id : '',
          areaId: shop && picked?.kind === 'area' ? picked.id : '',
          placeOther: !shop ? '' : picked?.kind === 'other' ? picked.name : val('aPlace'), // typed but not chosen counts too
          contactName: val('contactName'),
          phone: val('phone'),
          email: val('email'),
          lineId: val('lineId'),
          src: params.get('src') ?? '',
          consent: el('consent').checked,
          token: t,
        }),
      });
      const out = await r.json().catch(() => ({}));
      if (r.ok) return finish(out.ref);
      const field: string = out.extra?.field ?? '';
      if (!field) return formErr(out.message || 'ส่งไม่สำเร็จ กรุณาลองใหม่');
      const at = STEP_OF[field] ?? LAST;
      if (at !== step) go(at);
      showErr(field, out.message);
    } catch {
      formErr(NO_NET);
    } finally {
      sending = next.disabled = back.disabled = false;
      next.textContent = step === LAST ? 'ส่งใบสมัคร' : 'ถัดไป';
      token = ''; // it works once
      if (widget && !form.hidden) window.turnstile?.reset(widget);
    }
  }
  function finish(ref: string) {
    form.hidden = true;
    $('flow').dataset.at = '';
    form.reset();
    try {
      sessionStorage.removeItem(DRAFT);
    } catch {
      /* storage is off */
    }
    $('ref').textContent = ref;
    $('done').hidden = false;
    scrollTo({ top: 0 });
    $('done').querySelector('h2')!.focus({ preventScroll: true });
  }

  form.addEventListener('submit', async (e) => {
    e.preventDefault();
    if (next.disabled) return;
    const bad = check(step);
    if (bad) return showErr(...bad);
    if (step === LAST) return void send();
    next.disabled = true;
    try {
      await load();
      go(step + 1);
    } catch {
      formErr(NO_NET);
    } finally {
      next.disabled = false;
    }
  });

  // /apply/?as=partner opens with that answer chosen; it can be changed.
  load()
    .catch(() => {}) // asked again on "next"
    .finally(() => {
      restore();
      const as = params.get('as') ?? '';
      if (as in WHO && as !== 'creator') el('role').value = as;
      form.hidden = false;
      show(1, false);
    });
}
