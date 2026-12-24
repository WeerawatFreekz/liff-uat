// Cutting a picture to the shape it is shown in: moved with a finger, zoomed
// with two or the slider. The same as the app's (apps/liff/src/crop.js), for a
// square logo and a wide cover.
import { useEffect, useRef, useState } from 'react';

const WORK = 2400; // longest side kept in memory while cropping
const MOST = 4; // times closer than the whole picture

// As a data: address on purpose: the page's Content-Security-Policy has no blob:.
export async function openPicture(file: File): Promise<HTMLImageElement> {
  const im = new Image();
  im.src = await new Promise<string>((ok, no) => {
    const r = new FileReader();
    r.onload = () => ok(String(r.result));
    r.onerror = () => no(r.error);
    r.readAsDataURL(file);
  });
  await im.decode();
  if (!im.naturalWidth || !im.naturalHeight) throw new Error('empty picture');
  return im;
}

type Point = { x: number; y: number };
const spread = ([a, b]: Point[]) => Math.hypot(a.x - b.x, a.y - b.y);
const middle = (l: Point[]) => ({ x: l.reduce((n, p) => n + p.x, 0) / l.length, y: l.reduce((n, p) => n + p.y, 0) / l.length });

export function Crop({
  im,
  ratio,
  out,
  use,
  close,
}: {
  im: HTMLImageElement;
  ratio: number; // width ÷ height
  out: number; // widest picture sent, in pixels
  use: (jpeg: string) => void; // base64
  close: () => void;
}) {
  const dialog = useRef<HTMLDialogElement>(null);
  const stage = useRef<HTMLDivElement>(null);
  const photo = useRef<HTMLCanvasElement>(null);
  const [zoom, setZoom] = useState(1);
  // What is seen: a part of the picture, in its own pixels. cx, cy: its middle.
  const v = useRef({ W: 1, H: 1, whole: 1, zoom: 1, cx: 0, cy: 0 });
  const fingers = useRef(new Map<number, Point>());

  const width = () => v.current.whole / v.current.zoom;
  const unit = () => width() / (stage.current?.clientWidth || 1); // picture pixels in one on the screen
  const show = () => {
    const s = v.current;
    const [w, h] = [width() / 2, width() / ratio / 2];
    s.cx = Math.min(s.W - w, Math.max(w, s.cx));
    s.cy = Math.min(s.H - h, Math.max(h, s.cy));
    const k = 1 / unit();
    if (photo.current) photo.current.style.transform = `translate(${(w - s.cx) * k}px, ${(h - s.cy) * k}px) scale(${k})`;
    setZoom(s.zoom);
  };
  const zoomTo = (z: number, at?: Point) => {
    const s = v.current;
    const box = stage.current!;
    const [dx, dy] = at ? [at.x - box.clientWidth / 2, at.y - box.clientHeight / 2] : [0, 0];
    const before = unit();
    s.zoom = Math.min(MOST, Math.max(1, z));
    s.cx += dx * (before - unit());
    s.cy += dy * (before - unit());
    show();
  };
  const at = (e: { clientX: number; clientY: number }) => {
    const r = stage.current!.getBoundingClientRect();
    return { x: e.clientX - r.left, y: e.clientY - r.top };
  };

  useEffect(() => {
    // A copy of the size needed: dragging a 12-megapixel photo is slow on a phone.
    const k = Math.min(1, WORK / Math.max(im.naturalWidth, im.naturalHeight));
    const c = photo.current!;
    const W = (c.width = Math.max(1, Math.round(im.naturalWidth * k)));
    const H = (c.height = Math.max(1, Math.round(im.naturalHeight * k)));
    const g = c.getContext('2d')!;
    g.fillStyle = '#fff'; // a see-through PNG becomes JPEG
    g.fillRect(0, 0, W, H);
    g.drawImage(im, 0, 0, W, H);
    v.current = { W, H, whole: Math.min(W, H * ratio), zoom: 1, cx: W / 2, cy: H / 2 };
    dialog.current!.showModal();
    show();
    const box = stage.current!;
    const wheel = (e: WheelEvent) => {
      e.preventDefault();
      zoomTo(v.current.zoom * Math.exp(-e.deltaY / 400), at(e));
    };
    box.addEventListener('wheel', wheel, { passive: false });
    const turned = new ResizeObserver(show);
    turned.observe(box);
    return () => {
      box.removeEventListener('wheel', wheel);
      turned.disconnect();
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [im, ratio]);

  const move = (e: React.PointerEvent) => {
    const all = fingers.current;
    if (!all.has(e.pointerId)) return;
    const before = [...all.values()];
    all.set(e.pointerId, at(e));
    const now = [...all.values()];
    const [a, b] = [middle(before), middle(now)];
    v.current.cx -= (b.x - a.x) * unit();
    v.current.cy -= (b.y - a.y) * unit();
    if (now.length === 2 && spread(before) > 0) zoomTo((v.current.zoom * spread(now)) / spread(before), b);
    else show();
  };
  const lift = (e: React.PointerEvent) => fingers.current.delete(e.pointerId);
  const key = (e: React.KeyboardEvent) => {
    const step = { ArrowLeft: [-1, 0], ArrowRight: [1, 0], ArrowUp: [0, -1], ArrowDown: [0, 1] }[e.key];
    if (!step) return;
    e.preventDefault();
    v.current.cx += step[0] * width() * 0.05;
    v.current.cy += step[1] * width() * 0.05;
    show();
  };
  const cut = () => {
    const s = v.current;
    const [w, h] = [width(), width() / ratio];
    const c = document.createElement('canvas');
    c.width = Math.round(Math.min(out, w));
    c.height = Math.round(c.width / ratio);
    c.getContext('2d')!.drawImage(photo.current!, s.cx - w / 2, s.cy - h / 2, w, h, 0, 0, c.width, c.height);
    use(c.toDataURL('image/jpeg', 0.88).split(',')[1]);
  };

  return (
    <dialog ref={dialog} className="crop" aria-labelledby="crop-title" onClose={close}>
      <h2 id="crop-title">จัดรูปให้พอดี</h2>
      <p className="muted small">ลากเพื่อเลื่อน ใช้สองนิ้วหรือแถบด้านล่างเพื่อซูม</p>
      <div
        ref={stage}
        className="crop-stage"
        style={{ aspectRatio: String(ratio) }}
        tabIndex={0}
        role="group"
        aria-label="เลื่อนรูปด้วยนิ้ว หรือปุ่มลูกศร"
        onPointerDown={(e) => {
          if (fingers.current.size >= 2) return;
          e.currentTarget.setPointerCapture(e.pointerId);
          fingers.current.set(e.pointerId, at(e));
        }}
        onPointerMove={move}
        onPointerUp={lift}
        onPointerCancel={lift}
        onKeyDown={key}
      >
        <canvas ref={photo} className="crop-photo" aria-hidden="true" />
      </div>
      <label className="crop-zoom">
        ซูม
        <input type="range" min={1} max={MOST} step={0.01} value={zoom} onChange={(e) => zoomTo(+e.target.value)} />
      </label>
      <div className="row">
        <button className="btn" type="button" onClick={cut}>
          ใช้รูปนี้
        </button>
        <button className="btn ghost" type="button" onClick={close}>
          ยกเลิก
        </button>
      </div>
    </dialog>
  );
}
