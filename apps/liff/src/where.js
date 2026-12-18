// How far a station is, and how customers read where a shop is. The label
// follows the same rules as the API's (httpapi/geo.go): change them together.
const BANGKOK = 'กรุงเทพมหานคร';
export const NEAR = 1000; // metres: stations offered

export function metresBetween(a, b) {
  const r = Math.PI / 180;
  const h = Math.sin(((b.lat - a.lat) * r) / 2) ** 2 + Math.cos(a.lat * r) * Math.cos(b.lat * r) * Math.sin(((b.lng - a.lng) * r) / 2) ** 2;
  return 6371000 * 2 * Math.asin(Math.min(1, Math.sqrt(h)));
}

// 340 -> "350 ม.": a pin is not exact to the metre.
export const about = (m) => `${Math.max(50, Math.round(m / 50) * 50).toLocaleString('th-TH')} ม.`;

// stations: their titles; spot: a road or area; near: a mall it is near; town: the district customers call "ในเมือง".
export function whereLabel({ province, district, tambon, stations = [], spot, near, town }) {
  if (stations.length) return stations.join(' และ ');
  const place = near ? `ใกล้${near}` : spot;
  const d = province === BANGKOK && district ? `เขต${district}` : district;
  if (place) return d ? `${place}, ${d}` : place;
  if (tambon) return `${tambon}, ${d}`;
  return district && district === town ? `ในเมือง${province}` : d || '';
}
