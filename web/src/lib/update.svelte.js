// Server-side app update state (GET /api/update) for the settings page.
// An install swaps the binary and restarts the server: while that runs
// the poll keeps retrying through failed requests and reloads the page
// once the restarted server reports a different version.
import { jget, jbody, say } from './api.js';

export const update = $state({
	current: '',
	latest: '',
	available: false,
	auto: true,
	last_check: '',
	state: 'idle',
	error: ''
});

let from = ''; // version the running install started from
let timer = null;
let watching = false;

const busy = () => update.state === 'downloading' || update.state === 'restarting';

function merge(s) {
	Object.assign(update, s, { error: s.error ?? '' });
	if (update.state === 'error') from = '';
	else if (!from && busy()) from = update.current;
}

export async function loadUpdate() {
	try {
		const s = await jget('/api/update');
		if (from && s.current && s.current !== from && !busy()) {
			location.reload();
			return;
		}
		merge(s);
	} catch {
		// expected while the server restarts
	}
	arm();
}

function arm() {
	clearTimeout(timer);
	if (!watching) return;
	timer = setTimeout(loadUpdate, from || busy() ? 1000 : 30000);
}

export function startUpdateWatch() {
	if (watching) return;
	watching = true;
	loadUpdate();
}

export function stopUpdateWatch() {
	watching = false;
	clearTimeout(timer);
	timer = null;
}

export async function checkUpdate() {
	clearTimeout(timer);
	try {
		merge(await jbody('/api/update/check', 'POST', {}));
	} catch (e) {
		update.error = say(e);
	}
	arm();
}

export async function applyUpdate() {
	from = update.current;
	try {
		merge(await jbody('/api/update/apply', 'POST', {}));
	} catch (e) {
		from = '';
		update.error = say(e);
	}
	arm();
}

export async function setAuto(on) {
	try {
		merge(await jbody('/api/update/auto', 'POST', { auto: on }));
	} catch (e) {
		update.error = say(e);
	}
}
