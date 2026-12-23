// JSON helpers over the relative /api (Vite proxies it in dev).
export async function jget(url) {
	const r = await fetch(url);
	if (!r.ok) throw new Error(`${url}: ${r.status}`);
	return r.json();
}

// Report cache: a job's report JSON is immutable once imported, so
// remounts (rail nav re-enters through /view) reuse it instead of
// refetching and blanking the page.
const reports = new Map();

export async function jview(id) {
	if (!reports.has(id)) {
		const job = await jget(`/api/jobs/${id}`);
		const view = await jget(`/api/jobs/${id}/view`);
		reports.set(id, { job, view });
	}
	return reports.get(id);
}

// Series cache: snapshot responses are immutable per generation like
// reports, so tab remounts reuse them instead of refetching.
const seriesData = new Map();

export function fetchSeries(target, account) {
	const key = `${account ?? ''}|${target}`;
	if (!seriesData.has(key)) {
		seriesData.set(
			key,
			jget(`/api/series/${encodeURIComponent(target)}?account=${encodeURIComponent(account ?? '')}`).catch((e) => {
				seriesData.delete(key);
				throw e;
			})
		);
	}
	return seriesData.get(key);
}

export function dropReport(id) {
	reports.delete(id);
	// Any import/delete changes every account's overlay merge.
	areports.clear();
	seriesData.clear();
	rowPages.clear();
}

// Account overlay cache: one /api/accounts/{id}/report per account,
// module-globally like jview, so rail nav paints from cache. The light
// variant (heavy lists stripped, rows_count instead) rides the default
// key; ?full=1 rides the targets-scoped key (Instruments tab).
const areports = new Map();
const akey = (acct, opts) => `${acct}|${opts.full ? 1 : 0}|${opts.targets ?? ''}`;

export function areport(acct, opts = {}) {
	const key = akey(acct, opts);
	let ent = areports.get(key);
	if (!ent) {
		let url = `/api/accounts/${encodeURIComponent(acct)}/report${opts.full ? '?full=1' : ''}`;
		if (opts.targets) url += `${opts.full ? '&' : '?'}targets=${encodeURIComponent(opts.targets)}`;
		ent = { p: null, v: null };
		ent.p = jget(url)
			.then((v) => {
				ent.v = v;
				return v;
			})
			.catch((err) => {
				areports.delete(key);
				throw err;
			});
		areports.set(key, ent);
	}
	return ent.p;
}

// Synchronous cache hit for tab switches: a cached variant paints without
// blanking the page or remounting ReportGrid.
export function areportPeek(acct, opts = {}) {
	return areports.get(akey(acct, opts))?.v ?? null;
}

// One page of a heavy table list: window/filter/sort server-side
// store/rows.go rule; replies are fragment-shaped {list, total, matched}.
// Pages are immutable per report generation, so table remounts on tab
// switches hit this cache like the report/series caches.
const rowPages = new Map();
const ROW_PAGES_MAX = 64;

export function rows(acct, target, p = {}) {
	const q = new URLSearchParams();
	for (const k of ['q', 'sort', 'dir', 'from', 'to'])
		if (p[k]) q.set(k, p[k]);
	q.set('offset', String(p.offset ?? 0));
	q.set('limit', String(p.limit ?? 250));
	const url = `/api/accounts/${encodeURIComponent(acct)}/rows/${encodeURIComponent(target)}?${q}`;
	if (!rowPages.has(url)) {
		if (rowPages.size >= ROW_PAGES_MAX) rowPages.delete(rowPages.keys().next().value);
		rowPages.set(url, jget(url).catch((e) => {
			rowPages.delete(url);
			throw e;
		}));
	}
	return rowPages.get(url);
}

// Distinct values of one heavy-list column over a window (the filter menu).
export function rowValues(acct, target, p = {}) {
	const q = new URLSearchParams();
	for (const k of ['col', 'from', 'to', 'q']) if (p[k]) q.set(k, p[k]);
	return jget(
		`/api/accounts/${encodeURIComponent(acct)}/rows/${encodeURIComponent(target)}/values?${q}`
	);
}

export function dropReportAll() {
	areports.clear();
	seriesData.clear();
	rowPages.clear();
}

// A background re-parse swaps a job's stored reports, so the "immutable"
// assumption above expires: the backfill watcher clears the whole cache
// after each successful swap.
export function clearReports() {
	reports.clear();
	areports.clear();
	seriesData.clear();
	rowPages.clear();
}

export async function jsend(url, method) {
	const r = await fetch(url, { method });
	if (!r.ok) throw new Error(`${url}: ${r.status}`);
	return r.json();
}

// jsend with a JSON body; keeps the r.text() fallback so an error body
// that isn't valid JSON still surfaces.
export async function jbody(url, method, body) {
	const r = await fetch(url, {
		method,
		headers: { 'content-type': 'application/json' },
		body: JSON.stringify(body)
	});
	const txt = await r.text();
	let out = null;
	try {
		out = JSON.parse(txt);
	} catch {}
	if (!r.ok) throw new Error(out?.err || txt || `${url}: ${r.status}`);
	return out;
}

// One human sentence per known failure; the raw error stays in the console.
export function say(e) {
	const raw = String(e?.message ?? e);
	if (e?.name === 'AbortError') return 'Import cancelled.';
	if (/failed to fetch|networkerror|err_connection/i.test(raw))
		return "Can't reach the Afterclose server — is it running?";
	return raw;
}

export async function importFiles(files, opts = {}) {
	const fd = new FormData();
	for (const f of files) fd.append('files[]', f, f.name);
	if (opts.targets) fd.append('targets', opts.targets.join(','));
	if (opts.tickers) fd.append('tickers', opts.tickers);
	if (opts.account) fd.append('account', opts.account);
	const r = await fetch('/api/import', { method: 'POST', body: fd, signal: opts.signal });
	const txt = await r.text();
	let job = null;
	try {
		job = JSON.parse(txt);
	} catch {}
	if (!r.ok) throw new Error(job?.err || txt || `import: ${r.status}`);
	return job;
}
