// Narrowing the campaign list: words, status, category and shop.
import { categories, type Campaign, type Phase } from './api';
import { phaseLabel } from './ShopCoupons';

export interface Filters {
  text: string;
  phase: Phase | '';
  category: string; // NONE = campaigns without one
  shop: string; // workspace id
  series: string; // campaign (group of coupons); NONE = coupons without one
}
export const noFilters: Filters = { text: '', phase: '', category: '', shop: '', series: '' };
export const isFiltered = (f: Filters) => !!(f.text.trim() || f.phase || f.category || f.shop || f.series);

const NONE = '-';
const PHASES: Phase[] = ['open', 'upcoming', 'full', 'draft', 'closed'];
const num = (n: number) => n.toLocaleString('th-TH');
const seriesOf = (c: Campaign) => c.series || NONE;
const categoryOf = (c: Campaign) => c.category || NONE;
export const categoryName = (id: string) => categories.find(([c]) => c && c === id)?.[1] ?? '';

/** Campaigns that fit; `but` leaves one filter out, to count what its choices would give. */
export function fits(list: Campaign[], f: Filters, but?: keyof Filters): Campaign[] {
  const words = f.text.toLowerCase().split(/\s+/).filter(Boolean);
  return list.filter((c) => {
    if (but !== 'phase' && f.phase && c.phase !== f.phase) return false;
    if (but !== 'category' && f.category && categoryOf(c) !== f.category) return false;
    if (but !== 'series' && f.series && seriesOf(c) !== f.series) return false;
    if (but !== 'shop' && f.shop && c.workspaceId !== f.shop) return false;
    const text = [c.title, c.workspaceName, categoryName(c.category), c.series, ...c.provinces, ...c.branches.flatMap((b) => [b.name, b.place]), ...(c.tags ?? [])].join(' ').toLowerCase();
    return words.every((w) => text.includes(w));
  });
}

const count = (list: Campaign[], key: (c: Campaign) => string) => {
  const m = new Map<string, number>();
  for (const c of list) m.set(key(c), (m.get(key(c)) ?? 0) + 1);
  return (id: string) => m.get(id) ?? 0;
};

export function CampaignFilters({
  list,
  value: f,
  onChange,
}: {
  list: Campaign[];
  value: Filters;
  onChange: (f: Filters) => void;
}) {
  const set = (part: Partial<Filters>) => onChange({ ...f, ...part });
  const phases = fits(list, f, 'phase');
  const inPhase = count(phases, (c) => c.phase);
  const inCategory = count(fits(list, f, 'category'), categoryOf);
  const inSeries = count(fits(list, f, 'series'), seriesOf);
  const series = [...new Set([...list.map(seriesOf), ...(f.series ? [f.series] : [])])]
    .filter((id) => inSeries(id) || id === f.series)
    .sort((a, b) => Number(a === NONE) - Number(b === NONE) || a.localeCompare(b, 'th'));
  const inShop = count(fits(list, f, 'shop'), (c) => c.workspaceId);
  // Only choices that lead somewhere, and the one chosen now.
  const cats = [...categories.filter(([id]) => id), [NONE, 'ไม่ระบุหมวด']].filter(([id]) => inCategory(id) || id === f.category);
  const shops = [...new Map(list.map((c) => [c.workspaceId, c.workspaceName]))]
    .filter(([id]) => inShop(id) || id === f.shop)
    .sort((a, b) => a[1].localeCompare(b[1], 'th'));

  return (
    <div className="card campaign-filters">
      <div className="fields">
        <input
          type="search"
          aria-label="ค้นหาคูปอง"
          placeholder="ค้นหาชื่อคูปอง ร้าน แคมเปญ สาขา จังหวัด หรือแท็ก"
          value={f.text}
          onChange={(e) => set({ text: e.target.value })}
        />
        <select aria-label="แคมเปญ" className={f.series && 'on'} value={f.series} onChange={(e) => set({ series: e.target.value })}>
          <option value="">ทุกแคมเปญ</option>
          {series.map((id) => (
            <option key={id} value={id}>
              {id === NONE ? 'ไม่อยู่ในแคมเปญ' : id} ({num(inSeries(id))})
            </option>
          ))}
        </select>
        <select
          aria-label="หมวดหมู่"
          className={f.category && 'on'}
          value={f.category}
          onChange={(e) => set({ category: e.target.value })}
        >
          <option value="">ทุกหมวด</option>
          {cats.map(([id, label]) => (
            <option key={id} value={id}>
              {label} ({num(inCategory(id))})
            </option>
          ))}
        </select>
        <select aria-label="ร้าน" className={f.shop && 'on'} value={f.shop} onChange={(e) => set({ shop: e.target.value })}>
          <option value="">ทุกร้าน</option>
          {shops.map(([id, name]) => (
            <option key={id} value={id}>
              {name} ({num(inShop(id))})
            </option>
          ))}
        </select>
      </div>
      <div className="chips" role="group" aria-label="สถานะ">
        <button aria-pressed={!f.phase} onClick={() => set({ phase: '' })}>
          ทั้งหมด <span>{num(phases.length)}</span>
        </button>
        {PHASES.map((p) => (
          <button key={p} aria-pressed={f.phase === p} onClick={() => set({ phase: f.phase === p ? '' : p })}>
            {phaseLabel[p]} <span>{num(inPhase(p))}</span>
          </button>
        ))}
      </div>
    </div>
  );
}
