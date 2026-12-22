// Allocation-band construction: grain pick, NAV head pairing, fold level.
// Pure JS — the component passes windowed, chronological rows.
import { lit, weightsPct } from './series.js';

// Grain rule: the FINEST frequency the book ships is the source (flex
// pulls stamp daily points beside the monthly ones), then fold it to
// the finest level whose bars clear ALLOC_MIN_BAR px at the real plot
// width — a narrow window (≤ YTD) reads weekly/daily, a 4-year window
// still reads monthly. A fold selects a shipped literal — the LAST
// valid snapshot in the bucket — never an averaged weight.
const ALLOC_MIN_BAR = 6;

const ymd = (d) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
// Monday-start week key; local parse (toISOString would shift by TZ)
const weekKey = (s) => {
	const d = new Date(s + 'T00:00:00');
	d.setDate(d.getDate() - ((d.getDay() + 6) % 7));
	return ymd(d);
};

// weights ships class weights as fractions (e.g. 0.781329); the band's
// percent axis expects percent scale. Round at the 6dp fraction grid so
// binary float noise never reaches a tooltip literal.
const pctOf = (w) =>
	typeof w === 'number' && isFinite(w) ? Math.round(w * 1e6) / 1e4 : null;

const stackBuckets = (snap) =>
	(snap.classes ?? [])
		.map((c) => {
			const n = pctOf(c.weight);
			return n == null ? null : { name: c.class, raw: String(n), num: n };
		})
		.filter(Boolean);

export function buildAllocBand({ pts, stacks = [], navs, width = 1000 }) {
	const navBy = new Map(navs.map((p) => [p.period_from, p]));
	// PA buckets win any date they cover; Flex class-weight history rides
	// weights.snapshots[].classes (PLAN-05) and pairs the same-day NAV.
	const paDates = new Set(pts.filter((p) => p.dim === 'asset_class').map((p) => p.period_from));
	const paRows = pts.filter((p) => p.dim === 'asset_class');
	const stackRows = stacks
		.slice()
		.sort((a, b) => (a.date < b.date ? -1 : a.date > b.date ? 1 : 0))
		.filter((s) => s.date && !paDates.has(s.date))
		.map((s) => ({
			period_from: s.date,
			frequency: navBy.get(s.date)?.frequency ?? '',
			buckets: stackBuckets(s)
		}));
	const rows = [...paRows, ...stackRows];
	let src = [];
	for (const g of ['daily', 'weekly', 'monthly', 'quarterly', 'annual']) {
		src = rows.filter((p) => p.frequency === g);
		if (src.length) break;
	}
	const snaps = [];
	for (const p of src) {
		const buckets = p.buckets ?? weightsPct(p.rec);
		const nv = navBy.get(p.period_from);
		const nav = nv && lit(nv.rec, 'closing_nav');
		// a snapshot needs its same-period NAV (head pairing);
		// levered stacks render as-is — the diverging frame absorbs them
		if (!buckets.length || nav == null || parseFloat(nav) <= 0) continue;
		snaps.push({ x: p.period_from, buckets, nav });
	}
	if (!snaps.length) return { pts: [], skipped: 0, level: 'month' };
	snaps.sort((a, b) => (a.x < b.x ? -1 : a.x > b.x ? 1 : 0));
	const foldKey = { day: (x) => x, week: weekKey, month: (x) => x.slice(0, 7) };
	const srcFreq = src[0]?.frequency;
	const levels =
		srcFreq === 'daily' ? ['day', 'week', 'month'] : srcFreq === 'weekly' ? ['week', 'month'] : ['month'];
	const maxBars = Math.max(2, Math.floor((width - 86) / ALLOC_MIN_BAR));
	const level = levels.find((L) => new Set(snaps.map((s) => foldKey[L](s.x))).size <= maxBars) ?? levels.at(-1);
	// human range a folded bar stands for (the hover card must print
	// the range, not the single snapshot date)
	const rangeOf = {
		day: (k) => [k, k],
		week: (k) => {
			const e = new Date(k + 'T00:00:00');
			e.setDate(e.getDate() + 6);
			return [k, ymd(e)];
		},
		month: (k) => {
			const [y, m] = k.split('-').map(Number);
			return [k + '-01', ymd(new Date(y, m, 0))];
		}
	};
	const byBucket = new Map();
	for (const s of snaps) {
		const k = foldKey[level](s.x);
		const [x0, x1] = rangeOf[level](k);
		byBucket.set(k, { ...s, x0, x1 }); // last valid wins
	}
	const kept = [...byBucket.values()];
	// expected buckets between first and last kept date (skipped alarm)
	const DAY = 86400000;
	const first = snaps[0].x,
		last = snaps.at(-1).x;
	const exp =
		level === 'day'
			? Math.round((+new Date(last + 'T00:00:00') - +new Date(first + 'T00:00:00')) / DAY) + 1
			: level === 'week'
				? Math.round((+new Date(last + 'T00:00:00') - +new Date(first + 'T00:00:00')) / (7 * DAY)) + 1
				: +last.slice(0, 4) * 12 + +last.slice(5, 7) - (+first.slice(0, 4) * 12 + +first.slice(5, 7)) + 1;
	return { pts: kept, skipped: exp - kept.length, level };
}
