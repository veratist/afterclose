// Background re-parse status (store.StartBackfill): after a statementkit
// re-pin the server re-parses the library at serve start; the rail draws
// the progress strip while running. `gen` bumps after every successful
// swap — pages that hold a cached report read it so their effect refetches
// the new report, never a half-written one (each swap is one DB commit).
import { jget, clearReports } from '$lib/api.js';
import { refreshAccount } from '$lib/account.svelte.js';

export const backfill = $state({
	running: false,
	total: 0,
	done: 0,
	failed: 0,
	version: '',
	gen: 0
});

const EVERY_MS = 4000;

// Poll /api/backfill while the layout is mounted; returns the stop fn.
export function watchBackfill() {
	let seen = null;
	async function tick() {
		try {
			const s = await jget('/api/backfill');
			backfill.running = s.running;
			backfill.total = s.total;
			backfill.done = s.done;
			backfill.failed = s.failed;
			backfill.version = s.version;
			if (seen === null) seen = s.done;
			// !==, not >: a server restart restarts the counter from 0.
			else if (s.done !== seen) {
				seen = s.done;
				clearReports();
				backfill.gen++;
				refreshAccount();
			}
		} catch {}
	}
	tick();
	const timer = setInterval(tick, EVERY_MS);
	return () => clearInterval(timer);
}
