// Rail destinations. v = hue key ([data-v] tables in app.css);
// tab = route/param key shared by /view/<tab> and the job report's ?tab=.
export const views = [
	{ v: 'home', tab: 'summary', href: '/view/summary', full: 'Summary', short: '' },
	{ v: 'lab', tab: 'lab', href: '/view/lab', full: 'What-if', short: '' },
	{ v: 'positions', tab: 'holdings', href: '/view/holdings', full: 'Holdings', short: '' },
	{ v: 'instruments', tab: 'instruments', href: '/view/instruments', full: 'Instruments', short: '' },
	{ v: 'perf', tab: 'perf', href: '/view/perf', full: 'Performance', short: 'Perf' },
	{ v: 'income', tab: 'income', href: '/view/income', full: 'Income & cash', short: 'Income' },
	{ v: 'cost', tab: 'costs', href: '/view/costs', full: 'Costs & financing', short: 'Costs' },
	{ v: 'tax', tab: 'tax', href: '/view/tax', full: 'Tax', short: '' },
	{ v: 'trades', tab: 'trading', href: '/view/trading', full: 'Trading', short: '' },
	{ v: 'data', tab: 'data', href: '/data', full: 'Data', short: '' }
];

export const viewOf = (tab) => views.find((x) => x.tab === tab);
