// Chart builders: the categorical survivors (waterfall, sankeyBridge, hbars,
// hourHist, stackArea). Time-axis series ride lightweight-charts via
// lib/AnalysisCharts.svelte. Geometry may be float; hover LABELS take the
// page-formatted value per point.
import { money, litFmt, esc } from '$lib/fmt.js';
import { chrono } from './period.js';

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
		const name = r.full ?? r.k;
		b += hov(body, r.raw != null ? `${name}  ${r.raw}` : `${name}  ${money(r.to)}`);
		if (r.v != null) b += txt(cx, Math.min(Y(r.from), Y(r.to)) - 7, money(r.v), cls, 'middle');
		b += txt(cx, stagger && i % 2 ? h - 4 : h - 16, r.k, 'cx-tx', 'middle');
	});
	return svg(W, h, b);
}


// Bridge Sankey (one pool): Opening and positive buckets enter from the
// left, Closing and negative buckets leave to the right. Ribbon width is
// |v| — a Sankey has no negative band — so negative anchors or an empty
// pool return '' (the card falls back to the waterfall). Side nodes sit
// with padding gaps so ribbons bow into the flush pool bar; labels outside.
export function sankeyBridge(rows, W = 1000, h = 260) {
	if (!rows || rows.length < 3) return '';
	const open = rows[0].to, close = rows[rows.length - 1].to;
	if (!(open >= 0) || !(close >= 0)) return '';
	const EPS = 0.005; // sub-cent terms print 0.00 and carry no band
	const mk = (k, full, v, raw, kind) => ({ k, full, v, raw, kind, zero: v < EPS });
	const left = [mk('Opening', 'Opening NAV', open, money(open), 'anchor')];
	const right = [mk('Closing', 'Closing NAV', close, money(close), 'anchor')];
	for (const r of rows) {
		if (r.kind === 'anchor') continue;
		(r.v >= 0 ? left : right).push(mk(r.k, r.full ?? r.k, Math.abs(r.v), r.raw, r.kind));
	}
	const sum = (a) => a.reduce((s, r) => s + r.v, 0);
	const total = Math.max(sum(left), sum(right));
	if (!(total > 0)) return '';
	const PT = 22, PB = 14, H = h - PT - PB;
	// Node padding (real Sankeys keep gaps in a column): the gap shifts each
	// ribbon's ends apart, so links bow between the side column and the flush
	// pool bar instead of running as flat rectangles.
	const NPAD = 16;
	const nmax = Math.max(left.length, right.length);
	const room = H - (nmax - 1) * NPAD;
	if (!(room > 8)) return '';
	const k = room / total;
	const lay = (a) => {
		const ext = a.reduce((s, r) => s + (r.zero ? 0 : r.v * k), 0) + (a.length - 1) * NPAD;
		let y = PT + (H - ext) / 2;
		for (const r of a) {
			r.h = r.zero ? 0 : r.v * k;
			r.y = y;
			y += r.h + NPAD;
		}
	};
	lay(left);
	lay(right);
	// pool-edge ranges stack flush in list order (incoming left, outgoing right)
	const hubTop = PT + (H - room) / 2;
	for (const a of [left, right]) {
		let t = hubTop;
		for (const r of a) {
			r.t = t;
			t += r.h;
		}
	}
	const narrow = W < 480;
	const lz = narrow ? Math.min(100, Math.max(72, W * 0.28)) : Math.min(138, Math.max(122, W * 0.28));
	const nw = narrow ? 6 : 8, pw = narrow ? 10 : 14;
	const xl = lz, xr = W - lz - nw, xp = Math.round((xl + nw + xr - pw) / 2);
	// sub-pixel bands keep a 1px centred stroke so tiny terms stay visible
	const span = (y, hh) => (hh <= 1 ? [y + hh / 2 - 0.5, 1] : [y, hh]);
	// curved Sankey band: cubic top and bottom edges join the two y ranges
	const band = (x0, a, b, x1, c, d, cls) => {
		const mx = (x0 + x1) / 2;
		const p = `M${n(x0)} ${n(a)}C${n(mx)} ${n(a)} ${n(mx)} ${n(c)} ${n(x1)} ${n(c)}L${n(x1)} ${n(d)}C${n(mx)} ${n(d)} ${n(mx)} ${n(b)} ${n(x0)} ${n(b)}Z`;
		return `<path class="${cls}" d="${p}"/>`;
	};
	const tip = (r) => `${r.full}  ${r.raw}`;
	const vcls = (r) => (r.kind === 'anchor' || r.zero ? 'cx-tx' : `cx-${r.kind}`);
	let bands = '';
	for (const r of left) {
		if (r.zero) continue;
		const [sy, sh] = span(r.y, r.h), [ty, th] = span(r.t, r.h);
		bands += hov(band(xl + nw, sy, sy + sh, xp, ty, ty + th, `cx-rib-${r.kind}`), tip(r));
	}
	for (const r of right) {
		if (r.zero) continue;
		const [sy, sh] = span(r.y, r.h), [ty, th] = span(r.t, r.h);
		bands += hov(band(xp + pw, ty, ty + th, xr, sy, sy + sh, `cx-rib-${r.kind}`), tip(r));
	}
	let b = bands;
	for (const r of left) {
		if (r.zero) continue;
		const [y0, hh] = span(r.y, r.h);
		b += hov(rct(xl, y0, nw, hh, `cx-${r.kind}`), tip(r));
	}
	for (const r of right) {
		if (r.zero) continue;
		const [y0, hh] = span(r.y, r.h);
		b += hov(rct(xr, y0, nw, hh, `cx-${r.kind}`), tip(r));
	}
	b += hov(rct(xp, hubTop, pw, room, 'cx-anchor'), `Bridge total  ${money(total)}`);
	// label baselines: band centre, then spread so thin bands never smear
	const gap = narrow ? 29 : 17, bottom = h - (narrow ? 18 : 6);
	const layout = (a) => {
		const ys = a.map((r) => r.y + r.h / 2 + (narrow ? 0 : 4));
		for (let i = 1; i < ys.length; i++) ys[i] = Math.max(ys[i], ys[i - 1] + gap);
		const over = ys[ys.length - 1] - bottom;
		if (over > 0) {
			ys[ys.length - 1] -= over;
			for (let i = ys.length - 2; i >= 0; i--) ys[i] = Math.min(ys[i], ys[i + 1] - gap);
		}
		return ys;
	};
	// two-part line: name in muted ink, value in its bucket ink (dx gives the gap)
	const two = (x, y, r, anchor) =>
		`<text class="cx-tx" x="${n(x)}" y="${n(y)}" text-anchor="${anchor}">${esc(r.k)}<tspan class="${vcls(r)}" dx="7">${esc(r.raw)}</tspan></text>`;
	const lab = (r, x, y, anchor) =>
		narrow
			? txt(x, y, r.k, 'cx-tx', anchor) + txt(x, y + 12, r.raw, vcls(r), anchor)
			: two(x, y, r, anchor);
	b += narrow
		? txt(xp + pw / 2, 13, 'Bridge total', 'cx-tx', 'middle')
		: `<text class="cx-tx" x="${n(xp + pw / 2)}" y="13" text-anchor="middle">Bridge total<tspan dx="7">${esc(money(total))}</tspan></text>`;
	const lY = layout(left), rY = layout(right);
	left.forEach((r, i) => { b += lab(r, xl - 6, lY[i], 'end'); });
	right.forEach((r, i) => { b += lab(r, xr + nw + 6, rY[i], 'start'); });
	return svg(W, h, b);
}

// rows: [{k, num, raw, lab?}] horizontal bars (weights %, wash loss,
// currencies). lab (page-formatted per the fmt.js rules) labels the bar and
// the hover; rows without one print short(|num|) under money().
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

// Stacked weights (% of NAV): long legs up, short down, the frame stretches
// to the worst point. Classes wear fixed slots (CLASS_SLOT — the same map
// the legend reads, so band and key cannot disagree); unknown names take
// the lowest free slot, then cycle.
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
	const names = stackNames(chrono(points, 'x'));
	const slots = slotsOf(names);
	return names.map((name) => ({ name, slot: slots.get(name) }));
}
export function stackArea(points, W = 1000, h = 260, lab = (x) => x.slice(0, 7)) {
	if (!points || !points.length) return '';
	const pts = chrono(points, 'x');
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
	// same width, labels centered UNDER their bar.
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
	// Label skip is text-edge based: keep 6px clear of the previous label;
	// the end label pulls in by its own half-width.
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
				`<span class="cs"><i class="cs-mark" style="--cls:var(--cx-s${slots.get(bu.name)})"></i>${esc(bu.name)}</span>  ${litFmt(bu.raw ?? String(bu.num), 'weights_pct')}`,
			);
		b += `<rect x="${n(bx(i))}" y="${PT}" width="${n(step)}" height="${n(h - PT - PB)}" fill="#000" fill-opacity="0" data-tip="${esc(lines.join('\n'))}"/>`;
	});
	return svg(W, h, b + ln(PL, h - PB, W - PR, h - PB, 'cx-axis'));
}