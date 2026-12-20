// Window lead roll-up: the head-pinned opening, tail closing, net flows,
// the P&L identity and the coverage span the account lead tiles print.
import { spanOf } from './period.js';

// Window opening NAV: the head record's own opening, else the closing of
// the record just before the window, else the head's closing. headFlow is
// the flow a closing-based opening already contains — P&L must not
// subtract it twice.
function leadOpen(all, rs) {
	if (!rs.length) return null;
	const f = rs[0];
	if (f.opening_nav != null) return { open: f.opening_nav, headFlow: 0 };
	const i = all.indexOf(f);
	if (i > 0 && all[i - 1].closing_nav != null) return { open: all[i - 1].closing_nav, headFlow: 0 };
	return f.closing_nav != null ? { open: f.closing_nav, headFlow: f.flows_net ?? 0 } : null;
}

// Net flows over the window's nav records. Flex days carry flows_net or
// their own D&W component; activity blocks carry the components figure —
// the overlap gate stops a MONTHLY block's component from double-counting
// a flex day's event, and must never fire on a daily record's own span.
function windowFlows(rs) {
	const daily = rs.filter((r) => r.frequency === 'daily');
	let s = null;
	for (const r of rs) {
		let f = r.flows_net;
		if (f == null) {
			f = r.components?.['Deposits & Withdrawals'] ?? null;
			if (f != null && r.frequency !== 'daily' &&
				daily.some((d) => d.period_to >= r.period_from && d.period_from <= r.period_to))
				f = null;
		}
		if (f != null) s = (s ?? 0) + f;
	}
	return s;
}

// all: every nav record; rs: the windowed ones; tail: the closing anchor,
// the window's last record or the caller's fallback (perf-summary).
export function windowLead(all, rs, tail) {
	const lo =
		leadOpen(all, rs) ?? (tail?.opening_nav != null ? { open: tail.opening_nav, headFlow: 0 } : null);
	const open = lo?.open;
	const close = tail?.closing_nav;
	const flows = windowFlows(rs);
	// Change = P&L identity: NAV change net of net flows. A close-based
	// opening already contains the head record's own flow.
	const pnl = open != null && close != null ? close - open - ((flows ?? 0) - lo.headFlow) : null;
	// Change % = window P&L over the window opening NAV — the start pins
	// to the period pick; the whole-import TWR chain is a different number.
	const pct = open != null && open > 0 && pnl != null ? pnl / open : null;
	return { open, close, flows, pnl, pct, span: rs.length > 1 ? spanOf(rs) : null };
}
