// Broadsheet runtime laws — the two decisions CSS cannot make alone.
// packLeads() is idempotent; +layout calls it on mount, resize and DOM settle.

// Widest tile figure (+8 slack) is the per-column floor of a tile grid.
const GAP = 20, FLOOR = 112; // .grid.tiles column gap and min column width (app.css)
function figNeed(g) {
	let need = 6;
	for (const b of g.querySelectorAll('.big')) need = Math.max(need, b.scrollWidth + 8);
	return need;
}

export function packLeads() {
	// Wide (>700px) leads without a tile grid ride their figure in a left
	// rail (CSS: .panel.lead.railed); leads with tiles keep hero-over-grid.
	for (const p of document.querySelectorAll('.panel.lead')) {
		const big = p.querySelector(':scope > .big, :scope > .figrow');
		const tiles = !!p.querySelector(':scope > .grid > div > .big');
		const on = p.classList.contains('railed');
		const keep = !!big && !tiles && p.getBoundingClientRect().width > 700;
		if (keep !== on) p.classList.toggle('railed', keep);
	}
	// g2 rows are left to CSS: .g2's 420px floor owns the split for every
	// row; JS column decisions oscillate against auto-fit mid-drag.
	// Densest tile columns that fit every figure AND leave no singleton row.
	// A lead's own (non-g4) tile grid caps at 2-up: >2 columns only fit a
	// full-width lead, so 3/4-up would make the lead a different arrangement
	// at some widths; hero-over-2x2 is its constant look.
	for (const g of document.querySelectorAll('.grid')) {
		if (!g.querySelector(':scope > div > .big')) continue;
		const kids = [...g.children];
		const need = figNeed(g);
		const w = g.clientWidth;
		if (!w) continue;
		const cap2 = g.parentElement?.classList.contains('lead') && !g.classList.contains('g4');
		// 112px per-column floor: short figures never squeeze labels into 70px cells.
		const fit = Math.max(1, Math.floor((w + GAP) / (FLOOR + GAP)));
		let c = 1;
		for (const t of (cap2 ? [2] : [4, 3, 2])) {
			if (t <= fit && t <= kids.length && t * need + (t - 1) * GAP <= w && (kids.length % t === 0 || kids.length % t > 1)) {
				c = t;
				break;
			}
		}
		const v = `repeat(${c},minmax(0,1fr))`;
		if (g.style.gridTemplateColumns !== v) g.style.gridTemplateColumns = v;
	}
}
