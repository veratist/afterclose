// SVG chart builders — the mockup's recipes (drawHome/drawBars/drawFlow/
// drawWater/drawCash), markup strings, no chart library. Colors ride app.css
// classes (theme tokens); hover is a native <title>. Geometry may be float;
// hover LABELS take the exact stored literal the caller passes in.

const esc = (s) =>
	String(s).replace(/[&<>"]/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' }[c]));
const n = (x) => Math.round(x * 100) / 100;
const svg = (w, h, b) => `<svg viewBox="0 0 ${w} ${h}" role="img">${b}</svg>`;
const ln = (x1, y1, x2, y2, c, dash = '') =>
	`<line class="${c}" x1="${n(x1)}" y1="${n(y1)}" x2="${n(x2)}" y2="${n(y2)}"${dash ? ` stroke-dasharray="${dash}"` : ''}/>`;
const rct = (x, y, w, h, c) =>
	`<rect class="${c}" x="${n(x)}" y="${n(y)}" width="${n(Math.max(w, 0))}" height="${n(Math.max(h, 1))}"/>`;
const cir = (x, y, r, c) => `<circle class="${c}" cx="${n(x)}" cy="${n(y)}" r="${r}"/>`;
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
const short = (v) => (Math.abs(v) >= 1000 ? Math.round(v / 1000) + 'k' : v.toFixed(2));

function frame(lo, hi, W, h, ticks = 4) {
	let b = '';
	for (let k = 0; k <= ticks; k++) {
		const v = lo + ((hi - lo) * k) / ticks;
		const y = PT + (hi - v) * (h - PT - PB) / (hi - lo);
		b += ln(PL, y, W - PR, y, 'cx-grid') + txt(PL - 8, y + 4, short(v), 'cx-tx', 'end');
	}
	return b + ln(PL, h - PB, W - PR, h - PB, 'cx-axis');
}

// points: [{x, num, raw, dw}] — raw is the exact closing literal (label
// material); dw is the period's deposits & withdrawals (flows), for the
// flow-adjusted dashed line: NAV with flows taken back out.
export function navLine(pointsIn, W = 1000) {
	const points = chron(pointsIn ?? []);
	if (points.length < 2) return '';
	const closes = points.map((p) => p.num);
	const adj = [];
	let f = 0;
	for (const p of points) {
		f += p.dw ?? 0;
		adj.push(p.num - f);
	}
	const [lo, hi] = lohi([...closes, ...adj]);
	const X = (i) => PL + (i * (W - PL - PR)) / (points.length - 1);
	const Y = (v) => PT + (hi - v) * (H - PT - PB) / (hi - lo);
	let b = frame(lo, hi, W, H);
	const pl = (vs) => vs.map((v, i) => `${n(X(i))},${n(Y(v))}`).join(' ');
	b += `<polyline class="cx-dash" points="${pl(adj)}"/>`;
	b += `<polyline class="cx-line2" points="${pl(closes)}"/>`;
	let pk = 0, tr = 0;
	closes.forEach((v, i) => { if (v > closes[pk]) pk = i; if (v < closes[tr]) tr = i; });
	if (pk !== tr)
		b += ln(X(pk), PT, X(pk), H - PB, 'cx-down', '3 3') + ln(X(tr), PT, X(tr), H - PB, 'cx-down');
	points.forEach((p, i) => {
		b += hov(cir(X(i), Y(p.num), 3, 'cx-dot'), `${p.x}  closing ${p.raw}`);
	});
	b += txt(X(0), H - 12, points[0].x, 'cx-tx', 'start');
	b += txt(X(points.length - 1), H - 12, points.at(-1).x, 'cx-tx', 'end');
	b += txt(PL, 14, 'solid: closing NAV · dashed: flows taken back out', 'cx-tx');
	return svg(W, H, b);
}

// points: [{x, num, raw}] signed % bars from the zero line.
export function twrBars(pointsIn, W = 460, h = 210) {
	const points = chron(pointsIn ?? []);
	if (points.length < 2) return '';
	const vs = points.map((p) => p.num);
	const [lo, hi] = lohi([0, ...vs]);
	const Y = (v) => PT + (hi - v) * (h - PT - PB) / (hi - lo);
	const slot = (W - PL - PR) / points.length;
	const bw = slot * 0.6;
	let b = ln(PL, Y(0), W - PR, Y(0), 'cx-axis') + txt(PL - 8, Y(0) + 4, '0', 'cx-tx', 'end');
	points.forEach((p, i) => {
		const cx = PL + (i + 0.5) * slot;
		const cls = p.num >= 0 ? 'cx-up' : 'cx-down';
		b += hov(rct(cx - bw / 2, Math.min(Y(0), Y(p.num)), bw, Math.abs(Y(p.num) - Y(0)), cls),
			`${p.x}  ${p.raw}`);
		b += txt(cx, h - 12, p.x.slice(5) || p.x, 'cx-tx', 'middle');
	});
	return svg(W, h, b);
}

// points: [{x, raw}] flows as dated ticks; raw is the exact amount literal.
export function flowTicks(pointsIn, W = 460, h = 150) {
	const points = chron(pointsIn ?? []);
	if (!points.length) return '';
	const xs = points.map((p) => p.x);
	const x0 = Date.parse(xs[0]), x1 = Date.parse(xs.at(-1)) || x0 + 1;
	const X = (x) => PL + ((Date.parse(x) - x0) * (W - PL - PR)) / Math.max(x1 - x0, 1);
	let b = ln(PL, h - PB, W - PR, h - PB, 'cx-axis') + txt(PL, 14, 'dated flows used by the money-weighted rate', 'cx-tx');
	for (const p of points) {
		const up = !String(p.raw).startsWith('-');
		const y = up ? PT : PT + 16;
		b += hov(ln(X(p.x), h - PB, X(p.x), y, 'cx-flow') + cir(X(p.x), y, 4, up ? 'cx-flow' : 'cx-down'),
			`${p.x}  ${p.raw}`);
		b += txt(X(p.x), h - 12, p.x.slice(5), 'cx-tx', 'middle');
	}
	return svg(W, h, b);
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
		b += hov(body, r.raw != null ? `${r.k}  ${r.raw}` : `${r.k}  ${short(r.to)}`);
		if (r.v != null) b += txt(cx, Math.min(Y(r.from), Y(r.to)) - 7, short(r.v), cls, 'middle');
		b += txt(cx, stagger && i % 2 ? h - 4 : h - 16, r.k, 'cx-tx', 'middle');
	});
	return svg(W, h, b);
}

// months: [{x, num, raw, cash, cashRaw}] realized idle-cash rate dots.
export function cashChart(monthsIn, W = 1000, h = 220) {
	const months = chron(monthsIn ?? []);
	if (months.length < 2) return '';
	const vs = months.map((m) => m.num);
	const [lo, hi] = lohi(vs, 0.2);
	const Y = (v) => PT + (hi - v) * (h - PT - PB) / (hi - lo);
	let b = frame(lo, hi, W, h, 3);
	months.forEach((m, i) => {
		const cx = PL + ((i + 0.5) * (W - PL - PR)) / months.length;
		b += hov(cir(cx, Y(m.num), 3.4, 'cx-dot'), `${m.x}  realized ${m.raw}%`);
		b += txt(cx, h - 12, m.x.slice(5) || m.x, 'cx-tx', 'middle');
	});
	b += txt(PL, 14, 'realized rate % p.a.', 'cx-tx');
	return svg(W, h, b);
}

// rows: [{k, num, raw}] horizontal bars (weights %, wash loss, currencies).
export function hbars(rows, W = 460, h = 30 + 30 * (rows?.length ?? 0)) {
	if (!rows || !rows.length) return '';
	const hi = Math.max(...rows.map((r) => Math.abs(r.num))) * 1.1;
	const X = (v) => PL0 + (v * (W - PL0 - PR)) / hi;
	const PL0 = 90, PR = 46;
	let b = '';
	rows.forEach((r, i) => {
		const y = 18 + i * 30;
		b += txt(PL0 - 9, y + 13, r.k, 'cx-tx', 'end');
		b += hov(rct(PL0, y, Math.max(X(Math.abs(r.num)) - PL0, 1), 18, r.cls || 'cx-anchor'), r.raw != null ? `${r.k}  ${r.raw}` : `${r.k}`);
		b += txt(X(Math.abs(r.num)) + 6, y + 13, short(Math.abs(r.num)), 'cx-tx');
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

// points: [{x, buckets:[{name, raw, num}]}] — 100%-stacked weights, one
// segment polygon per bucket-month (Q2: SVG-only; a crosshair engine would
// ride the top series and kill per-bucket hover). Bucket order is first-seen
// across months; ramp classes cycle .cx-s1..cx-s6.
export function stackArea(points, W = 1000, h = 260) {
	if (!points || !points.length) return '';
	const pts = chron(points);
	const names = [];
	for (const p of pts) for (const bu of p.buckets) if (!names.includes(bu.name)) names.push(bu.name);
	const span = W - PL - PR;
	const xAt = (i) => (pts.length === 1 ? PL + span / 2 : PL + (i * span) / (pts.length - 1));
	const Y = (v) => PT + (h - PT - PB) * (1 - v / 100);
	const share = (p, name) => p.buckets.find((x) => x.name === name)?.num ?? 0;
	let b = '';
	const polys = [];
	const half = pts.length === 1 ? span * 0.3 : span / (pts.length - 1) / 2;
	names.forEach((name, k) => {
		pts.forEach((p, i) => {
			const bu = p.buckets.find((x) => x.name === name);
			if (!bu || !bu.num) return;
			const lo = names.slice(0, k).reduce((s, nm) => s + share(p, nm), 0);
			const x1 = Math.max(PL, i === 0 ? xAt(0) - half : xAt(i));
			const x2 = Math.min(W - PR, i === pts.length - 1 ? xAt(i) + half : xAt(i + 1));
			const quad = `${n(x1)},${n(Y(lo + bu.num))} ${n(x2)},${n(Y(lo + bu.num))} ${n(x2)},${n(Y(lo))} ${n(x1)},${n(Y(lo))}`;
			polys.push(hov(`<polygon class="cx-s${(k % 6) + 1}" points="${quad}"/>`, `${name} ${bu.raw ?? bu.num}%`));
		});
	});
	b += polys.join('');
	for (const k of [0, 50, 100]) b += ln(PL, Y(k), W - PR, Y(k), 'cx-grid') + txt(PL - 8, Y(k) + 4, k + '%', 'cx-tx', 'end');
	const slot = pts.length > 1 ? span / (pts.length - 1) : span;
	// Middle-anchored labels clamped into the plot rect: never clipped at
	// the viewBox, never stepping on a neighbor. 16px months need ~66px of
	// slot; thin to alternate months below that.
	pts.forEach((p, i) => {
		if (slot < 66 && i % 2) return;
		const x = Math.min(Math.max(xAt(i), PL + 32), W - PR - 32);
		b += txt(x, h - 12, p.x.slice(0, 7), 'cx-tx', 'middle');
	});
	return svg(W, h, b + ln(PL, h - PB, W - PR, h - PB, 'cx-axis'));
}
