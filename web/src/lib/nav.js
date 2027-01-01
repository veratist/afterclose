// Contents board metadata: destination groups, section lists and card marks.
import { views } from './views.js';

// Report destinations only; Data and Settings are single-page tools.
export const navViews = views.filter((x) => x.href.startsWith('/view/'));

// Every card a destination can render, in page order. Titles are the cards'
// canonical titles; their slugs and dynamic-title panel anchors align.
export const SECTIONS = {
	home: ['Net asset value', 'NAV bridge', 'Trading calendar', 'NAV over time'],
	lab: ['Reading your fills'],
	positions: [
		'Allocation',
		'Holdings',
		'Concentration',
		'Cash books',
		'Leverage',
		'FX exposure',
		'Symbol P&L'
	],
	instruments: ['All instruments'],
	perf: [
		'Cumulative TWR',
		'Money-weighted return (XIRR)',
		'Deposit & withdrawal timing',
		'Dated flows',
		'Period returns',
		'Monthly returns vs benchmarks',
		'Risk & return',
		'Risk measures vs benchmark',
		'Window performance',
		'Attribution vs benchmark',
		'Contribution to return by symbol'
	],
	income: [
		'Dividends',
		'Dividend symbols',
		'Cash sweep yield',
		'Borrow fees',
		'Interest',
		'Income & cost lines by account-year',
		'Wash sales',
		'Realized short/long term',
		'Account-year ratios'
	],
	trades: [
		'Fill structure',
		'Holding period',
		'Fills by hour',
		'Trade summary',
		'Futures roll cost',
		'Cost basis check'
	]
};

// Marked cards: [title, glyph key].
export const SIGS = {
	home: [
		['Net asset value', 'coins'],
		['Trading calendar', 'cal']
	],
	lab: [['Reading your fills', 'spark']],
	positions: [
		['Allocation', 'pie'],
		['Cash books', 'cash'],
		['Symbol P&L', 'tag']
	],
	instruments: [['All instruments', 'book']],
	perf: [
		['Cumulative TWR', 'link'],
		['Period returns', 'trend'],
		['Risk & return', 'gauge']
	],
	income: [
		['Dividends', 'drop'],
		['Interest', 'pct'],
		['Account-year ratios', 'scale']
	],
	trades: [
		['Fill structure', 'funnel'],
		['Trade summary', 'receipt'],
		['Holding period', 'clock']
	]
};

export const slugTitle = (title) =>
	title.toLowerCase().replace(/&/g, 'and').replace(/[^a-z0-9]+/g, '-').replace(/^-+|-+$/g, '');

// Compact labels for long card titles (deck links and Contents menu).
const SHORT = {
	'Monthly returns vs benchmarks': 'Returns vs benchmarks',
	'Attribution vs benchmark': 'Benchmark attribution',
	'Contribution to return by symbol': 'Symbol contribution',
	'Income & cost lines by account-year': 'Income & cost lines',
	'Money-weighted return (XIRR)': 'Money-weighted (XIRR)',
	'Deposit & withdrawal timing': 'Deposit timing'
};
export const shortLabel = (title) => {
	if (SHORT[title]) return SHORT[title];
	if (title.startsWith('Holdings as of ')) return 'Holdings';
	if (title.startsWith('All instruments')) return 'All instruments';
	if (title.startsWith('Attribution vs ')) return 'Benchmark attribution';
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
