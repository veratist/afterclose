// Instruments-page reading of a report fragment (see D3/D9 in
// docs). symbolsOf is the per-symbol vocabulary; identityOf resolves a
// symbol's description/instrument/sector.
import { per } from './period.js';

// Sources carrying per-symbol rows; lists are undated, so per() keeps them
// on any window pick and drops them on 'day' like every other source.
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

export function symbolsOf(frag, w) {
	const t = (n) => frag?.[n] ?? {};
	const out = new Set();
	const add = (r) => {
		if (r?.symbol && r.instrument !== 'Cash') out.add(r.symbol);
	};
	for (const r of per(t('holdings').records, w)) add(r);
	for (const s of per(t('weights').snapshots, w)) for (const r of s?.symbols ?? []) add(r);
	for (const n of LISTS) {
		const rows = t(n).symbols ?? t(n).records ?? [];
		for (const r of per(rows, w)) add(r);
	}
	return [...out].sort();
}

// Identity meta for one symbol, preferring holdings over contribution over
// trade-summary (the D3 order). Empty fields when no source names it.
export function identityOf(frag, sym) {
	const t = (n) => frag?.[n] ?? {};
	const rows = [
		...(t('holdings').records ?? []),
		...(t('contribution').records ?? []),
		...(t('trade-summary').records ?? [])
	];
	const r = rows.find((x) => x?.symbol === sym) ?? {};
	return {
		description: r.description ?? '',
		instrument: r.instrument ?? '',
		sector: r.sector ?? '',
		currency: r.currency ?? ''
	};
}
