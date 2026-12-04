// Display formats. Values arrive as JSON numbers; statementkit already
// standardizes rounding. Tables right-align with class "r".
export function money(v, dp = 0) {
	if (v == null || v === '') return '—';
	return Number(v).toLocaleString('en-US', {
		minimumFractionDigits: dp, maximumFractionDigits: dp
	});
}

export function pct(v, dp = 2) {
	if (v == null) return '—';
	return (Number(v) * 100).toFixed(dp) + '%';
}

export function num(v) {
	if (v == null) return '—';
	return String(v);
}

// pick reads a dotted path, used by column specs on report objects.
export function pick(obj, path) {
	let cur = obj;
	for (const k of path.split('.')) {
		if (cur == null) return null;
		cur = cur[k];
	}
	return cur;
}

export function cell(v) {
	if (v == null) return '—';
	if (typeof v === 'number') {
		return Math.abs(v) >= 1000
			? money(v, Number.isInteger(v) ? 0 : 2)
			: String(Math.round(v * 1e6) / 1e6);
	}
	return String(v);
}

// label turns a report field key into a table header ("mark_usd" →
// "Mark usd"); explicit column labels still win.
export function label(k) {
	return k.charAt(0).toUpperCase() + k.slice(1).replaceAll('_', ' ');
}
