// Window lead roll-up: the head-pinned opening, tail closing, net flows,
// the P&L identity and the coverage span the account lead tiles print.
import { spanOf } from './period.js';

// Window opening NAV: the head record's own opening, else the closing of
// the record just before the window, else the head's closing net of its
// own P&L and flow (the state it was booked from).
function leadOpen(all, rs) {
	if (!rs.length) return null;
	const f = rs[0];
	if (f.opening_nav != null) return f.opening_nav;
	const i = all.indexOf(f);
	if (i > 0 && all[i - 1].closing_nav != null) return all[i - 1].closing_nav;
	if (f.closing_nav == null) return null;
	const flow = f.flows_net ?? f.components?.['Deposits & Withdrawals'] ?? 0;
	return f.closing_nav - (f.period_pnl ?? 0) - flow;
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
	const open = leadOpen(all, rs) ?? (tail?.opening_nav != null ? tail.opening_nav : null);
	const close = tail?.closing_nav;
	const flows = windowFlows(rs);
	const pnl = open != null && close != null ? close - open - (flows ?? 0) : null;
	// Change % = window P&L over the window opening NAV — the start pins
	// to the period pick; the whole-import TWR chain is a different number.
	const pct = open != null && open > 0 && pnl != null ? pnl / open : null;
	return { open, close, flows, pnl, pct, span: rs.length > 1 ? spanOf(rs) : null };
}
