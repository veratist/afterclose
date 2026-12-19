// Analysis options for every import; persisted in the browser (localStorage).
const KEY = 'afterclose.analysis';

export const defaults = { rf: '0.04', alpha: '0.95', horizon: '10', tickers: '', acct: 'auto' };

export const settings = $state({ ...defaults });

let loaded = false;

export function loadSettings() {
	if (loaded || typeof localStorage === 'undefined') return;
	loaded = true;
	try {
		Object.assign(settings, JSON.parse(localStorage.getItem(KEY) ?? '{}'));
	} catch {}
}

export function saveSettings() {
	localStorage.setItem(KEY, JSON.stringify({ ...settings }));
}
