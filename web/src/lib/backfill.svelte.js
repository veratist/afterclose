// Background re-parse status (store.StartBackfill): after a statementkit
// re-pin the server re-parses the library at serve start; the colophon draws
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

const FAST_MS = 4000;
const IDLE_MS = 60 * 60 * 1000;
const RETRY_MS = 10000;

// Poll /api/backfill while the layout is mounted; returns the stop fn.
export function watchBackfill() {
	let seen = '';
	let timer = 0;
	let stopped = false;
	let busy = false;

	async function tick() {
		if (busy || stopped) return;
		busy = true;
		clearTimeout(timer);
		let wait = IDLE_MS;
		try {
			const s = await jget('/api/backfill');
			backfill.running = s.running;
			backfill.total = s.total;
			backfill.done = s.done;
			backfill.failed = s.failed;
			backfill.version = s.version;
			const sig = `${s.run ?? ''}|${s.done}|${s.failed}|${s.version}`;
			if (!seen) seen = sig;
			else if (sig !== seen) {
				seen = sig;
				clearReports();
				backfill.gen++;
				refreshAccount();
			}
			wait = s.running ? FAST_MS : IDLE_MS;
		} catch {
			wait = RETRY_MS;
		}
		busy = false;
		if (!stopped) timer = setTimeout(tick, wait);
	}
	const wake = () => {
		if (!document.hidden) tick();
	};
	document.addEventListener('visibilitychange', wake);
	addEventListener('focus', wake);
	tick();
	return () => {
		stopped = true;
		clearTimeout(timer);
		document.removeEventListener('visibilitychange', wake);
		removeEventListener('focus', wake);
	};
}
