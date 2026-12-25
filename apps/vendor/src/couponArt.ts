// A ready-made picture for a coupon: the offer in big letters on the shop's
// colour. Drawn here, so it costs nothing and is always there.
const COLOURS = [
  ['#be123c', '#fb7185'],
  ['#0b5f62', '#4fae95'],
  ['#4c3a86', '#a18fd6'],
];
export const ARTS = COLOURS.length;
const FONT = "'Anuphan Variable', 'Noto Sans Thai', 'Leelawadee UI', Thonburi, 'Noto Sans SC', sans-serif";

// Thai has no spaces between words: the browser knows where they end.
function lines(g: CanvasRenderingContext2D, text: string, most: number): string[] {
  const words =
    'Segmenter' in Intl ? [...new Intl.Segmenter('th', { granularity: 'word' }).segment(text)].map((x) => x.segment) : [...text];
  const out = [''];
  for (const w of words) {
    if (g.measureText(out[out.length - 1] + w).width > most && out[out.length - 1]) out.push(w.trimStart());
    else out[out.length - 1] += w;
  }
  return out.map((l) => l.trim()).filter(Boolean);
}

// The largest size at which it fits in so many lines, cut when even the smallest does not.
function fit(
  g: CanvasRenderingContext2D,
  text: string,
  weight: number,
  size: number,
  least: number,
  most: number,
  rows: number,
  tall: number,
) {
  for (let px = size; ; px -= 6) {
    g.font = `${weight} ${px}px ${FONT}`;
    const l = lines(g, text, most);
    const wide = l.some((x) => g.measureText(x).width > most);
    if (l.length <= rows && !wide && l.length * px * 1.25 <= tall) return { px, l };
    if (px <= least) return { px, l: l.length > rows ? [...l.slice(0, rows - 1), `${l[rows - 1]}…`] : l };
  }
}

export async function drawArt(i: number, offer: string, on: string, shop: string, side: number): Promise<string> {
  await Promise.all([document.fonts.load(`700 40px ${FONT}`, `${offer}ก%`), document.fonts.load(`500 40px ${FONT}`, `${on}ก`)]).catch(
    () => undefined,
  );
  const S = 1000;
  const c = document.createElement('canvas');
  c.width = c.height = side;
  const g = c.getContext('2d')!;
  g.scale(side / S, side / S);
  const [a, b] = COLOURS[i % ARTS];
  const bg = g.createLinearGradient(0, 0, S, S);
  bg.addColorStop(0, a);
  bg.addColorStop(1, b);
  g.fillStyle = bg;
  g.fillRect(0, 0, S, S);
  // A ticket: two bites out of its sides.
  g.fillStyle = '#fff';
  g.beginPath();
  g.roundRect(90, 150, S - 180, 610, 44);
  g.fill();
  g.fillStyle = bg;
  for (const x of [90, S - 90]) {
    g.beginPath();
    g.arc(x, 580, 38, 0, Math.PI * 2);
    g.fill();
  }
  g.strokeStyle = b;
  g.lineWidth = 5;
  g.setLineDash([16, 14]);
  g.beginPath();
  g.moveTo(150, 580);
  g.lineTo(S - 150, 580);
  g.stroke();

  g.textAlign = 'center';
  g.textBaseline = 'middle';
  const put = (text: string, weight: number, size: number, least: number, rows: number, tall: number, middle: number, colour: string) => {
    if (!text) return;
    const { px, l } = fit(g, text, weight, size, least, S - 270, rows, tall);
    g.font = `${weight} ${px}px ${FONT}`;
    g.fillStyle = colour;
    l.forEach((x, k) => g.fillText(x, S / 2, middle + (k - (l.length - 1) / 2) * px * 1.25));
  };
  put(offer, 700, 200, 66, 3, 370, 365, a);
  put(on, 500, 62, 40, 2, 130, 668, '#333842');
  put(shop, 700, 60, 36, 1, 90, 880, '#fff');
  return c.toDataURL('image/jpeg', 0.9);
}
