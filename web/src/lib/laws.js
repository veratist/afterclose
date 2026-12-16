// Broadsheet runtime laws — the two decisions CSS cannot make alone.
// packLeads() is idempotent; +layout calls it on mount, resize and DOM settle.

// Widest tile figure (+8 slack) is the per-column floor of a tile grid.
function figNeed(g) {
	let need = 6;
	for (const b of g.querySelectorAll('.big')) need = Math.max(need, b.scrollWidth + 8);
	return need;
}

export function packLeads() {
	// Masthead lead: only TILE-LESS scroller leads ride their figure in a
	// left rail (CSS: .panel.lead.bandlead), and only when wide. Leads with
	// a figure-tile grid never band: any rail budget near the 2-up threshold
	// squeezes tiles into a cramped rail+grid hybrid that reads as neither
	// arrangement, so those leads always keep hero-over-grid (owner,
	// Dec 2026). The predicate reads no rail-state measurement, so it can
	// never oscillate under the layout's MutationObserver.
	for (const p of document.querySelectorAll('.panel.lead')) {
		const big = p.querySelector(':scope > .big');
		const tiles = !!p.querySelector(':scope > .grid > div > .big');
		const on = p.classList.contains('bandlead');
		const keep = !!big && !tiles && p.getBoundingClientRect().width > 700;
		if (keep !== on) p.classList.toggle('bandlead', keep);
	}
	// g2 rows are left to CSS: .g2's 420 floor gates the split for every
	// row, tiled leads included — the owner accepts a half-width lead card
	// with stacked tiles (verified clean at 388px tracks). Do NOT add a
	// per-row track floor or '1fr' toggle here: JS column decisions fight
	// auto-fit mid-drag and flicker at 60ms per resize event.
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
		let c = 1;
		for (const t of (cap2 ? [2] : [4, 3, 2])) {
			if (t <= kids.length && t * need + (t - 1) * 14 <= w && (kids.length % t === 0 || kids.length % t > 1)) {
				c = t;
				break;
			}
		}
		const v = `repeat(${c},minmax(0,1fr))`;
		if (g.style.gridTemplateColumns !== v) g.style.gridTemplateColumns = v;
	}
}
