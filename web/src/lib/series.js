import { jget } from '$lib/api.js';

// Series points carry rec as TEXT on purpose: JSON.parse would turn the
// exact decimals into floats before any label could show them. lit()
// returns the stored numeric literal as a string; num() is geometry.
export const lit = (rec, key) => {
	const m = String(rec).match(new RegExp(`"${key}" *: *"?(-?[0-9.]+)"?`));
	return m ? m[1] : null;
};
export const num = (rec, key) => {
	const s = lit(rec, key);
	return s == null ? null : parseFloat(s);
};

// Net-flow read: flows_net wins over the components D&W literal.
// Summation and daily-overlap gates stay with the surfaces.
export const flowLit = (rec) => lit(rec, 'flows_net') ?? lit(rec, 'Deposits & Withdrawals');
export const flowNum = (rec) => num(rec, 'flows_net') ?? num(rec, 'Deposits & Withdrawals');

export async function series(target, account) {
	const r = await jget(`/api/series/${target}?account=${encodeURIComponent(account ?? '')}`);
	return r.points ?? [];
}

// Audit-scoped: a job page must show only its own series space, or an
// activity job would paint the entity's portfolio rows as its own.
// Account pages use series(), which takes the API's `all` fallback.
export async function ownSeries(target, account) {
	const r = await jget(`/api/series/${target}?account=${encodeURIComponent(account ?? '')}`);
	return (r.account_used ?? '') === (account ?? '') ? (r.points ?? []) : [];
}

// weights_pct as [{name, raw, num}] pairs parsed from the rec TEXT: raw is
// the stored literal (label material), num only feeds geometry.
export function weightsPct(rec) {
	const m = String(rec).match(/"weights_pct":\s*\{([^}]*)\}/);
	return m ? [...m[1].matchAll(/"([^"]+)":\s*"?(-?[0-9.]+)"?/g)].map(([, name, raw]) => ({ name, raw, num: parseFloat(raw) })) : [];
}

// Per-target snapshot fetch loop shared by the report surfaces: read(tg)
// merges into the caller's store; a failed fetch settles without a merge.
// strict (job audit pages) shows this job's own space only — the 'all'
// fallback rows belong to other jobs; account pages take the fallback.
export function readSeries(targets, acct, strict, merge, ready) {
	const read = strict ? ownSeries : series;
	for (const tg of targets)
		read(tg, acct)
			.then((p) => merge(tg, p))
			.catch(() => {})
			.finally(() => ready?.(tg));
}
