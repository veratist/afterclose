// Client twin of store/rows.go rowsLaw: the heavy targets the server
// slices, filters and sorts. paths maps flattened card columns back to
// their stored nested home (bought_proceeds → bought.proceeds_base);
// store/rows.go fieldOf resolves them.
import { rows } from '$lib/api.js';

export const ROWS_LAW = {
	'trade-summary': {
		list: 'records',
		paths: {
			bought_qty: 'bought.quantity',
			bought_avg_price: 'bought.avg_price',
			bought_proceeds: 'bought.proceeds_base',
			sold_qty: 'sold.quantity',
			sold_avg_price: 'sold.avg_price',
			sold_proceeds: 'sold.proceeds_base'
		}
	},
	contribution: { list: 'records' },
	'window-performance': { list: 'records' },
	holdings: { list: 'records' },
	'symbol-pnl': { list: 'symbols' }
};

// fetchFor builds Table's fetchRows prop for one heavy target of one
// account space. The job audit page passes no fetchRows: its own view
// payload ships the full lists.
export function fetchFor(target, account, map = (r) => r) {
	const law = ROWS_LAW[target] ?? { list: 'records' };
	const key = (k) => law.paths?.[k] ?? k;
	return async ({ sort, dir, qcol, q, from, to, offset, limit }) => {
		const v = await rows(account, target, {
			sort: key(sort),
			dir,
			qcol: key(qcol),
			q,
			from,
			to,
			offset,
			limit
		});
		return { rows: (v[law.list] ?? []).map(map), total: v.total ?? 0, matched: v.matched ?? 0 };
	};
}
