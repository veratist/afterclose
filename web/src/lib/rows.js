// Client twin of store/rows.go rowsLaw: the heavy targets the server
// slices, filters and sorts. paths maps flattened card columns back to
// their stored nested home (bought_proceeds → bought.proceeds_base);
// store/rows.go fieldOf resolves them.
import { rows, rowValues } from '$lib/api.js';
import { parseQ, formatQ } from '$lib/query.js';

const ROWS_LAW = {
	'window-performance': { list: 'records' },
	holdings: { list: 'records' },
	'symbol-pnl': {
		list: 'records',
		paths: {
			avg_weight: 'performance.avg_weight',
			return: 'performance.return',
			contribution: 'performance.contribution'
		}
	}
};

// Wire form of a box query: column terms carry card column keys; map them
// through the law to stored paths (store/rows.go parseQ is the twin).
function wireQ(q, key) {
	const p = parseQ(q);
	const cols = new Map();
	for (const [k, vals] of p.cols) cols.set(key(k), vals);
	return formatQ({ bare: p.bare, cols });
}

// fetchFor builds Table's fetchRows prop for one heavy target of one
// account space; its .values(col, q, from, to) feeds the filter menu.
// The job audit page passes no fetchRows: its own view payload ships the
// full lists.
export function fetchFor(target, account, map = (r) => r) {
	const law = ROWS_LAW[target] ?? { list: 'records' };
	const key = (k) => law.paths?.[k] ?? k;
	const page = async ({ sort, dir, q, from, to, offset, limit }) => {
		const v = await rows(account, target, {
			sort: key(sort),
			dir,
			q: wireQ(q, key),
			from,
			to,
			offset,
			limit
		});
		return { rows: (v[law.list] ?? []).map(map), total: v.total ?? 0, matched: v.matched ?? 0 };
	};
	page.values = (col, q, from, to) => rowValues(account, target, { col: key(col), q, from, to });
	return page;
}
