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

export function dropReport(id) {
	reports.delete(id);
	// Any import/delete changes every account's overlay merge.
	areports.clear();
}

// Account overlay cache: one /api/accounts/{id}/report per account,
// module-globally like jview, so rail nav paints from cache.
const areports = new Map();

export async function areport(acct) {
	if (!areports.has(acct))
		areports.set(acct, jget(`/api/accounts/${encodeURIComponent(acct)}/report`));
	try {
		return await areports.get(acct);
	} catch (e) {
		areports.delete(acct);
		throw e;
	}
}

export function dropReportAll() {
	areports.clear();
}

// A background re-parse swaps a job's stored reports, so the "immutable"
// assumption above expires: the backfill watcher clears the whole cache
// after each successful swap.
export function clearReports() {
	reports.clear();
	areports.clear();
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
		return "Can't reach the Tapehouse server — is it running?";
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
