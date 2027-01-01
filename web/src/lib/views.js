// Navigation destinations. v = hue key ([data-v] tables in app.css);
// tab = route/param key shared by /view/<tab> and the job report's ?tab=.
export const views = [
	{ v: 'home', tab: 'summary', href: '/view/summary', full: 'Summary', short: '' },
	{ v: 'lab', tab: 'lab', href: '/view/lab', full: 'What-if', short: '' },
	{ v: 'positions', tab: 'holdings', href: '/view/holdings', full: 'Holdings', short: '' },
	{ v: 'instruments', tab: 'instruments', href: '/view/instruments', full: 'Instruments', short: '' },
	{ v: 'perf', tab: 'perf', href: '/view/perf', full: 'Performance', short: 'Perf' },
	{ v: 'income', tab: 'income', href: '/view/income', full: 'Income, costs & tax', short: 'Income' },
	{ v: 'trades', tab: 'trading', href: '/view/trading', full: 'Trading', short: '' },
	{ v: 'data', tab: 'data', href: '/data', full: 'Data', short: '' },
	{ v: 'data', tab: 'settings', href: '/settings', full: 'Settings', short: '' }
];

// Retired slugs from the costs/tax merge into income.
const ALIAS = { costs: 'income', tax: 'income' };
export const resolveTab = (tab) => ALIAS[tab] ?? tab;
export const viewOf = (tab) => views.find((x) => x.tab === resolveTab(tab));
