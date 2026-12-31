// Contents board metadata: destination groups, section lists and card marks.
import { views } from './views.js';

export const navViews = views.filter((x) => x.tab !== 'data');

// Every card a destination can render, in page order. Titles are the cards'
// canonical titles; their slugs and dynamic-title panel anchors align.
export const SECTIONS = {
	home: [
		'Net assets',
		'P&L attribution',
		'Trading calendar',
		'NAV over time',
		'TWR by period',
		'Holdings snapshot'
	],
	lab: ['Reading your fills'],
	positions: [
		'Allocation',
		'Holdings',
		'Concentration',
		'Position weights',
		'Cash books',
		'Leverage',
		'FX exposure',
		'Symbol P&L'
	],
	instruments: ['Instruments in this book', 'All instruments'],
	perf: [
		'Chain',
		'Money-weighted',
		'Dated flows',
		'Period returns',
		'Monthly returns vs benchmarks',
		'Bridge, opening NAV to closing NAV',
		'Risk ratios',
		'Risk series',
		'Tail risk',
		'Risk measures',
		'Windows',
		'Attribution vs benchmark',
		'Contribution by symbol'
	],
	income: [
		'Dividends',
		'Dividend symbols',
		'Interest',
		'Idle cash',
		'Borrow fees',
		'Financing legs',
		'Cost lines by account-year',
		'Wash sales',
		'Basis reconciliation',
		'Realized short/long term',
		'Economics'
	],
	trades: [
		'Fill structure',
		'Holding time',
		'Flow timing',
		'Fills by hour',
		'Trade summary',
		'Futures roll cost'
	]
};

// Marked cards: [title, glyph key].
export const SIGS = {
	home: [
		['Net assets', 'coins'],
		['P&L attribution', 'bars'],
		['Trading calendar', 'cal'],
		['Holdings snapshot', 'layers']
	],
	lab: [['Reading your fills', 'spark']],
	positions: [
		['Allocation', 'pie'],
		['Cash books', 'cash'],
		['Symbol P&L', 'tag']
	],
	instruments: [['Instruments in this book', 'book']],
	perf: [
		['Chain', 'link'],
		['Period returns', 'trend'],
		['Risk ratios', 'gauge']
	],
	income: [
		['Dividends', 'drop'],
		['Interest', 'pct'],
		['Economics', 'scale']
	],
	trades: [
		['Fill structure', 'funnel'],
		['Trade summary', 'receipt'],
		['Holding time', 'clock']
	]
};

export const slugTitle = (title) =>
	title.toLowerCase().replace(/&/g, 'and').replace(/[^a-z0-9]+/g, '-').replace(/^-+|-+$/g, '');

// Compact labels for long card titles (deck links and Contents menu).
const SHORT = {
	'Monthly returns vs benchmarks': 'Returns vs benchmarks',
	'Bridge, opening NAV to closing NAV': 'NAV bridge',
	'Attribution vs benchmark': 'Attribution',
	'Contribution by symbol': 'Symbol contribution',
	'Cost lines by account-year': 'Cost lines',
	'Realized short/long term': 'Realized ST/LT',
	'Net Asset Value': 'NAV over time'
};
export const shortLabel = (title) => {
	if (SHORT[title]) return SHORT[title];
	if (title.startsWith('Holdings as of ')) return 'Holdings';
	if (title.startsWith('All instruments')) return 'All instruments';
	if (title.startsWith('Attribution vs ')) return 'Attribution';
	return title;
};

// Contents board rows: marked cards first (glyph tiles), then the rest.
export const boardCards = (v) => {
	const marks = new Map(SIGS[v] ?? []);
	const sigs = [];
	const rest = [];
	for (const title of SECTIONS[v] ?? []) {
		const card = { title: shortLabel(title), slug: slugTitle(title) };
		if (marks.has(title)) sigs.push({ ...card, mark: marks.get(title) });
		else rest.push(card);
	}
	return { total: sigs.length + rest.length, sigs, rest };
};

// Live sections: every card mounted in <main>, in DOM order, keyed by its
// anchor id (Panel writes it; raw sections get one when their title is unique).
export function pageSections(main) {
	const out = [];
	for (const p of main.querySelectorAll('.panel')) {
		const title = p.querySelector(':scope > .shead > h2')?.textContent.trim();
		if (!title) continue;
		let slug = p.id;
		if (!slug) {
			slug = slugTitle(title);
			if (!document.getElementById(slug)) p.id = slug;
		}
		out.push({ title: shortLabel(title), slug });
	}
	return out;
}
