// cropSheet: the picture in its frame, to be moved with a finger and zoomed
// with two (or the slider), so the person sees what will be kept. In Thai on
// purpose: only for shops (shop.js).
const WORK = 2400; // longest side kept in memory while cropping
const MOST = 4; // times closer than the whole picture

// im: from openPicture. use(base64 JPEG) is called with what is in the frame:
// ratio is its width over its height, out the most pixels across.
export function cropSheet({ h, sheet }, im, use, { ratio = 1, out = 1200 } = {}) {
  // A copy of the size needed: dragging a 12-megapixel photo is slow on a phone.
  const k = Math.min(1, WORK / Math.max(im.naturalWidth, im.naturalHeight));
  const photo = h('canvas', { class: 'crop-photo', 'aria-hidden': 'true' });
  const W = (photo.width = Math.max(1, Math.round(im.naturalWidth * k)));
  const H = (photo.height = Math.max(1, Math.round(im.naturalHeight * k)));
  const g = photo.getContext('2d');
  g.fillStyle = '#fff'; // a see-through PNG becomes JPEG
  g.fillRect(0, 0, W, H);
  g.drawImage(im, 0, 0, W, H);

  // What is seen: a part of the picture, in its own pixels.
  const whole = Math.min(W, H * ratio);
  let zoom = 1;
  let cx = W / 2; // its middle
  let cy = H / 2;
  const side = () => whole / zoom; // across
  const tall = () => side() / ratio;
  const unit = () => side() / (stage.clientWidth || 1); // picture pixels in one on the screen

  function show() {
    const half = side() / 2;
    const up = tall() / 2;
    cx = Math.min(W - half, Math.max(half, cx));
    cy = Math.min(H - up, Math.max(up, cy));
    const s = 1 / unit();
    photo.style.transform = `translate(${(half - cx) * s}px, ${(up - cy) * s}px) scale(${s})`;
    slider.value = String(zoom);
  }
  // Zoom, keeping what is under (px, py) of the stage where it is.
  function zoomTo(z, px = stage.clientWidth / 2, py = stage.clientHeight / 2) {
    const dx = px - stage.clientWidth / 2;
    const dy = py - stage.clientHeight / 2;
    const before = unit();
    zoom = Math.min(MOST, Math.max(1, z));
    cx += dx * (before - unit());
    cy += dy * (before - unit());
    show();
  }

  const fingers = new Map();
  const spread = ([a, b]) => Math.hypot(a.x - b.x, a.y - b.y);
  const middle = (list) => ({ x: list.reduce((n, p) => n + p.x, 0) / list.length, y: list.reduce((n, p) => n + p.y, 0) / list.length });
  const at = (e) => {
    const r = stage.getBoundingClientRect();
    return { x: e.clientX - r.left, y: e.clientY - r.top };
  };
  const lift = (e) => fingers.delete(e.pointerId);
  const stage = h(
    'div',
    {
      class: ratio === 1 ? 'crop-stage' : 'crop-stage wide',
      tabIndex: 0,
      role: 'group',
      'aria-label': 'เลื่อนรูปด้วยนิ้ว หรือปุ่มลูกศร',
      onpointerdown: (e) => {
        if (fingers.size >= 2) return;
        stage.setPointerCapture(e.pointerId);
        fingers.set(e.pointerId, at(e));
      },
      onpointermove: (e) => {
        if (!fingers.has(e.pointerId)) return;
        const before = [...fingers.values()];
        fingers.set(e.pointerId, at(e));
        const now = [...fingers.values()];
        const a = middle(before);
        const b = middle(now);
        cx -= (b.x - a.x) * unit();
        cy -= (b.y - a.y) * unit();
        if (now.length === 2 && spread(before) > 0) zoomTo((zoom * spread(now)) / spread(before), b.x, b.y);
        else show();
      },
      onpointerup: lift,
      onpointercancel: lift,
      onkeydown: (e) => {
        const step = { ArrowLeft: [-1, 0], ArrowRight: [1, 0], ArrowUp: [0, -1], ArrowDown: [0, 1] }[e.key];
        if (!step) return;
        e.preventDefault();
        cx += step[0] * side() * 0.05;
        cy += step[1] * tall() * 0.05;
        show();
      },
    },
    photo,
  );
  stage.addEventListener(
    'wheel',
    (e) => {
      e.preventDefault();
      const p = at(e);
      zoomTo(zoom * Math.exp(-e.deltaY / 400), p.x, p.y);
    },
    { passive: false },
  );
  const slider = h('input', { type: 'range', min: '1', max: String(MOST), step: '0.01', 'aria-label': 'ซูม', oninput: () => zoomTo(+slider.value) });

  function cut() {
    const n = Math.round(Math.min(out, side()));
    const c = document.createElement('canvas');
    c.width = n;
    c.height = Math.round(n / ratio);
    c.getContext('2d').drawImage(photo, cx - side() / 2, cy - tall() / 2, side(), tall(), 0, 0, c.width, c.height);
    return c.toDataURL('image/jpeg', 0.88).split(',')[1];
  }
  sheet((close) => [
    h('div', null, h('h2', null, 'จัดรูปให้พอดี'), h('p', { class: 'muted small' }, 'ลากเพื่อเลื่อน ใช้สองนิ้วหรือแถบด้านล่างเพื่อซูม')),
    stage,
    h('label', { class: 'crop-zoom' }, 'ซูม', slider),
    h(
      'button',
      {
        class: 'btn',
        type: 'button',
        onclick: () => {
          const data = cut();
          close();
          use(data);
        },
      },
      'ใช้รูปนี้',
    ),
    h('button', { class: 'btn secondary', type: 'button', onclick: close }, 'ยกเลิก'),
  ]);
  show();
  new ResizeObserver(show).observe(stage); // the phone was turned
  stage.focus({ preventScroll: true });
}
