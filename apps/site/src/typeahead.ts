// typeahead turns a long <select> (77 provinces) into a box to type in, with
// the matches under it. The select stays, hidden, and keeps the value: code
// reads and sets select.value, listens to its change and calls its focus() as
// before. Its first option (value '') is "nothing chosen": the box's
// placeholder. The app has the same in apps/liff/src/typeahead.js: change both.

// What people call a province, for its name.
const ALSO: Record<string, string> = {
  กรุงเทพมหานคร: 'กทม กทม. bkk',
  นครราชสีมา: 'โคราช korat',
  พระนครศรีอยุธยา: 'กรุงเก่า',
  ฉะเชิงเทรา: 'แปดริ้ว',
  นครศรีธรรมราช: 'เมืองคอน',
};
// Compared without spaces and tone marks, which are easy to miss on a phone.
const plain = (s: string) => s.toLowerCase().replace(/[\s.่-๋์]/g, '');
const bare = (s: string) => plain(s.trim().replace(/^(จังหวัด|อำเภอ|ตำบล|แขวง|เขต|จ\.|อ\.|ต\.)\s*(?=.)/, ''));
const typedByHand = () => matchMedia('(pointer: coarse)').matches;
let count = 0;

// none: what nothing found says. blank: its first option can be chosen too.
export function typeahead(select: HTMLSelectElement, { none = 'ไม่พบ ลองพิมพ์คำอื่น', blank = false } = {}) {
  const id = `ta${++count}`;
  const make = <K extends keyof HTMLElementTagNameMap>(tag: K, props: object) => Object.assign(document.createElement(tag), props);
  const input = make('input', { type: 'text', autocomplete: 'off', autocapitalize: 'none', spellcheck: false, enterKeyHint: 'done' });
  const list = make('ul', { id, hidden: true });
  const set = (el: Element, attrs: Record<string, string>) => Object.entries(attrs).forEach(([k, v]) => el.setAttribute(k, v));
  set(input, { role: 'combobox', 'aria-autocomplete': 'list', 'aria-expanded': 'false', 'aria-controls': id });
  set(list, { role: 'listbox' });
  if (select.id) {
    input.id = `${select.id}Q`;
    document.querySelector(`label[for="${select.id}"]`)?.setAttribute('for', input.id);
  }
  const box = make('div', { className: 'ta' });
  select.replaceWith(box);
  box.append(input, list, select); // the input first: a label around it is the input's
  select.hidden = true;

  const own = Object.getOwnPropertyDescriptor(HTMLSelectElement.prototype, 'value')!;
  const value = (): string => own.get!.call(select);
  const show = () => {
    input.placeholder = select.options[0]?.text ?? '';
    input.value = value() ? (select.selectedOptions[0]?.text ?? '') : '';
  };
  Object.defineProperty(select, 'value', {
    configurable: true,
    get: value,
    set(v: string) {
      own.set!.call(select, v);
      if (list.hidden) show();
    },
  });
  select.focus = () => input.focus();
  // Filled later, or with another list. Not while someone is typing.
  new MutationObserver(() => (list.hidden ? show() : fill())).observe(select, { childList: true, subtree: true });

  let at = -1; // the row the arrow keys are on
  let typing = false; // false = just opened: every row, whatever the box says
  const rows = () => [...list.querySelectorAll<HTMLElement>('[role=option]')];
  function found(text: string) {
    const q = plain(text);
    const b = bare(text);
    const all = [...select.options].slice(1);
    if (!q) return all;
    const rank = (o: HTMLOptionElement) => {
      const names = [o.text, o.value, ...(ALSO[o.value]?.split(' ') ?? [])].map(plain);
      if (names.some((n) => n === q || n === b)) return 0;
      if (names.some((n) => n.startsWith(q) || n.startsWith(b))) return 1;
      return names.some((n) => n.includes(q) || n.includes(b)) ? 2 : 3;
    };
    return all
      .map((o): [number, HTMLOptionElement] => [rank(o), o])
      .filter(([r]) => r < 3)
      .sort((x, y) => x[0] - y[0])
      .map(([, o]) => o);
  }
  function mark(i: number) {
    const all = rows();
    at = i;
    all.forEach((r, n) => r.classList.toggle('on', n === i));
    if (all[i]) {
      input.setAttribute('aria-activedescendant', all[i].id);
      // Only the list: scrollIntoView would move the page too.
      const top = all[i].offsetTop;
      if (top < list.scrollTop) list.scrollTop = top;
      else if (top + all[i].offsetHeight > list.scrollTop + list.clientHeight)
        list.scrollTop = top + all[i].offsetHeight - list.clientHeight;
    } else input.removeAttribute('aria-activedescendant');
  }
  function fill() {
    const text = typing ? input.value : '';
    const asked = plain(text);
    const options = found(text);
    if (blank && !asked && select.options[0]) options.unshift(select.options[0]);
    const now = value();
    let group = '';
    list.replaceChildren();
    options.forEach((o, i) => {
      const of = (o.parentElement as HTMLOptGroupElement | null)?.label ?? '';
      if (!asked && of !== group) list.append(make('li', { className: 'ta-group', role: 'presentation', textContent: of }));
      group = of;
      const row = make('li', { id: `${id}-${i}`, textContent: o.text });
      set(row, { role: 'option', 'aria-selected': String(o.value === now) });
      row.addEventListener('click', (e) => {
        e.preventDefault(); // or the label around it clicks the box again
        pick(o);
      });
      list.append(row);
    });
    if (!options.length) list.append(make('li', { className: 'ta-none', role: 'status', textContent: none }));
    list.scrollTop = 0;
    mark(asked && options.length ? 0 : !asked && now ? options.findIndex((o) => o.value === now) : -1);
  }
  function open() {
    if (!list.hidden || select.disabled) return;
    typing = false;
    list.hidden = false;
    input.setAttribute('aria-expanded', 'true');
    fill();
    // The keyboard takes half of a phone's screen: the box to the top of the rest.
    if (typedByHand()) setTimeout(() => !list.hidden && box.scrollIntoView({ block: 'start' }), 300);
  }
  function close() {
    list.hidden = true;
    input.setAttribute('aria-expanded', 'false');
    input.removeAttribute('aria-activedescendant');
    show();
  }
  function pick(o: HTMLOptionElement) {
    const changed = o.value !== value();
    own.set!.call(select, o.value);
    close();
    if (typedByHand()) input.blur(); // puts the keyboard away
    if (changed) select.dispatchEvent(new Event('change', { bubbles: true }));
  }

  input.addEventListener('click', () => {
    if (!list.hidden) return;
    open();
    input.select(); // typing replaces what was chosen
  });
  input.addEventListener('input', () => {
    open();
    typing = true;
    fill();
  });
  // The box's own change is not a choice: the select says that.
  input.addEventListener('change', (e) => e.stopPropagation());
  input.addEventListener('keydown', (e) => {
    const shut = list.hidden;
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault();
      if (shut) return open();
      const n = rows().length;
      if (n) mark((at + (e.key === 'ArrowDown' ? 1 : at < 0 ? 0 : -1) + n) % n);
    } else if (e.key === 'Enter' && !e.isComposing) {
      e.preventDefault(); // not the form's
      if (!shut) rows()[at]?.click();
    } else if (e.key === 'Escape' && !shut) {
      e.stopPropagation(); // not the sheet around it
      close();
    }
  });
  list.addEventListener('mousedown', (e) => e.preventDefault()); // keeps the focus, so a tap is not lost to blur
  input.addEventListener('blur', () => {
    if (list.hidden) return;
    const text = input.value;
    const hits = found(text);
    // Left without choosing: emptied means nothing, a whole name or the only
    // match means that one, and anything else leaves it as it was.
    if (!typing) close();
    else if (!text.trim()) pick(select.options[0]);
    else if (hits.length === 1 || (hits[0] && plain(hits[0].text) === bare(text))) pick(hits[0]);
    else close();
  });
  show();
  return box;
}
