// The QR sign for a shop's door or tables, drawn as a picture ready to print.
// The Admin Console draws the same one from this file. What the QR says is in
// docs/shop-links-rules.md.

export interface Dots {
  size: number;
  data: ArrayLike<number | boolean>; // qrcode's create(...).modules
}
export interface Sign {
  shop: string;
  branch: string; // "" = the shop has no branches
  code: string;
  dots: Dots;
  logo: HTMLImageElement | null;
}

// A4 at 300 dots an inch; A6 to A4 have the same shape.
const W = 1050;
const H = 1485;
const PRINT = 2480 / W;
const FONT = "'Anuphan Variable', 'Noto Sans Thai', 'Leelawadee UI', Thonburi, 'Noto Sans SC', 'Microsoft YaHei', sans-serif";

function drawDots(g: CanvasRenderingContext2D, dots: Dots, x: number, y: number, side: number) {
  const at = (i: number) => Math.round((i * side) / dots.size); // whole pixels: no thin lines between
  g.fillStyle = '#000';
  for (let r = 0; r < dots.size; r++)
    for (let c = 0; c < dots.size; c++)
      if (dots.data[r * dots.size + c]) g.fillRect(x + at(c), y + at(r), at(c + 1) - at(c), at(r + 1) - at(r));
}

// Words in the middle, smaller when they would not fit, cut when even that is too long.
function line(g: CanvasRenderingContext2D, text: string, y: number, size: number, least: number, k: number, weight = 400) {
  const most = (W - 120) * k;
  let px = size;
  const fit = () => ((g.font = `${weight} ${px * k}px ${FONT}`), g.measureText(text).width <= most);
  while (!fit() && px > least) px -= 2;
  let t = text;
  while (t && g.measureText(t === text ? t : `${t}…`).width > most) t = [...t].slice(0, -1).join('');
  g.fillText(t === text ? t : `${t}…`, (W / 2) * k, y * k);
}

export function drawSign(s: Sign, scale = PRINT): HTMLCanvasElement {
  const k = scale;
  const c = document.createElement('canvas');
  c.width = Math.round(W * k);
  c.height = Math.round(H * k);
  const g = c.getContext('2d')!;
  g.fillStyle = '#fff';
  g.fillRect(0, 0, c.width, c.height);
  g.fillStyle = '#e11d48';
  g.fillRect(0, 0, c.width, Math.round(392 * k));

  const [cx, cy, r] = [(W / 2) * k, 122 * k, 78 * k];
  g.save();
  g.beginPath();
  g.arc(cx, cy, r, 0, Math.PI * 2);
  g.fillStyle = '#fff';
  g.fill();
  g.textAlign = 'center';
  if (s.logo) {
    g.clip();
    const side = Math.min(s.logo.naturalWidth, s.logo.naturalHeight);
    g.drawImage(s.logo, (s.logo.naturalWidth - side) / 2, (s.logo.naturalHeight - side) / 2, side, side, cx - r, cy - r, r * 2, r * 2);
  } else {
    g.fillStyle = '#be123c';
    g.font = `700 ${84 * k}px ${FONT}`;
    g.textBaseline = 'middle';
    g.fillText(([...s.shop].find((x) => /[\p{L}\p{N}]/u.test(x)) ?? '').toUpperCase(), cx, cy + 4 * k);
  }
  g.restore();

  g.textAlign = 'center';
  g.fillStyle = '#fff';
  line(g, s.shop, s.branch ? 284 : 306, 68, 40, k, 700);
  if (s.branch) line(g, `สาขา${s.branch}`, 346, 38, 26, k);
  g.fillStyle = '#16181d';
  line(g, 'สแกนรับคูปอง', 502, 72, 72, k, 700);
  g.fillStyle = '#5f6673';
  line(g, 'Scan for coupons   扫码领取优惠券', 566, 36, 36, k);
  drawDots(g, s.dots, Math.round(205 * k), Math.round(630 * k), Math.round(640 * k));
  g.fillStyle = '#16181d';
  line(g, 'เปิดกล้องมือถือหรือ LINE แล้วสแกน', 1352, 36, 36, k, 600);
  g.fillStyle = '#5f6673';
  line(g, `คูปองให้บริการโดย SLUXPOP   รหัสป้าย ${s.code}`, 1424, 28, 28, k);
  return c;
}

// The QR alone, with the white edge scanners need.
export function drawQR(dots: Dots, side = 1200): HTMLCanvasElement {
  const c = document.createElement('canvas');
  c.width = c.height = side;
  const g = c.getContext('2d')!;
  g.fillStyle = '#fff';
  g.fillRect(0, 0, side, side);
  const edge = Math.round((side * 4) / (dots.size + 8));
  drawDots(g, dots, edge, edge, side - edge * 2);
  return c;
}

// The shop's logo from our own address, so the finished picture can be saved.
export async function loadLogo(answer: Promise<{ data: string }>): Promise<HTMLImageElement | null> {
  try {
    const { data } = await answer;
    if (!data) return null;
    const im = new Image();
    im.src = data;
    await im.decode();
    return im;
  } catch {
    return null; // the sign shows the first letter instead
  }
}

export function savePNG(c: HTMLCanvasElement, name: string) {
  const a = document.createElement('a');
  a.href = c.toDataURL('image/png');
  a.download = `${name}.png`;
  a.click();
}
