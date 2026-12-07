// Rail account picker: 'all' (consolidated) or a statement account id.
// The selection drives which import job the nav links resolve to and is
// persisted in the browser.
import { jget } from '$lib/api.js';

const KEY = 'tapehouse.acct';

export const account = $state({
	sel: 'all',
	known: [],
	cov: null // null until the first coverage read; the rail draws a placeholder
});

let loaded = false;

export function selectAccount(id) {
	account.sel = id;
	localStorage.setItem(KEY, id);
}

// Refresh the account list and coverage line (the layout calls this on
// every navigation so imports update the rail).
export async function refreshAccount() {
	if (!loaded) {
		loaded = true;
		account.sel = localStorage.getItem(KEY) || 'all';
	}
	try {
		const [a, c] = await Promise.all([jget('/api/accounts'), jget('/api/coverage')]);
		account.known = a.accounts ?? [];
		account.cov = c;
		if (account.sel !== 'all' && !account.known.includes(account.sel)) {
			selectAccount('all');
		}
	} catch {
		// A coverage read failure keeps whatever the rail already showed;
		// before the first read, fall back to the empty counters.
		account.cov ??= { files: 0, accounts: 0, through: '' };
	}
}

// Newest import for the selection; 'all' prefers a consolidated job and
// falls back to the newest single-account set. Prefer the job stamped FOR
// the account (its dedicated, full-period import). Statement files also
// name member accounts, so a member id (or an account with no dedicated
// job) matches any job whose meta parsed it — uploads before Flex pulls,
// whose short sessions leave most cards empty.
export function pickJob(jobs) {
	if (account.sel === 'all') {
		const cons = jobs.filter((j) => j.account_id === 'all');
		return (cons.length ? cons : jobs)[0];
	}
	const named = jobs.filter((j) => (j.accounts ?? []).includes(account.sel));
	return jobs.find((j) => j.account_id === account.sel) ??
		named.find((j) => j.source !== 'flex') ?? named[0];
}
