// Instruments-page reading of a report fragment.
// vocabOf is the per-symbol vocabulary with identity; identityOf resolves
// one symbol for the ledger pages.
import { per, contained } from './period.js';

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

// First row wins: holdings > symbol-pnl.
function identityIndex(frag) {
	const t = (n) => frag?.[n] ?? {};
	const m = new Map();
	for (const n of ['holdings', 'symbol-pnl'])
		for (const r of t(n).records ?? [])
			if (r?.symbol && !m.has(r.symbol))
				m.set(r.symbol, {
					description: r.description ?? '',
					instrument: r.instrument ?? '',
					sector: r.sector ?? '',
					currency: r.currency ?? ''
				});
	return m;
}

// [{sym, description, instrument, sector, currency}] sorted; a symbol
// whose identity says instrument 'Cash' is a currency, not an
// instrument, and never enters the vocabulary.
// A symbol exists only via a row inside the pick: holdings as_of and
// weights snapshot dates overlap; symbol-pnl rows use CONTAINMENT — the
// row's evidence window must lie inside the pick, so a ten-month
// statement row never impersonates the month inside it. Roll rows name a
// contract root, not a symbol: not evidence.
export function vocabOf(frag, w) {
	const t = (n) => frag?.[n] ?? {};
	const out = new Set();
	const add = (r) => {
		if (r?.symbol) out.add(r.symbol);
	};
	for (const r of per(t('holdings').records, w)) add(r);
	for (const s of per(t('weights').snapshots, w)) for (const r of s?.symbols ?? []) add(r);
	for (const r of t('symbol-pnl').records ?? []) if (!w || contained(r, w)) add(r);
	// Fill records are the day-grained evidence: one per fill, dated.
	for (const r of t('trades').records ?? []) if (!w || contained(r, w)) add(r);
	const ids = identityIndex(frag);
	return [...out]
		.filter((s) => (ids.get(s)?.instrument ?? '') !== 'Cash')
		.sort()
		.map((s) => ({ sym: s, ...(ids.get(s) ?? {}) }));
}

// Identity meta for one symbol; empty fields when no source names it.
export function identityOf(frag, sym) {
	return (
		identityIndex(frag).get(sym) ?? {
			description: '', instrument: '', sector: '', currency: ''
		}
	);
}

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

// Class counts for the card-head legend, in band order.
export function classCounts(vocab) {
	const n = new Map();
	for (const v of vocab) {
		const k = classOf(v.instrument);
		n.set(k.k, (n.get(k.k) ?? 0) + 1);
	}
	return [...n]
		.sort((a, b) => classOf(a[0]).rank - classOf(b[0]).rank || (a[0] < b[0] ? -1 : 1))
		.map(([k, count]) => ({ ...classOf(k), count }));
}
