// JSON helpers over the relative /api (Vite proxies it in dev).
export async function jget(url) {
	const r = await fetch(url);
	if (!r.ok) throw new Error(`${url}: ${r.status}`);
	return r.json();
}

export async function jsend(url, method) {
	const r = await fetch(url, { method });
	if (!r.ok) throw new Error(`${url}: ${r.status}`);
	return r.json();
}

export async function importFiles(files, opts = {}) {
	const fd = new FormData();
	for (const f of files) fd.append('files[]', f, f.name);
	if (opts.targets) fd.append('targets', opts.targets.join(','));
	if (opts.tickers) fd.append('tickers', opts.tickers);
	if (opts.account) fd.append('account', opts.account);
	const r = await fetch('/api/import', { method: 'POST', body: fd });
	const txt = await r.text();
	let job = null;
	try {
		job = JSON.parse(txt);
	} catch {}
	if (!r.ok) throw new Error(job?.err || txt || `import: ${r.status}`);
	return job;
}
