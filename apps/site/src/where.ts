// "อยู่แถวไหน" on the form: the station near the shop where there is a
// railway, else the district; a shop near no station can add a mall or a road
// people know. The label is made as the API makes it (httpapi/geo.go).

import { typeahead } from './typeahead';

type Line = { system: string; name: string; color: string };
type Station = { id: string; name: string; title: string; district: string; lines: number[] };
type Province = {
  province: string;
  unit: string;
  town: string;
  districts: { name: string; tambons: string[] }[];
  lines: Line[];
  stations: Station[];
};
// kind: mall | market; '' = a road or an area.
export type Spot = { id: string; name: string; province: string; district: string; kind: string };

// What was chosen so far. spot.id '' = typed, not in our list.
export type Chosen = {
  station: string;
  district: string;
  tambon: string;
  spot: Pick<Spot, 'id' | 'name' | 'kind'> | null;
  inside: boolean | null; // of a mall: in it, or near it; null = not said yet
  byDistrict: boolean; // "ไม่มีสถานีใกล้เคียง"
};
const NOTHING: Chosen = { station: '', district: '', tambon: '', spot: null, inside: null, byDistrict: false };
const BANGKOK = 'กรุงเทพมหานคร';
const SHOWN = 30; // sub-districts and places found by a word

type Row = { text: string; note: string; lines?: number[]; pick: Partial<Chosen> };

export function bindWhere(box: HTMLElement, spots: () => Spot[], onChange: () => void) {
  const cache = new Map<string, Province>();
  let province = '';
  let p: Province | null = null;
  let s: Chosen = { ...NOTHING };
  let line = -1; // -1 = every line
  let typed = ''; // in the search box, not chosen

  const make = <K extends keyof HTMLElementTagNameMap>(tag: K, cls = '', ...kids: (Node | string)[]) => {
    const el = document.createElement(tag);
    if (cls) el.className = cls;
    el.append(...kids);
    return el;
  };
  const button = (cls: string, fn: () => void, ...kids: (Node | string)[]) => {
    const b = make('button', cls, ...kids);
    b.type = 'button';
    b.addEventListener('click', fn);
    return b;
  };
  const dots = (lines: number[] = []) =>
    lines.length
      ? [
          make(
            'span',
            'dots',
            ...lines.map((i) => {
              const d = make('i', 'dot');
              d.style.background = p!.lines[i].color;
              return d;
            }),
          ),
        ]
      : [];

  const isMall = () => !!s.spot?.kind;
  const station = () => p?.stations.find((x) => x.id === s.station);
  const districtName = (d: string) => (province === BANGKOK ? `เขต${d}` : d);
  function label(): string {
    const st = station();
    if (st) return st.title;
    const name = s.spot?.name.trim();
    if (name && isMall() && s.inside) return name;
    const spot = name ? (isMall() ? `ใกล้${name}` : name) : '';
    const d = s.district && districtName(s.district);
    if (spot) return d ? `${spot}, ${d}` : spot;
    if (s.tambon) return `${s.tambon}, ${d}`;
    return s.district && s.district === p?.town ? `ในเมือง${province}` : d;
  }

  function choose(v: Partial<Chosen>, focus = 'button') {
    s = { ...s, ...v };
    typed = '';
    draw();
    if (focus) box.querySelector<HTMLElement>(focus)?.focus();
    onChange();
  }

  // ---- rows to choose from
  const stationRow = (x: Station): Row => ({
    text: x.title,
    note: `สาย${x.lines.map((i) => p!.lines[i].name.replace(/^สาย/, '')).join(' และ')}`,
    lines: x.lines,
    pick: { station: x.id, district: x.district },
  });
  const districtRow = (d: string): Row => ({
    text: d === p!.town ? `ในเมือง${province}` : d,
    note: d === p!.town && d !== province ? `อ.${d}` : 'อำเภอ',
    pick: { district: d },
  });
  const spotRow = (x: Spot): Row => ({
    text: x.name,
    note: x.kind === 'mall' ? 'ห้าง' : x.kind ? 'ตลาด' : 'ถนนหรือย่าน',
    pick: { spot: x, district: x.district, inside: null },
  });
  function rows(list: Row[], short = false) {
    return list.map((r) => {
      const b = button('', () => choose(r.pick), ...dots(r.lines), make('span', '', r.text));
      if (!short) b.append(make('small', '', r.note));
      return b;
    });
  }
  function results(q: string): HTMLElement[] {
    const w = q
      .trim()
      .replace(/^(bts|mrt|arl|สถานี|อำเภอ|ตำบล|เขต|อ\.|ต\.)\s*/i, '')
      .toLowerCase();
    const has = (t: string) => t.toLowerCase().includes(w);
    const metro = p!.stations.length > 0;
    const onLine = (x: Station) => line < 0 || x.lines.includes(line);
    if (!w && !metro) return rows(p!.districts.map((d) => districtRow(d.name)));
    if (!w) {
      const used = p!.lines.map((_, i) => i).filter((i) => (line < 0 || line === i) && p!.stations.some((x) => x.lines.includes(i)));
      return used.flatMap((i) => {
        const l = p!.lines[i];
        return [
          make('p', '', ...dots([i]), l.system === 'ARL' ? l.name : l.system === 'สายสีแดง' ? `สาย${l.name}` : `${l.system} ${l.name}`),
          ...rows(p!.stations.filter((x) => x.lines.includes(i)).map(stationRow), true),
        ];
      });
    }
    const found = metro
      ? p!.stations.filter((x) => onLine(x) && has(x.name)).map(stationRow)
      : p!.districts.filter((d) => has(d.name) || has(districtRow(d.name).text)).map((d) => districtRow(d.name));
    found.push(
      ...spots()
        .filter((x) => x.province === province && has(x.name))
        .slice(0, SHOWN)
        .map(spotRow),
    );
    if (!metro)
      found.push(
        ...p!.districts
          .flatMap((d) =>
            d.tambons.filter(has).map((t): Row => ({ text: t, note: `ต.${t} อ.${d.name}`, pick: { district: d.name, tambon: t } })),
          )
          .slice(0, SHOWN),
      );
    const own = q.trim();
    return [...rows(found), ...rows([{ text: `ใช้ชื่อ “${own}”`, note: 'ไม่มีในรายการ', pick: { spot: { id: '', name: own, kind: '' } } }])];
  }

  // ---- the box
  const labelled = (text: string, id: string, optional = false) => {
    const l = make('label', '', text);
    l.htmlFor = id;
    if (optional) l.append(' ', make('span', 'opt-l', '(ไม่บังคับ)'));
    return l;
  };
  function inOrNear(): HTMLElement[] {
    if (!isMall()) return [];
    const word = s.spot!.kind === 'mall' ? 'ห้าง' : 'ตลาด';
    const one = (v: boolean, text: string) => {
      const b = button('', () => choose({ inside: v }, `.inout button:nth-child(${v ? 1 : 2})`), text);
      b.setAttribute('aria-pressed', String(s.inside === v));
      return b;
    };
    const g = make('div', 'inout', one(true, `อยู่ใน${word}`), one(false, 'อยู่ใกล้ๆ'));
    g.setAttribute('role', 'group');
    g.setAttribute('aria-label', 'อยู่ข้างในหรืออยู่ใกล้');
    return [g];
  }
  const preview = () => (label() && !(isMall() && s.inside === null) ? [make('p', 'seen', 'ลูกค้าจะเห็น: ', make('b', '', label()))] : []);
  const pickedBox = (text: string, note: string, lines: number[], clear: () => void) => {
    const name = make('span', '', text);
    if (note) name.append(make('small', '', note));
    return make('div', 'picked', ...dots(lines), name, button('linkish', clear, 'เปลี่ยน'));
  };

  function draw() {
    box.replaceChildren();
    if (!province) return;
    if (!p) return void box.append(make('p', 'hint', 'กำลังโหลดรายชื่อ'));
    const metro = p.stations.length > 0;
    if (metro && s.byDistrict) return drawDistrict();
    const st = station();
    if (st || s.spot || s.district) {
      const spotNote = s.spot && (s.spot.id ? (s.district ? districtName(s.district) : province) : 'ทีมงานจะตรวจชื่อนี้');
      const note = st ? stationRow(st).note : (spotNote ?? (s.tambon ? `ต.${s.tambon} อ.${s.district}` : `อ.${s.district}`));
      box.append(
        make('span', 'legend', st ? 'สถานีรถไฟฟ้าใกล้เคียง' : 'อยู่แถวไหน'),
        pickedBox(st?.title ?? s.spot?.name ?? (s.tambon || districtRow(s.district).text), note, st?.lines ?? [], () =>
          choose({ ...NOTHING }, '#aWhere'),
        ),
        ...inOrNear(),
        ...preview(),
      );
      return;
    }
    box.append(labelled(metro ? 'สถานีรถไฟฟ้าใกล้เคียง' : 'อยู่แถวไหน', 'aWhere'));
    const list = make('div', 'found tall');
    list.setAttribute('role', 'group');
    list.setAttribute('aria-label', metro ? 'สถานี' : 'อำเภอและตำบล');
    const fill = () => {
      list.replaceChildren(...results(typed));
      list.scrollTop = 0;
    };
    if (metro) {
      const chip = (i: number, ...kids: (Node | string)[]) => {
        const b = button(
          '',
          () => {
            line = i;
            for (const x of chips.children) x.setAttribute('aria-pressed', String(x === b));
            fill();
          },
          ...kids,
        );
        b.setAttribute('aria-pressed', String(line === i));
        return b;
      };
      const chips = make(
        'div',
        'rails',
        chip(-1, 'ทุกสาย'),
        ...p.lines.flatMap((l, i) => (p!.stations.some((x) => x.lines.includes(i)) ? [chip(i, ...dots([i]), l.name)] : [])),
      );
      chips.setAttribute('role', 'group');
      chips.setAttribute('aria-label', 'สายรถไฟฟ้า');
      box.append(chips);
    }
    const q = make('input');
    q.id = 'aWhere';
    q.type = 'search';
    q.maxLength = 80;
    q.autocomplete = 'off';
    q.placeholder = metro ? 'พิมพ์ชื่อสถานีหรือห้าง' : 'พิมพ์ชื่ออำเภอ ตำบล หรือห้าง';
    q.value = typed;
    q.addEventListener('input', () => {
      typed = q.value;
      fill();
    });
    box.append(q, list);
    if (metro)
      box.append(
        button('linkish swap', () => choose({ ...NOTHING, byDistrict: true }, '#aDistrictQ'), 'ไม่มีสถานีใกล้เคียง'),
        credit(),
      );
    fill();
  }

  // Some of the stations' positions are OpenStreetMap's, which asks to be named.
  function credit() {
    const a = make('a', '', 'OpenStreetMap contributors');
    a.href = 'https://www.openstreetmap.org/copyright';
    a.target = '_blank';
    a.rel = 'noopener';
    return make('p', 'hint credit', 'ข้อมูลสถานีบางส่วน © ', a);
  }

  function drawDistrict() {
    const sel = make('select');
    sel.id = 'aDistrict';
    sel.append(new Option(`เลือก${p!.unit}`, ''), ...p!.districts.map((d) => new Option(d.name, d.name)));
    sel.value = s.district;
    // Back to the box just used; on a phone that would bring the keyboard up again.
    const back = matchMedia('(pointer: coarse)').matches ? '' : '#aDistrictQ';
    sel.addEventListener('change', () => choose({ district: sel.value, spot: null, inside: null }, back));
    box.append(
      labelled(`อยู่${p!.unit}ไหน`, 'aDistrict'),
      sel,
      button('linkish swap', () => choose({ ...NOTHING }, '#aWhere'), 'กลับไปเลือกสถานี'),
    );
    typeahead(sel);
    if (!s.district) return;
    if (s.spot?.id) {
      box.append(
        make('span', 'legend', 'จุดใกล้เคียง'),
        pickedBox(s.spot.name, spotRow({ ...s.spot, province, district: s.district }).note, [], () =>
          choose({ spot: null, inside: null }, '#aNear'),
        ),
        ...inOrNear(),
        ...preview(),
      );
      return;
    }
    const near = spots().filter((x) => x.province === province && x.district === s.district);
    const own = make('input');
    own.id = 'aNear';
    own.maxLength = 80;
    own.autocomplete = 'off';
    own.placeholder = near.length ? 'หรือพิมพ์ชื่ออื่น' : 'พิมพ์ชื่อห้าง ตลาด หรือถนน';
    own.value = s.spot?.name ?? '';
    const seen = make('div', '', ...preview());
    own.addEventListener('input', () => {
      s.spot = own.value.trim() ? { id: '', name: own.value.trim(), kind: '' } : null;
      seen.replaceChildren(...preview());
      onChange();
    });
    const list = make('div', 'near', ...rows(near.map(spotRow)));
    box.append(labelled('ใกล้ที่ไหนที่คนรู้จัก', 'aNear', true), ...(near.length ? [list] : []), own, seen);
  }

  async function open(name: string) {
    province = name;
    p = cache.get(name) ?? null;
    draw();
    if (!name || p) return;
    try {
      const r = await fetch(`/v1/apply/options?province=${encodeURIComponent(name)}`);
      if (!r.ok) throw new Error(String(r.status));
      cache.set(name, await r.json());
      if (province !== name) return; // another one since
      p = cache.get(name)!;
      draw();
    } catch {
      if (province !== name) return;
      box.replaceChildren(
        make('p', 'hint', 'โหลดรายชื่อไม่ได้ ตรวจสอบอินเทอร์เน็ต'),
        button('linkish swap', () => void open(name), 'ลองใหม่'),
      );
    }
  }

  return {
    // Another province: what was chosen does not hold there.
    province(name: string, keep?: Chosen) {
      if (name === province && !keep) return;
      s = { ...NOTHING, ...keep };
      line = -1;
      typed = '';
      void open(name);
    },
    chosen: () => s,
    problem(): string {
      if (isMall() && s.inside === null) return 'เลือกว่าอยู่ข้างใน หรืออยู่ใกล้ๆ';
      if (s.station || s.district || s.spot || typed.trim()) return '';
      if (s.byDistrict) return `กรุณาเลือก${p?.unit ?? 'เขต'}`;
      return p?.stations.length ? 'เลือกสถานี หรือกด “ไม่มีสถานีใกล้เคียง”' : 'กรุณาเลือกว่าอยู่แถวไหน';
    },
    // For POST /v1/apply.
    body: () => ({
      station: s.station,
      district: s.station ? '' : s.district,
      tambon: s.tambon,
      placeId: isMall() ? s.spot!.id : '',
      nearPlace: isMall() && s.inside === false,
      areaId: !isMall() && s.spot?.id ? s.spot.id : '',
      placeOther: s.spot ? (s.spot.id ? '' : s.spot.name) : s.district || s.station ? '' : typed.trim(),
    }),
  };
}
