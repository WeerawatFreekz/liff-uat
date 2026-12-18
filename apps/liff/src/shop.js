// "?shop=<invitation>": a shop SLUXPOP has let through fills in its details and
// follows what becomes of it. The invitation works once; "?shop" alone shows how
// far it has come, or goes on with the form.
// Loaded only when opened, so customers do not download it. In Thai on
// purpose, like the staff screen: it is for shops in Thailand.
//
// The owner signs in as a customer does; that phone number is the shop's.
// Rules: docs/shop-links-rules.md.
import './shop.css';
import { NEAR, about, metresBetween, whereLabel } from './where.js';

const CATEGORIES = [
  ['food', 'อาหาร'],
  ['drink', 'กาแฟและเครื่องดื่ม'],
  ['dessert', 'ขนมและของหวาน'],
  ['beauty', 'ความงามและสปา'],
  ['fashion', 'แฟชั่น'],
  ['travel', 'โรงแรม ที่พัก และท่องเที่ยว'],
  ['lifestyle', 'ไลฟ์สไตล์และบันเทิง'],
  ['other', 'อื่นๆ'],
];
const TERMS = [
  'ให้ส่วนลดตามคูปองที่เปิดไว้ กับลูกค้าทุกคนที่ทำตามเงื่อนไข',
  'ข้อมูลถูกต้อง และผู้สมัครมีสิทธิ์ทำแทนธุรกิจนี้',
  'SLUXPOP ใช้ชื่อ รูป และที่ตั้ง เพื่อแสดงให้ลูกค้าเห็นและช่วยโปรโมตได้',
  'ชื่อลิงก์เป็นของ SLUXPOP ใช้ได้ระหว่างที่ร่วมกับเรา',
];
const OTHER = '-'; // not in the list
const PHOTO_SIDE = 1600;
const APPLY_URL = `${import.meta.env?.VITE_SITE_URL || 'https://sluxpop.com'}/apply/`;

// What is typed so far, until sent: opening Google Maps may close this page.
export const DRAFT = 'shopDraft';
const readDraft = () => {
  try {
    return JSON.parse(sessionStorage.getItem(DRAFT)) || null;
  } catch {
    return null;
  }
};
const keepDraft = (d) => {
  try {
    sessionStorage.setItem(DRAFT, JSON.stringify(d));
  } catch {
    // private mode: not kept
  }
};

// A Google Maps link, or the two numbers it copies.
export function parsePosition(text) {
  const n = '(-?\\d{1,3}(?:\\.\\d+)?)';
  for (const re of [
    new RegExp(`^\\s*\\(?\\s*${n}\\s*,\\s*${n}\\s*\\)?\\s*$`),
    new RegExp(`!3d${n}!4d${n}`),
    new RegExp(`[?&](?:q|query|ll|destination|center)=${n}(?:,|%2C)\\s*${n}`, 'i'),
    new RegExp(`@${n},${n}`),
  ]) {
    const m = text.match(re);
    if (m && Math.abs(+m[1]) <= 90 && Math.abs(+m[2]) <= 180) return { lat: +m[1], lng: +m[2] };
  }
  return null;
}

// kit: the helpers of main.js (it loads this file, so this one cannot import it).
export async function shopView(kit) {
  const { h, render, spinner, api, errorView, state } = kit;
  const shown = render(spinner());
  try {
    const [{ invite, gone, wrongPhone }, list, options, regions] = await Promise.all([
      openInvite(kit),
      api('/shop/applications'),
      api('/shop/options'),
      api('/provinces'),
    ]);
    if (!shown()) return;
    if (wrongPhone) return wrongPhoneView(kit, wrongPhone); // the link is kept for the right number
    state.shopInvite = ''; // answered: from now on the account has it
    const ctx = { ...kit, invite, options, regions, home: () => shopView(kit) };
    const last = list[0];
    const open = last?.status === 'pending' || last?.status === 'changes'; // one at a time
    if (open) statusView(ctx, last);
    else if (invite) formView(ctx);
    else if (last && !gone) statusView(ctx, last);
    else needInviteView(ctx, gone);
  } catch (e) {
    if (shown()) errorView(e);
  }
}

// The invitation in the link, or the one this account opened before.
async function openInvite({ api, state }) {
  if (state.shopInvite.length < 20) return api('/shop/invite'); // "?shop", or the old "?shop=1"
  try {
    return await api('/shop/invite', { method: 'POST', body: { token: state.shopInvite } });
  } catch (e) {
    if (e.code === 'invite_phone') return { invite: null, wrongPhone: e.thai || e.message };
    if (e.code !== 'invite_gone') throw e;
    return { invite: null, gone: e.thai || e.message };
  }
}

const applyLink = ({ h }, label) => h('a', { class: 'btn secondary', href: APPLY_URL, target: '_blank', rel: 'noopener' }, label);

// gone: why the link does not work; none = they came without one.
function needInviteView(ctx, gone) {
  const { h, render, icon } = ctx;
  const title = h('h1', { tabIndex: -1 }, gone ? 'ลิงก์เชิญใช้ไม่ได้' : 'เริ่มด้วยลิงก์เชิญ');
  render(
    header(ctx),
    h(
      'section',
      { class: `card stack shop-status ${gone ? 'changes' : ''}`, role: 'status' },
      h('div', { class: 'icon' }, icon(gone ? 'alert' : 'search')),
      title,
      h('p', null, gone || 'กรอกใบสมัครสั้นๆ ก่อน เมื่อผ่านแล้วทีมงาน SLUXPOP จะส่งลิงก์ให้กรอกข้อมูลต่อ'),
    ),
    gone ? null : applyLink(ctx, 'ไปกรอกใบสมัคร'),
  );
  title.focus({ preventScroll: true });
}

// The link is good, but for another number than the one signed in.
function wrongPhoneView(ctx, why) {
  const { h, render, icon, state, busy, switchPhone } = ctx;
  const title = h('h1', { tabIndex: -1 }, 'เบอร์ไม่ตรงกับใบสมัคร');
  const btn = h('button', { class: 'btn', type: 'button', onclick: () => (busy(btn, true, 'กำลังออกจากระบบ…'), switchPhone()) }, 'เข้าด้วยเบอร์ในใบสมัคร');
  render(
    header(ctx),
    h(
      'section',
      { class: 'card stack shop-status changes', role: 'status' },
      h('div', { class: 'icon' }, icon('alert')),
      title,
      h('p', null, why),
      state.user?.phone ? h('p', { class: 'muted' }, `ตอนนี้เข้าสู่ระบบด้วยเบอร์ ${state.user.phone}`) : null,
    ),
    btn,
  );
  title.focus({ preventScroll: true });
}

const header = ({ h, topbar, homeView }) => topbar({ label: '‹ หน้าแรก', fn: homeView });
const categoryName = (id) => CATEGORIES.find(([c]) => c === id)?.[1] ?? '';
const whereText = (a) => [a.where, a.inPlace && a.floor, a.where?.endsWith(a.province) ? '' : a.province].filter(Boolean).join(' · ');

function summary({ h, framed }, a) {
  const row = (k, v) => (v ? [h('dt', null, k), h('dd', null, v)] : []);
  return h(
    'section',
    { class: 'card stack' },
    a.photoUrl ? framed(a.photoUrl, 'wide shop-photo') : null,
    h('h2', null, a.shopName),
    h(
      'dl',
      { class: 'shop-facts' },
      row('ประเภท', categoryName(a.category)),
      row('ที่ตั้ง', whereText(a)),
      row('เวลา', a.hours),
      row('ผู้ดูแล', a.contactName),
      row('LINE OA', a.lineOa),
      row('ชื่อลิงก์', a.linkName && `/s/${a.linkName}`),
    ),
  );
}

function statusView(ctx, a) {
  const { h, render, icon } = ctx;
  const say = {
    pending: ['pending', 'search', 'ส่งแล้ว รอ SLUXPOP ตรวจ', 'ลูกค้ายังไม่เห็นจนกว่าจะอนุมัติ เปิดหน้านี้อีกครั้งเพื่อดูผล'],
    changes: ['changes', 'alert', 'มีจุดที่ต้องแก้ก่อนอนุมัติ', a.note],
    approved: ['ok', 'check', 'อนุมัติแล้ว คุณอยู่ใน SLUXPOP แล้ว', 'ขั้นต่อไปคือลงคูปองใบแรก ทีมงาน SLUXPOP จะช่วยลงให้'],
    rejected: ['no', 'alert', 'ยังไม่ผ่านการอนุมัติ', a.note],
  }[a.status];
  const [tone, pic, title, text] = say;
  const title2 = h('h1', { tabIndex: -1 }, title);
  render(
    header(ctx),
    h('section', { class: `card stack shop-status ${tone}`, role: 'status' }, h('div', { class: 'icon' }, icon(pic)), title2, h('p', null, text)),
    a.status === 'changes' ? h('button', { class: 'btn', type: 'button', onclick: () => formView(ctx, a) }, 'แก้ไขข้อมูล') : null,
    summary(ctx, a),
    a.status === 'rejected' || a.status === 'approved'
      ? applyLink(ctx, a.status === 'approved' ? 'สมัครอีกแห่ง' : 'สมัครใหม่')
      : null,
    a.status === 'pending' ? h('button', { class: 'btn secondary', type: 'button', onclick: ctx.home }, 'ดูผลล่าสุด') : null,
  );
  title2.focus({ preventScroll: true });
}

// old: the application to change; none = a new one, begun with what the invitation knows.
function formView(ctx, old) {
  const { h, render, api, busy, state, options, regions, framed, invite } = ctx;
  const draftId = old?.id ?? invite.id;
  const kept = readDraft();
  const v = kept && kept.id === draftId ? kept.v : { inPlace: false, ...(old ?? invite) };
  if (old && v === kept?.v) v.note = old.note;
  const keep = () => keepDraft({ id: draftId, v: values() });

  const text = (props) => h('input', { type: 'text', class: 'shop-input', autocomplete: 'off', ...props });
  const field = (label, input, hint) => h('label', { class: 'field' }, label, input, hint ? h('span', { class: 'hint' }, hint) : null);
  const choose = (first, groups, value, extra) => {
    const el = h('select', null, h('option', { value: '' }, first), extra ? h('option', { value: OTHER }, extra) : null, ...groups);
    el.value = value || '';
    if (el.selectedIndex < 0) el.value = ''; // the one they had is no longer in the list
    return el;
  };
  const byProvince = (list) =>
    [...new Set(list.map((x) => x.province))].map((p) =>
      h('optgroup', { label: p }, ...list.filter((x) => x.province === p).map((x) => h('option', { value: x.id }, x.name))),
    );

  const name = text({ value: v.shopName || '', maxLength: 60, autocomplete: 'organization' });
  const category = choose('เลือกประเภท', CATEGORIES.map(([id, label]) => h('option', { value: id }, label)), v.category);
  const place = choose('เลือกห้างหรือตลาด', byProvince(options.places), (!v.nearPlace && v.placeId) || (v.placeOther ? OTHER : ''), 'ไม่มีในรายการ');
  const placeOther = text({ value: v.placeOther || '', maxLength: 80 });
  const floor = text({ value: v.floor || '', maxLength: 40, placeholder: 'เช่น ชั้น G ล็อก 12' });
  const province = choose('เลือกจังหวัด', regions.map((r) => h('optgroup', { label: r.name }, ...r.provinces.map((p) => h('option', null, p)))), v.province);
  const hours = text({ value: v.hours || '', maxLength: 100, placeholder: 'เช่น ทุกวัน 08:00–20:00 หรือ 24 ชั่วโมง' });
  const contact = text({ value: v.contactName || '', maxLength: 60, autocomplete: 'name' });
  const lineOa = text({ value: v.lineOa || '', maxLength: 31, placeholder: '@padaeng', autocapitalize: 'none', spellcheck: false });
  const terms = h('input', { type: 'checkbox' });
  const err = h('p', { class: 'err', role: 'alert' });
  const btn = h('button', { class: 'btn', type: 'submit' }, old ? 'ส่งให้ตรวจอีกครั้ง' : 'ส่งให้ตรวจ');

  // ---- where the shop is
  let inPlace = !!v.inPlace;
  const sited = (on, title, note) => {
    const pick = h('input', { type: 'radio', name: 'sited', checked: inPlace === on, onchange: () => setWhere(on) });
    return h('label', null, pick, h('span', null, title, h('small', null, note)));
  };
  const siteGroup = h(
    'fieldset',
    { class: 'field' },
    h('legend', null, 'สถานที่ตั้ง'),
    h(
      'div',
      { class: 'shop-kind' },
      sited(false, 'นอกห้าง', 'เช่น โรงแรม คลินิก ตึกแถว'),
      sited(true, 'ในห้างหรือตลาด', 'เลือกชื่อจากรายการด้านล่าง'),
    ),
  );
  const provinceField = field('จังหวัด', province);
  const placeOtherField = field('ชื่อห้างหรือตลาด', placeOther);
  const inBox = h('div', { class: 'stack' }, field('ห้างหรือตลาด', place), placeOtherField);
  const floorField = field('ชั้นหรือล็อก (ไม่บังคับ)', floor);
  const pin = v.lat != null ? { lat: v.lat, lng: v.lng } : {};
  const pinText = h('p', { class: 'hint', role: 'status' });
  const pinPaste = text({ placeholder: 'วางลิงก์ Google Maps', inputmode: 'url', 'aria-label': 'วางลิงก์ Google Maps ของสถานที่' });
  const pinBtn = h('button', { class: 'btn secondary', type: 'button', onclick: hereNow }, 'ใช้ตำแหน่งที่ฉันอยู่ตอนนี้');
  const pinGroup = h(
    'fieldset',
    { class: 'field' },
    h('legend', null, 'ตำแหน่งบนแผนที่'),
    h('p', { class: 'hint' }, 'ถ้าอยู่ที่นั่นตอนนี้ให้กดปุ่ม หรือวางลิงก์จาก Google Maps'),
    pinBtn,
    pinPaste,
    pinText,
  );

  // On the street: the district, the stations by the pin, or a spot people know.
  let local = null; // the province's districts; null = not loaded
  let stations = v.stations ?? []; // ids of those ticked
  let picked = stations.length > 0 || !!v.district; // the shop has said where it is: the pin no longer does it for them
  const district = h('select', { onchange: () => (tambon.replaceChildren(), fillLocal()) });
  const tambon = h('select');
  const spot = h('select');
  const spotOther = text({ value: v.areaOther || '', maxLength: 80, placeholder: 'เช่น ชื่อถนน หรือชื่อที่คนแถวนั้นเรียก' });
  const districtLabel = h('span', null, 'เขตหรืออำเภอ');
  const districtField = h('label', { class: 'field' }, districtLabel, district);
  const tambonField = field('ตำบล (ไม่บังคับ)', tambon);
  const spotField = field('จุดที่ลูกค้ารู้จัก (ไม่บังคับ)', spot);
  const spotOtherField = field('ชื่อจุดใกล้เคียง', spotOther);
  const stationList = h('div', { class: 'shop-stations' });
  const stationGroup = h(
    'fieldset',
    { class: 'field' },
    h('legend', null, 'สถานีใกล้เคียง'),
    h('p', { class: 'hint' }, 'เลือกสถานีที่ลูกค้าเดินมาได้จริง ระยะวัดเป็นเส้นตรง'),
    stationList,
  );
  const localErr = h('p', { class: 'hint bad', role: 'status' });
  const seen = h('p', { class: 'shop-seen', role: 'status' });
  const streetProvince = h('div');
  const otherProvince = h('div');
  const outBox = h('div', { class: 'stack' }, streetProvince, localErr, districtField, tambonField, stationGroup, spotField, spotOtherField, seen);

  const options1 = (first, list, value) => {
    const el = [h('option', { value: '' }, first), ...list.map((x) => h('option', null, x))];
    return [el, list.includes(value) ? value : ''];
  };
  // want: what to choose in them, when known.
  function fillLocal(want = {}) {
    const unit = local?.unit ?? 'เขตหรืออำเภอ';
    districtLabel.textContent = unit;
    const [ds, dv] = options1(`เลือก${unit}`, local?.districts.map((x) => x.name) ?? [], want.district ?? district.value);
    district.replaceChildren(...ds);
    district.value = dv;
    const [ts, tv] = options1('ไม่ระบุตำบล', local?.districts.find((x) => x.name === dv)?.tambons ?? [], want.tambon ?? tambon.value);
    tambon.replaceChildren(...ts);
    tambon.value = tv;
    const here = (x) => x.province === province.value && x.district === dv;
    const value = want.spot ?? spot.value;
    spot.replaceChildren(
      h('option', { value: '' }, 'ไม่ระบุ'),
      ...(dv ? options.places.filter(here).map((x) => h('option', { value: `p:${x.id}` }, `ใกล้${x.name}`)) : []),
      ...(dv ? options.areas.filter(here).map((x) => h('option', { value: `a:${x.id}` }, x.name)) : []),
      h('option', { value: OTHER }, 'ไม่มีในรายการ'),
    );
    spot.value = value;
    if (spot.selectedIndex < 0) spot.value = '';
    where();
  }
  async function loadLocal(want) {
    const name = province.value;
    local = null;
    localErr.textContent = '';
    fillLocal();
    if (!name) return;
    try {
      const got = await api(`/apply/options?province=${encodeURIComponent(name)}`);
      if (province.value !== name) return; // another one since
      local = got;
      fillLocal(want);
    } catch {
      if (province.value === name) localErr.replaceChildren('โหลดรายชื่อไม่ได้ ', h('button', { class: 'linkish', type: 'button', onclick: () => loadLocal(want) }, 'ลองใหม่'));
    }
  }
  const nearPin = () =>
    pin.lat == null
      ? []
      : options.stations
          .map((x) => ({ ...x, metres: metresBetween(pin, x) }))
          .filter((x) => x.metres <= NEAR)
          .sort((a, b) => a.metres - b.metres)
          .slice(0, 5);
  // The pin moved: offer the stations by it.
  function showStations() {
    const list = nearPin();
    if (pin.lat != null) {
      const before = stations.length;
      stations = stations.filter((id) => list.some((x) => x.id === id));
      if (before && !stations.length) {
        picked = false; // those were of somewhere else: let them see what it is now
        setEditing(true);
      }
      if (!picked && list.length) stations = [list[0].id];
    }
    stationList.replaceChildren(
      ...list.map((x) => {
        const box = h('input', { type: 'checkbox', checked: stations.includes(x.id) });
        box.addEventListener('change', () => {
          picked = true;
          stations = box.checked ? [...stations, x.id] : stations.filter((id) => id !== x.id);
          if (stations.length > 3) {
            box.checked = false;
            stations.pop();
          }
        });
        return h(
          'label',
          null,
          box,
          h('span', { class: 'shop-dots', 'aria-hidden': 'true' }, ...x.lines.map((i) => h('i', { style: `background:${options.lines[i].color}` }))),
          h('span', null, x.title),
          h('small', null, `ประมาณ ${about(x.metres)}`),
        );
      }),
    );
    // Nothing said yet about where: the closest station knows.
    if (list.length && !province.value) {
      province.value = list[0].province;
      loadLocal({ district: list[0].district });
    } else if (list.length && !district.value && province.value === list[0].province) fillLocal({ district: list[0].district });
    where();
  }
  const street = () => {
    const id = spot.value.slice(2);
    const byStation = stations.length > 0;
    const waiting = !local && province.value === v.province; // the list is still loading: keep what they had
    const kind = byStation ? '' : spot.value;
    return {
      province: province.value,
      district: waiting ? v.district : district.value,
      tambon: waiting ? v.tambon : tambon.value,
      stations,
      nearPlace: kind.startsWith('p:'),
      placeId: kind.startsWith('p:') ? id : '',
      areaId: kind.startsWith('a:') ? id : '',
      areaOther: kind === OTHER ? spotOther.value.trim() : '',
    };
  };

  function where() {
    inBox.hidden = !inPlace;
    outBox.hidden = inPlace;
    floorField.hidden = !inPlace;
    pinGroup.hidden = inPlace;
    placeOtherField.hidden = place.value !== OTHER;
    (inPlace ? otherProvince : streetProvince).append(provinceField);
    provinceField.hidden = inPlace && place.value !== OTHER;
    otherProvince.hidden = provinceField.hidden; // or it leaves a gap
    tambonField.hidden = !district.value || !!local?.stations.length;
    stationGroup.hidden = !stationList.children.length;
    spotField.hidden = !district.value || stations.length > 0;
    spotOtherField.hidden = spotField.hidden || spot.value !== OTHER;
    const s = street();
    const named = (list, id) => list.find((x) => x.id === id)?.name;
    const label = whereLabel({
      ...s,
      town: local?.town,
      stations: options.stations.filter((x) => stations.includes(x.id)).sort((a, b) => stations.indexOf(a.id) - stations.indexOf(b.id)).map((x) => x.title),
      near: named(options.places, s.placeId),
      spot: named(options.areas, s.areaId) ?? s.areaOther,
    });
    seen.hidden = !label;
    seen.replaceChildren('ลูกค้าจะเห็น: ', h('b', null, label));
    const mall = place.value === OTHER ? placeOther.value.trim() : named(options.places, place.value);
    const at = inPlace ? mall : label;
    const inProvince = inPlace ? options.places.find((x) => x.id === place.value)?.province || province.value : s.province;
    const row = (k, text) => (text ? [h('dt', null, k), h('dd', null, text)] : []);
    facts.replaceChildren(
      ...row('ชื่อ', name.value.trim()),
      ...row('ประเภท', categoryName(category.value)),
      ...row('ที่ตั้ง', [at, at?.endsWith(inProvince) ? '' : inProvince].filter(Boolean).join(' · ')),
      ...row('ผู้ดูแล', contact.value.trim()),
      ...row('เบอร์', state.user?.phone),
    );
  }

  // ---- what they said before, to look over; open to change it
  const facts = h('dl', { class: 'shop-facts' });
  const known = v.shopName && v.category && v.contactName && (v.inPlace ? v.placeId || v.placeOther : v.province && v.district);
  let editing = !!old || !known;
  const editBox = h(
    'div',
    { class: 'stack shop-edit' },
    field('ชื่อร้านหรือธุรกิจ', name),
    field('ประเภทธุรกิจ', category),
    siteGroup,
    inBox,
    otherProvince,
    outBox,
    field('ชื่อผู้ดูแล', contact, 'ใช้ติดต่อเท่านั้น ลูกค้าไม่เห็น'),
  );
  const editBtn = h('button', { class: 'linkish', type: 'button', onclick: () => finishEditing() });
  function setEditing(on) {
    editing = on;
    editBox.hidden = !on;
    facts.hidden = on;
    editBtn.textContent = on ? 'เสร็จแล้ว' : 'แก้ไข';
    editBtn.setAttribute('aria-expanded', String(on));
  }
  function finishEditing() {
    const bad = editing && missing();
    if (bad && editBox.contains(bad[1])) return complain(bad);
    err.textContent = '';
    where();
    setEditing(!editing);
  }
  function complain([, el, message]) {
    err.textContent = message;
    if (editBox.contains(el)) setEditing(true);
    el.focus();
  }
  function setWhere(on) {
    inPlace = on;
    where();
    keep();
  }
  function showPin(say = '', bad = false) {
    pinText.classList.toggle('bad', bad);
    if (say || pin.lat == null) return pinText.replaceChildren(say);
    pinText.replaceChildren(
      'ได้ตำแหน่งแล้ว ',
      h('a', { href: `https://www.google.com/maps/search/?api=1&query=${pin.lat},${pin.lng}`, target: '_blank', rel: 'noopener' }, 'ตรวจว่าหมุดตรงจุด'),
      pin.accuracy > 100 ? ` (อาจคลาดเคลื่อนราว ${Math.round(pin.accuracy)} เมตร)` : '',
    );
  }
  function hereNow() {
    if (!navigator.geolocation) return showPin('เครื่องนี้บอกตำแหน่งไม่ได้ วางลิงก์จาก Google Maps แทน', true);
    busy(pinBtn, true, 'กำลังหาตำแหน่ง…');
    navigator.geolocation.getCurrentPosition(
      ({ coords }) => {
        busy(pinBtn, false);
        Object.assign(pin, { lat: +coords.latitude.toFixed(6), lng: +coords.longitude.toFixed(6), accuracy: coords.accuracy });
        pinPaste.value = '';
        showPin();
        showStations();
        keep();
      },
      () => {
        busy(pinBtn, false);
        showPin('หาตำแหน่งไม่ได้ อนุญาตให้ใช้ตำแหน่ง หรือวางลิงก์จาก Google Maps แทน', true);
      },
      { enableHighAccuracy: true, timeout: 15_000, maximumAge: 0 },
    );
  }
  pinPaste.addEventListener('input', () => {
    if (!pinPaste.value.trim()) return showPin();
    const at = parsePosition(pinPaste.value);
    if (at) {
      Object.assign(pin, at, { accuracy: 0 });
      showPin();
      showStations();
    } else if (/goo\.gl\/|g\.co\//i.test(pinPaste.value)) showPin('ลิงก์แบบย่อไม่มีตำแหน่งในลิงก์ เปิดลิงก์ในเบราว์เซอร์ก่อน แล้วคัดลอกลิงก์ยาวมาวาง', true);
    else showPin('อ่านตำแหน่งไม่ได้ ใช้ลิงก์ของสถานที่จาก Google Maps', true);
  });

  // ---- the shopfront's picture
  let photoUrl = v.photoUrl || '';
  const photoBox = h('div');
  const file = h('input', { type: 'file', accept: 'image/*', hidden: true, onchange: upload });
  const photoBtn = h('button', { class: 'btn secondary', type: 'button', onclick: () => file.click() });
  const photoErr = h('p', { class: 'err', role: 'alert' });
  function showPhoto() {
    photoBox.replaceChildren(...(photoUrl ? [framed(photoUrl, 'wide shop-photo', { alt: 'รูปหน้าร้านหรืออาคาร' })] : []));
    photoBtn.textContent = photoUrl ? 'เปลี่ยนรูป' : 'ถ่ายหรือเลือกรูป';
  }
  async function upload() {
    const f = file.files[0];
    file.value = '';
    if (!f) return;
    photoErr.textContent = '';
    busy(photoBtn, true, 'กำลังอัปโหลด…');
    try {
      photoUrl = (await api('/shop/photo', { method: 'POST', body: { data: await smallJPEG(f, PHOTO_SIDE) } })).url;
      keep();
    } catch (e) {
      photoErr.textContent = e.thai || e.message;
    }
    busy(photoBtn, false);
    showPhoto();
  }

  // ---- sending it
  function values() {
    const other = (el, box) => (el.value === OTHER ? box.value : '');
    const id = (el) => (el.value === OTHER ? '' : el.value);
    return {
      shopName: name.value,
      category: category.value,
      inPlace,
      ...(inPlace
        ? { placeId: id(place), placeOther: other(place, placeOther), floor: floor.value, province: place.value === OTHER ? province.value : '' }
        : { ...street(), placeOther: '', floor: '' }),
      lat: inPlace ? null : (pin.lat ?? null),
      lng: inPlace ? null : (pin.lng ?? null),
      photoUrl,
      hours: hours.value,
      contactName: contact.value,
      lineOa: lineOa.value.trim(),
    };
  }
  // The first thing missing, and where it is.
  function missing() {
    const empty = (el) => !el.value.trim();
    return [
      [empty(name), name, 'กรุณาใส่ชื่อร้านหรือธุรกิจ'],
      [empty(category), category, 'กรุณาเลือกประเภทธุรกิจ'],
      [inPlace && empty(place), place, 'กรุณาเลือกห้างหรือตลาด'],
      [inPlace && place.value === OTHER && empty(placeOther), placeOther, 'กรุณาใส่ชื่อห้างหรือตลาด'],
      [!provinceField.hidden && empty(province), province, 'กรุณาเลือกจังหวัด'],
      [!inPlace && empty(district), district, `กรุณาเลือก${local?.unit ?? 'เขตหรืออำเภอ'}`],
      [!spotOtherField.hidden && !inPlace && empty(spotOther), spotOther, 'กรุณาใส่ชื่อจุดใกล้เคียง'],
      [empty(contact), contact, 'กรุณาใส่ชื่อผู้ดูแล'],
      [options.photo && !photoUrl, photoBtn, 'กรุณาใส่รูปหน้าร้านหรืออาคาร'],
      [!inPlace && pin.lat == null, pinBtn, 'กรุณาใส่ตำแหน่งบนแผนที่'],
      [empty(hours), hours, 'กรุณาใส่เวลาเปิดปิด'],
      [!terms.checked, terms, 'กรุณายอมรับข้อตกลงร้านค้า'],
    ].find(([is]) => is);
  }
  async function send(e) {
    e.preventDefault();
    const bad = missing();
    if (bad) return complain(bad);
    err.textContent = '';
    busy(btn, true, 'กำลังส่ง…');
    try {
      const list = await api(`/shop/applications${old ? `/${old.id}` : ''}`, { method: old ? 'PUT' : 'POST', body: { ...values(), terms: true, inviteId: old ? undefined : invite.id } });
      sessionStorage.removeItem(DRAFT);
      statusView(ctx, list[0]);
    } catch (x) {
      busy(btn, false);
      err.textContent = x.thai || x.message;
    }
  }

  render(
    header(ctx),
    h(
      'form',
      { class: 'card stack shop-form', onsubmit: send, novalidate: true, oninput: keep, onchange: () => (where(), keep()) },
      h(
        'div',
        null,
        h('h1', null, old ? 'แก้ไขข้อมูล' : 'เติมข้อมูลอีกนิด'),
        old ? null : h('p', { class: 'muted' }, 'ตรวจข้อมูลจากใบสมัคร แล้วเติมส่วนที่ยังขาด'),
      ),
      old?.note ? h('p', { class: 'shop-note' }, `SLUXPOP ขอให้แก้: ${old.note}`) : null,
      h('section', { class: 'shop-review' }, h('div', { class: 'row' }, h('h2', null, old ? 'ข้อมูลธุรกิจ' : 'ข้อมูลจากใบสมัคร'), editBtn), facts, editBox),
      h('h2', null, old ? 'ข้อมูลเพิ่มเติม' : 'ข้อมูลที่ขอเพิ่ม'),
      options.photo ? h('fieldset', { class: 'field' }, h('legend', null, 'รูปหน้าร้านหรืออาคาร'), h('p', { class: 'hint' }, 'ให้เห็นป้ายชื่อ'), photoBox, photoBtn, file, photoErr) : null,
      pinGroup,
      floorField,
      field('เวลาเปิดปิด', hours),
      field('LINE OA (ไม่บังคับ)', lineOa),
      h('details', { class: 'shop-terms' }, h('summary', null, 'อ่านข้อตกลงร้านค้า'), h('ul', null, ...TERMS.map((x) => h('li', null, x)))),
      h('label', { class: 'check' }, terms, h('span', null, 'ยอมรับข้อตกลงร้านค้า')),
      err,
      btn,
    ),
  );
  setEditing(editing);
  province.addEventListener('change', () => loadLocal());
  loadLocal({
    district: v.district ?? '',
    tambon: v.tambon ?? '',
    spot: v.nearPlace && v.placeId ? `p:${v.placeId}` : v.areaId ? `a:${v.areaId}` : v.areaOther ? OTHER : '',
  });
  showPin();
  showStations();
  showPhoto();
}

// smallJPEG: a photo from a phone is far larger than needed.
async function smallJPEG(file, side) {
  const url = URL.createObjectURL(file);
  try {
    const im = new Image();
    im.src = url;
    await im.decode();
    const k = Math.min(1, side / Math.max(im.naturalWidth, im.naturalHeight));
    const c = document.createElement('canvas');
    c.width = Math.max(1, Math.round(im.naturalWidth * k));
    c.height = Math.max(1, Math.round(im.naturalHeight * k));
    const g = c.getContext('2d');
    g.fillStyle = '#fff';
    g.fillRect(0, 0, c.width, c.height);
    g.drawImage(im, 0, 0, c.width, c.height);
    return c.toDataURL('image/jpeg', 0.88).split(',')[1];
  } catch {
    throw new Error('รองรับเฉพาะไฟล์รูปภาพ');
  } finally {
    URL.revokeObjectURL(url);
  }
}
