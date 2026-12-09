// Hand-drawn icons: wobbly strokes over a soft colour patch printed a little
// off the line, like a marker sketch. Static markup only (no user text).
// They take the colour and size of the text around them (1em = font size).

import ICONS from './icons.json'; // also drawn in the console (Homepage buttons)

export const ICON_NAMES = Object.keys(ICONS);

const NS = 'http://www.w3.org/2000/svg';

// icon('home') -> <svg class="ic"> with the patch and the line.
export function icon(name, cls = '') {
  const [patch, line] = ICONS[name];
  const svg = document.createElementNS(NS, 'svg');
  svg.setAttribute('viewBox', '0 0 24 24');
  svg.setAttribute('class', `ic ic-${name} ${cls}`.trim());
  svg.setAttribute('aria-hidden', 'true');
  const p = document.createElementNS(NS, 'path');
  p.setAttribute('class', 'ic-patch');
  p.setAttribute('d', patch);
  p.setAttribute('transform', 'translate(1.3 1.5)');
  const l = document.createElementNS(NS, 'path');
  l.setAttribute('class', 'ic-line');
  l.setAttribute('d', line);
  svg.append(p, l);
  return svg;
}
