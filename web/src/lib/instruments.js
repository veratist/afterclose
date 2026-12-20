// Instruments-page reading of a report fragment.
// vocabOf is the per-symbol vocabulary with identity; identityOf resolves
// one symbol for the ledger pages.
import { per } from './period.js';

// A trade-summary record flattened to one row; the Table's cols pick
// which keys show.
export const tradeFlat = (r) => ({
	symbol: r.symbol,
	description: r.description,
	sector: r.sector,
	bought_qty: r.bought?.quantity,
	bought_avg_price: r.bought?.avg_price,
	bought_proceeds: r.bought?.proceeds_base,
	sold_qty: r.sold?.quantity,
	sold_avg_price: r.sold?.avg_price,
	sold_proceeds: r.sold?.proceeds_base
});

// Identity + ledger content per symbol; undated, so they join the roster
// under All periods only.
const LISTS = [
	'symbol-pnl',
	'contribution',
	'trade-summary',
	'dividends',
	'wash-sales',
	'basis-recon',
	'borrow-fees',
	'stock-loan'
];

// First row wins: holdings > contribution > trade-summary.
function identityIndex(frag) {
	const t = (n) => frag?.[n] ?? {};
	const m = new Map();
	for (const n of ['holdings', 'contribution', 'trade-summary'])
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
// Under a window pick a symbol exists only via a DATED
// per-symbol row overlapping it — holdings as_of, weights snapshot date,
// loan-window start. Roll rows name a contract root, not a symbol: not
// evidence. Undated aggregates contribute under All only.
export function vocabOf(frag, w) {
	const t = (n) => frag?.[n] ?? {};
	const out = new Set();
	const add = (r) => {
		if (r?.symbol) out.add(r.symbol);
	};
	for (const r of per(t('holdings').records, w)) add(r);
	for (const s of per(t('weights').snapshots, w)) for (const r of s?.symbols ?? []) add(r);
	for (const r of per(t('stock-loan').loan_windows ?? [], w)) add(r);
	if (!w) for (const n of LISTS) for (const r of t(n).symbols ?? t(n).records ?? []) add(r);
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
