// Chart builders: the categorical survivors (waterfall, hbars, hourHist,
// stackArea). Time-axis series ride lightweight-charts via
// lib/AnalysisCharts.svelte — see D5 in the portfolio-CSV plan. Geometry
// may be float; hover LABELS take the page-formatted value per point.
import { money, pctVal } from '$lib/fmt.js';
const esc = (s) =>
	String(s).replace(/[&<>"]/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' }[c]));
const n = (x) => Math.round(x * 100) / 100;
const svg = (w, h, b) => `<svg viewBox="0 0 ${w} ${h}" role="img">${b}</svg>`;
const ln = (x1, y1, x2, y2, c, dash = '') =>
	`<line class="${c}" x1="${n(x1)}" y1="${n(y1)}" x2="${n(x2)}" y2="${n(y2)}"${dash ? ` stroke-dasharray="${dash}"` : ''}/>`;
const rct = (x, y, w, h, c) =>
	`<rect class="${c}" x="${n(x)}" y="${n(y)}" width="${n(Math.max(w, 0))}" height="${n(Math.max(h, 1))}"/>`;
const txt = (x, y, s, c = 'cx-tx', a = 'start') =>
	`<text class="${c}" x="${n(x)}" y="${n(y)}" text-anchor="${a}">${esc(s)}</text>`;
const hov = (body, tip) => `<g>${body}<title>${esc(tip)}</title></g>`;

const H = 300, PL = 66, PR = 20, PT = 18, PB = 34;
// A time-series chart must read left-to-right; the series API orders by
// (frequency, period), not chronologically, so x-sort here.
const chron = (pts) => pts.slice().sort((a, b) => (a.x < b.x ? -1 : 1));
const lohi = (vs, pad = 0.12) => {
	let lo = Math.min(...vs), hi = Math.max(...vs);
	const p = (hi - lo || Math.abs(hi) || 1) * pad;
	return [lo - p, hi + p];
};

function frame(lo, hi, W, h, ticks = 4) {
	let b = '';
	for (let k = 0; k <= ticks; k++) {
		const v = lo + ((hi - lo) * k) / ticks;
		const y = PT + (hi - v) * (h - PT - PB) / (hi - lo);
		b += ln(PL, y, W - PR, y, 'cx-grid') + txt(PL - 8, y + 4, money(v), 'cx-tx', 'end');
	}
	return b + ln(PL, h - PB, W - PR, h - PB, 'cx-axis');
}



// rows: [{k, from, to, v, raw}] waterfall; anchors are kind:'anchor' rows
// at the ends (v=null). raw labels the floating bars with the stored literal.
export function waterfall(rows, W = 1000, h = 250) {
	if (!rows || rows.length < 3) return '';
	const vals = rows.flatMap((r) => [r.to, r.from ?? 0]);
	const [lo, hi] = lohi(vals);
	const Y = (v) => PT + (hi - v) * (h - PT - PB) / (hi - lo);
	const slot = (W - PL - PR) / rows.length;
	const bw = slot * 0.54;
	let b = frame(lo, hi, W, h, 3);
	// Long category keys (PA components) or narrow slots need two baselines;
	// short period keys in wide slots keep the original single row.
	const stagger = rows.some((r) => r.k.length * 6.8 > slot * 0.9) || slot < 90;
	rows.forEach((r, i) => {
		const cx = PL + (i + 0.5) * slot;
		let body, cls;
		if (r.kind === 'anchor') {
			body = rct(cx - bw / 2, Y(r.to), bw, Y(lo) - Y(r.to), 'cx-anchor');
		} else {
			cls = r.kind === 'flow' ? 'cx-flow' : r.v >= 0 ? 'cx-up' : 'cx-down';
			body = rct(cx - bw / 2, Math.min(Y(r.from), Y(r.to)), bw, Math.max(2, Math.abs(Y(r.to) - Y(r.from))), cls);
		}
		b += hov(body, r.raw != null ? `${r.k}  ${r.raw}` : `${r.k}  ${money(r.to)}`);
		if (r.v != null) b += txt(cx, Math.min(Y(r.from), Y(r.to)) - 7, money(r.v), cls, 'middle');
		b += txt(cx, stagger && i % 2 ? h - 4 : h - 16, r.k, 'cx-tx', 'middle');
	});
	return svg(W, h, b);
}


// rows: [{k, num, raw, lab?}] horizontal bars (weights %, wash loss,
// currencies). lab (page-formatted per the fmt.js rules) labels the bar and
// the hover; rows without one print short(|num|) under the money law.
export function hbars(rows, W = 460, h = 30 + 30 * (rows?.length ?? 0)) {
	if (!rows || !rows.length) return '';
	const hi = Math.max(...rows.map((r) => Math.abs(r.num))) * 1.1;
	const X = (v) => PL0 + (v * (W - PL0 - PR)) / hi;
	const PL0 = 90, PR = 66;
	let b = '';
	rows.forEach((r, i) => {
		const y = 18 + i * 30;
		const lab = r.lab ?? money(Math.abs(r.num));
		b += txt(PL0 - 9, y + 13, r.k, 'cx-tx', 'end');
		b += hov(rct(PL0, y, Math.max(X(Math.abs(r.num)) - PL0, 1), 18, r.cls || 'cx-anchor'), `${r.k}  ${r.raw ?? lab}`);
		b += txt(X(Math.abs(r.num)) + 6, y + 13, lab, 'cx-tx');
	});
	return svg(W, Math.max(h, 40), b);
}

// hours: [{hour, fills, raw, cls}] 24-slot histogram, classes kept distinct.
export function hourHist(hours, W = 1000, h = 210) {
	if (!hours || !hours.length) return '';
	const hi = Math.max(...hours.map((x) => x.num)) * 1.15;
	const Y = (v) => PT + (h - PT - PB) * (1 - v / hi);
	const slot = (W - PL - PR) / 24;
	let b = ln(PL, h - PB, W - PR, h - PB, 'cx-axis');
	for (const x of hours) {
		const cx = PL + x.hour * slot;
		b += hov(rct(cx + slot * 0.15, Y(x.num), slot * 0.7, h - PB - Y(x.num), x.cls || 'cx-anchor'),
			`${String(x.hour).padStart(2, '0')}:00 ${x.kind ?? ''} ${x.raw ?? x.num} fills`.replace('  ', ' '));
		// 16px hour labels need slot room; thin to every other hour on narrow cards
		if (slot >= 24 || x.hour % 2 === 0) b += txt(cx + slot / 2, h - 12, String(x.hour).padStart(2, '0'), 'cx-tx', 'middle');
	}
	return svg(W, h, b);
}

// points: [{x, buckets:[{name, raw, num}]}] — stacked weights (% of NAV),
// one segment polygon per bucket-period (Q2: SVG-only; a crosshair engine
// would ride the top series and kill per-bucket hover). Bucket order is
// first-seen across months. Long legs stack up from the 0 line, short legs
// down from it; the frame stretches to the worst point so margin months
// stay inside the plot (an all-long book keeps the plain 0–100% band).

// Asset classes wear FIXED ramp slots (semantic ink, mirroring the
// instrument-class map in instruments.js), so a class is the same color in
// every book regardless of which appears first; unknown names take the
// lowest free slot, then cycle. The legend (stackLegend) draws from here,
// so band and key can never disagree.
const CLASS_SLOT = { 'Fixed Income': 1, Commodities: 2, Equities: 3, 'Real Estate': 4, Alternatives: 5, Cash: 7 };
const stackNames = (pts) => {
	const names = [];
	for (const p of pts) for (const bu of p.buckets) if (!names.includes(bu.name)) names.push(bu.name);
	return names;
};
function slotsOf(names) {
	const m = new Map();
	const taken = new Set();
	for (const n of names)
		if (CLASS_SLOT[n] && !taken.has(CLASS_SLOT[n])) {
			m.set(n, CLASS_SLOT[n]);
			taken.add(CLASS_SLOT[n]);
		}
	let next = 1;
	names.forEach((n, i) => {
		if (m.has(n)) return;
		while (next <= 6 && taken.has(next)) next++;
		if (next <= 6) {
			m.set(n, next);
			taken.add(next);
			next++;
		} else m.set(n, (i % 6) + 1); // all six named: cycle for strays
	});
	return m;
}
export function stackLegend(points) {
	if (!points || !points.length) return [];
	const names = stackNames(chron(points));
	const slots = slotsOf(names);
	return names.map((name) => ({ name, slot: slots.get(name) }));
}
export function stackArea(points, W = 1000, h = 260, lab = (x) => x.slice(0, 7)) {
	if (!points || !points.length) return '';
	const pts = chron(points);
	const names = stackNames(pts);
	const slots = slotsOf(names);
	let lo = 0, hi = 100;
	for (const p of pts) {
		let pos = 0, neg = 0;
		for (const bu of p.buckets) (bu.num > 0 ? (pos += bu.num) : (neg += bu.num));
		hi = Math.max(hi, pos);
		lo = Math.min(lo, neg);
	}
	const span = W - PL - PR;
	// Band axis: bar i tiles [PL + i*step, PL + (i+1)*step] — every bar the
	// same width, labels centered UNDER their bar. (An interval axis with
	// half-width end padding made the first bar 1.5x wide and left labels
	// on bar boundaries, ambiguous once the level is coarse.)
	const step = span / pts.length;
	const bx = (i) => PL + i * step;
	const cx = (i) => PL + (i + 0.5) * step;
	const Y = (v) => PT + ((hi - v) * (h - PT - PB)) / (hi - lo);
	const share = (p, name) => p.buckets.find((x) => x.name === name)?.num ?? 0;
	let b = '';
	const polys = [];
	names.forEach((name) => {
		pts.forEach((p, i) => {
			const bu = p.buckets.find((x) => x.name === name);
			if (!bu || !bu.num) return;
			// base = running stack of the same sign, in global name order
			let base = 0;
			for (const nm of names) {
				if (nm === name) break;
				const o = share(p, nm);
				if (o && (bu.num > 0) === (o > 0)) base += o;
			}
			const yTop = Y(bu.num > 0 ? base + bu.num : base);
			const yBot = Y(bu.num > 0 ? base : base + bu.num);
			const quad = `${n(bx(i))},${n(yTop)} ${n(bx(i + 1))},${n(yTop)} ${n(bx(i + 1))},${n(yBot)} ${n(bx(i))},${n(yBot)}`;
			polys.push(`<polygon class="cx-s${slots.get(name)} seg" points="${quad}"/>`);
		});
	});
	b += polys.join('');
	// gridlines at 0/50/100; a stretched frame also labels its own edge so
	// the scale reads honestly (only when it clears the nearest gridline by
	// 8px), and a mid-plot zero line (short books) rides the axis stroke
	const plab = (k) => (k < 0 ? '−' + Math.round(-k) : String(Math.round(k))) + '%';
	const gl = (k, cls) => ln(PL, Y(k), W - PR, Y(k), cls) + txt(PL - 8, Y(k) + 4, plab(k), 'cx-tx', 'end');
	b += gl(0, lo < 0 ? 'cx-axis' : 'cx-grid') + gl(50, 'cx-grid') + gl(100, 'cx-grid');
	if (lo < 0 && Y(lo) - Y(0) >= 8) b += gl(lo, 'cx-grid');
	if (hi > 100 && Y(100) - Y(hi) >= 8) b += gl(hi, 'cx-grid');
	// Middle-anchored labels: clearance is TEXT-EDGE based (half-width
	// ~4.5px/char at 16px + padding), so a 5-char "MM-DD" fits where a
	// 7-char "YYYY-MM" would not. The end label is pulled in by its own
	// half-width, never a fixed inset that leaves it starving for room
	// against the neighbor it just cleared.
	let lastLabX = -1e4, lastHw = 0;
	pts.forEach((p, i) => {
		const t = lab(p.x);
		const hw = t.length * 4.5 + 4;
		const x = Math.min(cx(i), W - hw - 2);
		if (x - lastLabX < hw + lastHw + 6) return;
		lastLabX = x;
		lastHw = hw;
		b += txt(x, h - 12, t, 'cx-tx', 'middle');
	});
	// One hover card per BAR: a transparent rect (default-painted fill so
	// it hit-tests) carries data-tip; ReportGrid renders the card (the
	// .term .tip recipe). Header is the period the bar stands for — a
	// RANGE when the level folds days into weeks/months — then every
	// non-zero bucket as its legend chip (.cs) plus the shipped literal pct.
	pts.forEach((p, i) => {
		const r0 = p.x0 ?? p.x, r1 = p.x1 ?? p.x;
		const lines = [r0 === r1 ? r0 : `${r0} → ${r1}`];
		if (p.x !== r0 && p.x !== r1) lines.push(`as of ${p.x}`);
		for (const bu of p.buckets.filter((b) => b.num))
			lines.push(
				`<span class="cs"><i class="cs-mark" style="--cls:var(--cx-s${slots.get(bu.name)})"></i>${esc(bu.name)}</span>  ${pctVal(parseFloat(bu.raw ?? bu.num))}`,
			);
		b += `<rect x="${n(bx(i))}" y="${PT}" width="${n(step)}" height="${n(h - PT - PB)}" fill="#000" fill-opacity="0" data-tip="${esc(lines.join('\n'))}"/>`;
	});
	return svg(W, h, b + ln(PL, h - PB, W - PR, h - PB, 'cx-axis'));
}