// Two questions of a shop's form (shop.js): its opening hours, and the good and
// bad examples beside its pictures. In Thai on purpose, like the form.
const WEEK = ['จันทร์', 'อังคาร', 'พุธ', 'พฤหัสบดี', 'ศุกร์', 'เสาร์', 'อาทิตย์'];
const HOURS = /^(.+?) (?:24 ชั่วโมง|(\d\d:\d\d)–(\d\d:\d\d))$/;

// What was said before, when it is something the buttons can say.
function read(text) {
  const m = text.match(HOURS);
  if (!m) return null;
  const at = { full: !m[2], from: m[2] ?? '09:00', to: m[3] ?? '18:00', pick: [] };
  if (m[1] === 'ทุกวัน') return { ...at, days: 'all' };
  if (m[1] === 'จันทร์–ศุกร์') return { ...at, days: 'week' };
  const pick = m[1].split(', ').map((d) => WEEK.indexOf(d));
  return pick.includes(-1) ? null : { ...at, days: 'pick', pick };
}

// input: the field that is sent. The buttons write into it; "พิมพ์เอง" shows it.
export function hoursPicker(h, input) {
  const v = read(input.value.trim()) ?? { days: input.value.trim() ? 'own' : 'all', pick: [], full: false, from: '09:00', to: '18:00' };
  const ok = () => (v.days === 'own' ? input.value.trim().length >= 4 : (v.days !== 'pick' || v.pick.length > 0) && (v.full || (!!v.from && !!v.to && v.from !== v.to)));
  const fault = () => (v.days === 'own' ? 'กรุณาบอกวันและเวลา เช่น ทุกวัน 08:00–20:00' : v.days === 'pick' && !v.pick.length ? 'กรุณาเลือกวันที่เปิด' : 'กรุณาใส่เวลาเปิดและปิด');
  const all = [];
  const chip = (label, on, pick) => {
    const b = h('button', { class: 'shop-chip', type: 'button', onclick: () => (pick(), show(), el.dispatchEvent(new Event('change', { bubbles: true }))) }, label);
    all.push(() => b.setAttribute('aria-pressed', String(on())));
    return b;
  };
  const days = (id, label) => chip(label, () => v.days === id, () => (v.days = id));
  const week = h(
    'div',
    { class: 'shop-chips', role: 'group', 'aria-label': 'เลือกวัน' },
    ...WEEK.map((d, i) => chip(d, () => v.pick.includes(i), () => (v.pick = v.pick.includes(i) ? v.pick.filter((x) => x !== i) : [...v.pick, i].sort()))),
  );
  const time = (key) => h('input', { type: 'time', value: v[key], oninput: (e) => ((v[key] = e.target.value), write()) });
  const times = h('div', { class: 'shop-pair' }, h('label', { class: 'field' }, 'เปิด', time('from')), h('label', { class: 'field' }, 'ปิด', time('to')));
  const clock = h(
    'fieldset',
    { class: 'field' },
    h('legend', null, 'เวลา'),
    h('div', { class: 'shop-chips' }, chip('ตั้งเวลา', () => !v.full, () => (v.full = false)), chip('เปิด 24 ชั่วโมง', () => v.full, () => (v.full = true))),
    times,
  );
  const own = h('label', { class: 'field' }, 'วันและเวลา', input, h('span', { class: 'hint' }, 'ใช้เมื่อแต่ละวันเปิดไม่เท่ากัน'));
  const el = h(
    'div',
    { class: 'field stack', tabIndex: -1, role: 'group', 'aria-label': 'วันและเวลาเปิด' },
    h(
      'fieldset',
      { class: 'field' },
      h('legend', null, 'วันที่เปิด'),
      h('div', { class: 'shop-chips' }, days('all', 'ทุกวัน'), days('week', 'จันทร์ถึงศุกร์'), days('pick', 'เลือกวันเอง'), days('own', 'พิมพ์เอง')),
      week,
    ),
    clock,
    own,
  );
  function write() {
    if (v.days === 'own' || !ok()) return;
    const which = v.days === 'all' ? 'ทุกวัน' : v.days === 'week' ? 'จันทร์–ศุกร์' : v.pick.map((i) => WEEK[i]).join(', ');
    input.value = `${which} ${v.full ? '24 ชั่วโมง' : `${v.from}–${v.to}`}`;
  }
  function show() {
    for (const f of all) f();
    week.hidden = v.days !== 'pick';
    clock.hidden = v.days === 'own';
    times.hidden = v.full;
    own.hidden = v.days !== 'own';
    write();
  }
  show();
  return { el, ok, fault };
}

// ---- pictures: what works, and what goes wrong
const G = (box, inner) => `<svg viewBox="0 0 ${box}" aria-hidden="true">${inner}</svg>`;
const store = '<path fill="#cfe3ea" d="M0 0h72v72H0z"/><path fill="#9aa5ab" d="M0 58h72v14H0z"/><path fill="#fff" d="M11 28h50v32H11z"/><path fill="#2f6b4f" d="M7 16h58v14H7z"/><path fill="#7fb6c8" d="M16 36h18v13H16z"/><path fill="#6b4a34" d="M42 36h12v24H42z"/><text x="36" y="26.5" text-anchor="middle" font-size="9" font-weight="700" fill="#fff">ชื่อร้าน</text>';
const flower = '<g fill="#fff"><circle cx="36" cy="25" r="8"/><circle cx="25" cy="33" r="8"/><circle cx="47" cy="33" r="8"/><circle cx="29" cy="46" r="8"/><circle cx="43" cy="46" r="8"/></g><circle cx="36" cy="37" r="7" fill="#f3c14b"/>';
const blooms = '<path fill="#f4dfe6" d="M0 0h128v72H0z"/><path fill="#c98fa3" d="M0 58h128v14H0z"/>' + [28, 64, 100].map((x, i) => `<path stroke="#2f6b4f" stroke-width="3" d="M${x} 60V34"/><circle cx="${x}" cy="28" r="12" fill="${i % 2 ? '#d7527c' : '#f0a24b'}"/><circle cx="${x}" cy="28" r="4" fill="#fff"/>`).join('');
const GUIDE = {
  photoUrl: ['อย่างน้อย 800 × 800', [
    [1, 'หน้าร้าน เห็นป้ายชัด', G('72 72', `<g transform="translate(-14 -8) scale(1.4)">${store}</g>`)],
    [1, 'โลโก้ อยู่กลาง มีขอบเหลือ', G('72 72', '<path fill="#2f6b4f" d="M0 0h72v72H0z"/>' + flower)],
    [0, 'มืด มองป้ายไม่เห็น', G('72 72', `<g transform="translate(-14 -8) scale(1.4)">${store}</g><path fill="#0b1020" fill-opacity=".78" d="M0 0h72v72H0z"/>`)],
    [0, 'ชิดขอบ โดนวงกลมตัด', G('72 72', `<path fill="#2f6b4f" d="M0 0h72v72H0z"/><g transform="translate(-34 -36) scale(1.95)">${flower}</g>`)]]],
  coverUrl: ['อย่างน้อย 1600 × 900', [
    [1, 'สินค้าหรือบรรยากาศ อยู่กลางรูป', G('128 72', blooms)],
    [0, 'ตัวหนังสือเต็มรูป', G('128 72', '<path fill="#d7527c" d="M0 0h128v72H0z"/><g fill="#fff" text-anchor="middle" font-weight="700"><text x="64" y="20" font-size="14">ลดราคา!!!</text><text x="64" y="37" font-size="11">วันนี้เท่านั้น</text><text x="64" y="51" font-size="8">โทรจองด่วน 0X-XXX-XXXX</text><text x="64" y="64" font-size="7">เงื่อนไขเป็นไปตามที่ร้านกำหนด</text></g>')],
    [0, 'รูปแนวตั้ง โดนตัดบนล่าง', G('128 72', `<g transform="translate(0 -46) scale(1.78)">${store}</g>`)]]],
};

// key: photoUrl | coverUrl. The drawings are ours, never what someone typed.
export function pictureGuide(h, key) {
  const [size, list] = GUIDE[key];
  return h(
    'div',
    null,
    h(
      'div',
      { class: `shop-guide${key === 'photoUrl' ? ' circle' : ''}` },
      ...list.map(([good, text, art]) => {
        const fig = h('figure', { class: good ? 'good' : 'no' });
        fig.innerHTML = art;
        fig.append(h('figcaption', null, h('b', null, good ? '✓ แบบนี้ดี' : '✕ ไม่ดี'), text));
        return fig;
      }),
    ),
    h('p', { class: 'hint' }, `ขนาด${size} พิกเซล รูปจากมือถือใช้ได้`),
  );
}
