// Broadsheet runtime laws — the two decisions CSS cannot make alone.
// packLeads() is idempotent; +layout calls it on mount, resize and DOM settle.
export function packLeads() {
	// Masthead lead: a wide lead with its own headline figure rides the figure
	// in a left rail (CSS: .panel.lead.bandlead).
	for (const p of document.querySelectorAll('.panel.lead')) {
		const band = !!p.querySelector(':scope > .big') && p.getBoundingClientRect().width > 700;
		p.classList.toggle('bandlead', band);
	}
	// Densest tile columns that fit every figure AND leave no singleton row.
	for (const g of document.querySelectorAll('.grid')) {
		if (!g.querySelector(':scope > div > .big')) continue;
		const kids = [...g.children];
		let need = 6;
		for (const k of kids) {
			const b = k.querySelector('.big');
			if (b) need = Math.max(need, b.scrollWidth + 8);
		}
		const w = g.clientWidth;
		if (!w) continue;
		let c = 1;
		for (const t of [4, 3, 2]) {
			if (t <= kids.length && t * need + (t - 1) * 14 <= w && (kids.length % t === 0 || kids.length % t > 1)) {
				c = t;
				break;
			}
		}
		const v = `repeat(${c},minmax(0,1fr))`;
		if (g.style.gridTemplateColumns !== v) g.style.gridTemplateColumns = v;
	}
}
