// How customers read where a shop is. The label follows the same rules as the
// API's (httpapi/geo.go): change them together.
import type { ProvinceDetail } from './api';

const BANGKOK = 'กรุงเทพมหานคร';

// stations: their titles; spot: a road or an area; near: a mall it is near.
export function whereLabel(
  p: ProvinceDetail | null,
  {
    district,
    tambon = '',
    stations = [],
    spot = '',
    near = '',
  }: { district: string; tambon?: string; stations?: string[]; spot?: string; near?: string },
): string {
  if (stations.length) return stations.join(' และ ');
  const place = near ? `ใกล้${near}` : spot;
  const d = p?.province === BANGKOK && district ? `เขต${district}` : district;
  if (place) return d ? `${place}, ${d}` : place;
  if (tambon) return `${tambon}, ${d}`;
  return district && district === p?.town ? `ในเมือง${p.province}` : d;
}
