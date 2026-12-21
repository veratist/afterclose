// Report-period window for the .tools period selector. The statement
// corpus is monthly files, so a day pick backs onto no series (empty
// window on purpose, with a "no breakdown" note).

// Months the corpus actually covers, from NAV records and pay months.
export function monthsOf(view) {
	const ms = new Set();
	for (const r of view['nav-series']?.records ?? [])
		if (r.period_to) ms.add(r.period_to.slice(0, 7));
	for (const r of view['dividends']?.net_by_pay_month ?? [])
		if (r.month) ms.add(String(r.month).slice(0, 7));
	return [...ms].sort();
}

// True when the corpus carries any daily record (frequency 'daily' or a
// one-day span). The Day period option is only offered when this holds.
export function hasDaily(view) {
	for (const r of view['nav-series']?.records ?? [])
		if (r.frequency === 'daily' || (r.period_from && r.period_from === r.period_to)) return true;
	return false;
}

// '' -> all; 'ytd'/'mtd' anchor on the newest covered month;
// 'YYYY'/'YYYY-MM' pick a span; 'day' matches nothing monthly.
export function windowOf(pick, months) {
	const last = months[months.length - 1];
	if (pick === 'day') return { from: null, to: null };
	if (pick === 'ytd' && last) return { from: last.slice(0, 4) + '-01', to: last };
	if (pick === 'mtd' && last) return { from: last, to: last };
	if (/^\d{4}$/.test(pick)) return { from: pick + '-01', to: pick + '-12' };
	if (/^\d{4}-\d{2}$/.test(pick)) return { from: pick, to: pick };
	return null;
}

// Month span of a report row, from whichever date keys it carries.
function span(r) {
	if (typeof r.period_from === 'string' || typeof r.period_to === 'string')
		return [(r.period_from ?? '').slice(0, 7), (r.period_to ?? r.period_from ?? '').slice(0, 7)];
	if (typeof r.from === 'string' && /^\d{4}-\d{2}/.test(r.from))
		return [r.from.slice(0, 7), (r.to ?? r.from).slice(0, 7)];
	for (const k of ['month', 'pay_month', 'date', 'period_end', 'as_of', 'start', 'flat_date'])
		if (typeof r[k] === 'string' && /^\d{4}-\d{2}/.test(r[k]))
			return [r[k].slice(0, 7), r[k].slice(0, 7)];
	if (/^\d{4}$/.test(String(r.year ?? ''))) return [r.year + '-01', r.year + '-12'];
	return null;
}

// windowOf('day') is all-null: a day pick matches nothing monthly.
export const dayOnly = (w) => !!w && w.from == null && w.to == null;

// Rows overlapping the window. Rows carrying no date stay visible: they
// are session-level facts (static cards). A day pick (null
// window) drops every row, dated or not — no daily files exist.
export function per(arr, w) {
	if (!Array.isArray(arr)) return [];
	if (!w) return arr;
	if (dayOnly(w)) return [];
	return arr.filter((r) => {
		const s = span(r ?? {});
		if (!s) return true;
		return s[1] != null && s[0] <= w.to && s[1] >= w.from;
	});
}

// True when a dated row's own window lies INSIDE the pick (month
// granularity): a ten-month statement row contains the month inside it,
// never the other way. A day pick contains no monthly row.
export function contained(r, w) {
	const s = span(r ?? {});
	if (!s || !w || dayOnly(w)) return false;
	return s[0] >= String(w.from ?? '0000-01').slice(0, 7)
		&& s[1] <= String(w.to ?? '9999-12').slice(0, 7);
}

// windowSub reads sources[name].window: the span the overlay's rows for
// that target cover. wide=true skips the whole gate so undated aggregate
// cards state their coverage too.
export function windowSub(sources, name, wide = false) {
	const s = sources?.[name];
	if (!s || !(wide || s.whole)) return null;
	return s.window?.[0] ? s.window[0] + ' → ' + s.window[1] : null;
}

// Chronological copy: key is a field name or a projection function.
export const chrono = (rows, key = 'period_from') => {
	const k = typeof key === 'function' ? key : (r) => r[key];
	return rows.slice().sort((a, b) => (String(k(a)) < String(k(b)) ? -1 : 1));
};

// The span a dated row list covers, first period_from to last period_to.
export const spanOf = (rows, fromKey = 'period_from', toKey = 'period_to') =>
	rows?.length ? rows[0][fromKey] + ' → ' + rows[rows.length - 1][toKey] : '';
