// Shared report-fragment row adapters (symbol-pnl cards) and the
// instrument-class descriptor used by Instruments and Table chips.

// A symbol-pnl record's trading block flattened to one row; the Table's
// cols pick which keys show. The row's own window keys ride along.
export const tradeFlat = (r) => ({
	symbol: r.symbol,
	description: r.description,
	sector: r.sector,
	frequency: r.frequency,
	period_from: r.period_from,
	period_to: r.period_to,
	bought_qty: r.trading?.bought?.quantity,
	bought_avg_price: r.trading?.bought?.avg_price,
	bought_proceeds: r.trading?.bought?.proceeds_base,
	sold_qty: r.trading?.sold?.quantity,
	sold_avg_price: r.trading?.sold?.avg_price,
	sold_proceeds: r.trading?.sold?.proceeds_base
});

// Status label only when the row states one; a row with no stated
// is_open prints no status instead of a fabricated 'closed'.
export const openFlagIf = (r) =>
	r.is_open === undefined
		? { ...r, is_open: '' }
		: { ...r, is_open: r.is_open ? 'open' : 'closed' };

// Record -> ledger row: the nested blocks get their own cards, so the
// scalar row drops them (an auto-column Table would print [object Object]).
export const spRow = (r) => {
	const { trading, performance, ...rest } = r;
	return rest;
};

// A symbol-pnl record's performance block flattened; PA rows carry it.
export const perfFlat = (r) => ({
	symbol: r.symbol,
	description: r.description,
	sector: r.sector,
	frequency: r.frequency,
	period_from: r.period_from,
	period_to: r.period_to,
	avg_weight: r.performance?.avg_weight,
	return: r.performance?.return,
	contribution: r.performance?.contribution,
	realized: r.realized,
	unrealized_pnl: r.unrealized_pnl,
	is_open: r.is_open
});

// --- instrument-class identity -------------------------------------------
// A class wears one categorical ink from the chart ramp (--cx-s*, the
// allocation-band inks — not destination hues). The same descriptor feeds
// the grouped vocabulary bands and the symbol chips (Table's classOf prop).
const INK = {
	Stocks: 'var(--cx-s3)', ETFs: 'var(--cx-s2)', Options: 'var(--cx-s5)',
	Futures: 'var(--cx-s1)', 'Futures Options': 'var(--cx-s4)', 'Treasury Bills': 'var(--cx-s6)'
};
const ONE = {
	Stocks: 'Stock', ETFs: 'ETF', Options: 'Option', Futures: 'Future',
	'Futures Options': 'Fut Opt', 'Treasury Bills': 'T-Bill'
};
const ORDER = ['Stocks', 'ETFs', 'Options', 'Futures'];

// Band order: the observed four first, other classes by name, no-identity last.
const rankOf = (c) => {
	const i = ORDER.indexOf(c);
	return i >= 0 ? i : c ? ORDER.length : 99;
};

// One row's class descriptor: k buckets, band labels the run, chip names the
// row, ink carries the class. Unknown classes keep their own (uppercased)
// name in the neutral ramp slot.
export function classOf(instrument) {
	const c = instrument || '';
	return {
		k: c,
		band: c ? c.toUpperCase() : 'OTHER',
		chip: c ? (ONE[c] ?? c).toUpperCase() : '—',
		ink: c ? (INK[c] ?? 'var(--cx-s6)') : 'var(--text-3)',
		rank: rankOf(c)
	};
}
