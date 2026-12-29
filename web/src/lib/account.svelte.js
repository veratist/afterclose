// Rail account picker: 'all' (consolidated) or a statement account id.
// The selection names which account overlay the report tabs render
// (GET /api/accounts/{id}/report) and is persisted in the browser.
import { jget } from '$lib/api.js';

const KEY = 'afterclose.acct';
const saved = typeof localStorage !== 'undefined' ? localStorage.getItem(KEY) : '';

export const account = $state({
	sel: saved || 'all',
	known: [],
	profiles: {},
	families: [],
	cov: null // null until the first coverage read; the colophon draws a placeholder
});

// Recognised short name for an account: statement alias wins, then holder
// name; callers mask the result before printing.
export function accountLabel(id) {
	const p = account.profiles?.[id];
	return p?.alias || p?.name || '';
}

let loaded = false;

export function selectAccount(id) {
	account.sel = id;
	localStorage.setItem(KEY, id);
}

// Refresh the account list and coverage line: on layout mount, after an
// import/delete, and when the backfill status changes.
export async function refreshAccount() {
	if (!loaded) {
		loaded = true;
		account.sel = localStorage.getItem(KEY) || 'all';
	}
	try {
		const [a, c] = await Promise.all([jget('/api/accounts'), jget('/api/coverage')]);
		account.known = a.accounts ?? [];
		account.profiles = a.profiles ?? {};
		account.families = a.families ?? [];
		account.cov = c;
		const valid =
			account.sel === 'all' ||
			account.known.includes(account.sel) ||
			account.families.some((f) => f.id === account.sel);
		if (!valid) {
			selectAccount('all');
		}
	} catch {
		// A coverage read failure keeps whatever the colophon already showed;
		// before the first read, fall back to the empty counters.
		account.cov ??= { files: 0, accounts: 0, through: '' };
	}
}
