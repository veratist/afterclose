// Instruments-page reading of a report fragment (see D3/D9 in the plan).
// vocabOf is the per-symbol vocabulary with identity; identityOf resolves
// one symbol for the ledger pages.
import { per } from './period.js';

// Sources carrying per-symbol rows; these lists are undated, so per()
// keeps them on any window pick and drops them on 'day'.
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

// First row wins in the D3 order holdings > contribution > trade-summary.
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
// instrument (D9), and never enters the vocabulary.
export function vocabOf(frag, w) {
	const t = (n) => frag?.[n] ?? {};
	const out = new Set();
	const add = (r) => {
		if (r?.symbol) out.add(r.symbol);
	};
	for (const r of per(t('holdings').records, w)) add(r);
	for (const s of per(t('weights').snapshots, w)) for (const r of s?.symbols ?? []) add(r);
	for (const n of LISTS) {
		const rows = t(n).symbols ?? t(n).records ?? [];
		for (const r of per(rows, w)) add(r);
	}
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
