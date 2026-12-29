// Contents board: destination groups, signature cards and their panel anchors.
import { views } from './views.js';

export const navViews = views.filter((x) => x.tab !== 'data');

// Every card title in each destination (the marked subset below carries a glyph).
export const SECTIONS = {
	home: ['Net assets', 'P&L attribution', 'Trading calendar', 'Holdings snapshot'],
	lab: ['Reading your fills'],
	positions: [
		'Allocation',
		'Holdings as of 2026-12-25',
		'Position weights',
		'Cash books',
		'Leverage',
		'FX exposure',
		'Symbol P&L'
	],
	instruments: ['Instruments in this book', 'All instruments \u00b7 as of 2026-12-25'],
	perf: [
		'Chain',
		'Period returns',
		'Bridge, opening NAV to closing NAV',
		'Risk ratios',
		'Risk series',
		'Tail risk',
		'Contribution by symbol'
	],
	income: [
		'Dividends',
		'Dividend symbols',
		'Interest',
		'Idle cash',
		'Financing legs',
		'Cost lines by account-year',
		'Basis reconciliation',
		'Realized short/long term',
		'Economics'
	],
	trades: [
		'Fill structure',
		'Holding time',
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

const DATA_DECK = ['New import', 'Analysis settings', 'Flex reports', 'Accounts', 'Jobs', 'Data checks'];

export const slugTitle = (title) =>
	title.toLowerCase().replace(/&/g, 'and').replace(/[^a-z0-9]+/g, '-').replace(/^-+|-+$/g, '');

export const cardsOf = (v) =>
	(SIGS[v] ?? []).map(([title, mark]) => ({ title, mark, slug: slugTitle(title) }));

export const deckFor = (cur) =>
	cur?.tab === 'data'
		? DATA_DECK.map((title) => ({ title, slug: slugTitle(title) }))
		: cardsOf(cur?.v);
