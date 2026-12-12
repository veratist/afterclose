<script>
	import { cell, kind, label } from '$lib/fmt.js';

	// rows: array of plain objects (or scalars under `key`); cols:
	// optional [{k, label, right?, bar?, sign?}] — default = keys of first row.
	// Values format by column key through fmt.js cell() (money/pct/ratio).
	// bar:true draws an honest diverging bar (fill |v|/max up to half the
	// track, side = sign) with the exact number printed beside it.
	// sign:true prefixes ▲/▼ tinted ok/bad; the number's ink stays text-1.
	// cap:true tightens the scroll box for tall ledger-class cards.
	// foot: optional totals row (values aligned to cols), pinned to the box bottom.
	// The body virtualizes: spacer rows carry the full scroll height and
	// only the visible slice (+overscan) mounts, so a thousands-row book
	// costs one page of DOM. Cells are nowrap with fixed padding, so one
	// measured row height holds the list (re-measured on scroll and
	// resize: webfont and data-scale changes self-correct).
	let {
		rows = [], cols = null, cap = false, foot = null,
		fetchRows = null, count = null, win = undefined
	} = $props();

	let columns = $derived(
		cols ??
			(Array.isArray(rows) && rows.length && typeof rows[0] === 'object'
				? Object.keys(rows[0]).map((k) => ({ k, label: label(k) }))
				: srvKeys())
	);

	const OVERSCAN = 10;
	let rowH = $state(0);
	let boxH = $state(0);
	let top = $state(0);
	let all = $derived(Array.isArray(rows) ? rows : []);

	// Sort state is per card, never persisted. First click on a money column
	// reads top-down (desc), anything else asc; same column toggles (D10).
	let sort = $state({ k: '', dir: 'asc' });
	function clickSort(c) {
		if (sort.k === c.k) sort.dir = sort.dir === 'asc' ? 'desc' : 'asc';
		else sort = { k: c.k, dir: kind(c.k) === 'money' ? 'desc' : 'asc' };
	}

	// Comparator law (D5): both-sides numeric on the raw value, else
	// case-folded string; missing values sit last in BOTH directions;
	// ties keep fragment order (V8 sort is stable).
	const missing = (v) => v === '' || v == null;
	function cmp(x, y, dir) {
		if (missing(x) || missing(y)) return missing(x) && missing(y) ? 0 : missing(x) ? 1 : -1;
		const s = dir === 'asc' ? 1 : -1;
		if (!Number.isNaN(Number(x)) && !Number.isNaN(Number(y))) return s * (Number(x) - Number(y));
		const a = String(x).toLowerCase(), b = String(y).toLowerCase();
		return s * (a < b ? -1 : a > b ? 1 : 0);
	}
	let sorted = $derived.by(() =>
		sort.k ? [...all].sort((p, q) => cmp(p?.[sort.k], q?.[sort.k], sort.dir)) : all
	);

	// Filter row (D6/D7): one input per column — never for account/members
	// (masked keys must not probe id existence). q paints the input at once;
	// qApplied runs the predicate 200ms later. Predicate law: AND across
	// columns; needle case-folded + comma-stripped, matched against the
	// cell() text OR the raw value text.
	let q = $state({});
	let qApplied = $state({});
	let showF = $state(false);
	let timer = 0;
	function setq(k, v) {
		q[k] = v;
		clearTimeout(timer);
		timer = setTimeout(() => (qApplied = { ...q }), 200);
	}
	const fold = (s) => String(s).toLowerCase().replaceAll(',', '');
	let qMark = $derived(Object.fromEntries(Object.entries(qApplied).filter(([, v]) => v).map(([k, v]) => [k, fold(v)])));
	let hasQ = $derived(Object.keys(qMark).length > 0);
	const NOMASK = new Set(['account', 'members']);
	let filtered = $derived.by(() => {
		if (!hasQ) return sorted;
		return sorted.filter((r) =>
			Object.entries(qMark).every(([k, needle]) => {
				const raw = r?.[k];
				if (fold(cell(raw, k)).includes(needle)) return true;
				const t = raw == null ? '' : Array.isArray(raw) ? raw.join(', ') : String(raw);
				return fold(t).includes(needle);
			})
		);
	});
	// A changed filter walks the list back to the top.
	$effect(() => {
		void Object.keys(qMark).join();
		top = 0;
		if (box) box.scrollTop = 0;
	});

	// Highlight: mark case-folded, comma-stripped needle spans inside the
	// DISPLAYED text; escaped first, marked second.
	const esc = (s) => s.replace(/[&<>"]/g, (ch) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' })[ch]);
	function hlText(t, needle) {
		const idx = [];
		for (let j = 0; j < t.length; j++) if (t[j] !== ',') idx.push(j);
		const fs = idx.map((j) => t[j].toLowerCase()).join('');
		const mark = new Array(t.length).fill(false);
		for (let at = needle ? fs.indexOf(needle) : -1; at >= 0; at = fs.indexOf(needle, at + needle.length))
			for (let u = at; u < at + needle.length; u++) mark[idx[u]] = true;
		let html = '', prev = 0, open = -1;
		for (let j = 0; j < t.length; j++) {
			if (!mark[j]) continue;
			if (open < 0) {
				html += esc(t.slice(prev, j));
				open = j;
			}
			while (j + 1 < t.length && mark[j + 1]) j++;
			html += '<mark class="hl">' + esc(t.slice(open, j + 1)) + '</mark>';
			prev = j + 1;
			open = -1;
		}
		return html + esc(t.slice(prev));
	}
	const cellHtml = (c, v) => (qMark[c.k] ? hlText(cell(v, c.k), qMark[c.k]) : esc(cell(v, c.k)));

	let start = $derived(rowH ? Math.max(0, Math.floor(top / rowH) - OVERSCAN) : 0);
	let psize = $derived((rowH ? Math.ceil(boxH / rowH) : 40) + 2 * OVERSCAN);
	let padTop = $derived(start * rowH);
	let padBottom = $derived(Math.max(0, effLen - start - shown.length) * rowH);

	// --- server mode: fetchRows pages one heavy card from /api/…/rows ---
	const isSrv = $derived(!!fetchRows);
	// A day pick (windowOf → {from:null,to:null}) matches nothing
	// server-side either: render empty, fetch nothing.
	const dayEmpty = $derived(isSrv && !!win && win.from == null && win.to == null);
	const wFrom = $derived(win?.from ?? ''), wTo = $derived(win?.to ?? '');
	// The endpoint filters one column; the last column typed wins.
	const qOne = $derived.by(() => {
		const es = Object.entries(qApplied).filter(([, v]) => v);
		return es.length ? { qcol: es[es.length - 1][0], q: es[es.length - 1][1] } : { qcol: '', q: '' };
	});
	const sig = $derived(`${sort.k}|${sort.dir}|${qOne.qcol}|${qOne.q}|${wFrom}|${wTo}`);
	let total = $state(0);
	let matched = $state(0);
	let done = $state(false);
	let failed = $state('');
	let ver = $state(0); // bumped when a page lands (pages is a plain Map)
	let pages = new Map();
	let flying = new Set();
	let sigNow = '', gen = 0;
	let effLen = $derived(isSrv ? (hasQ ? matched : total) : filtered.length);
	const isEmpty = $derived(isSrv ? dayEmpty || (done && effLen === 0) : !all.length);

	const pageAt = (i) => {
		for (const { o, rows } of pages.values()) if (i >= o && i < o + rows.length) return rows[i - o];
		return null;
	};

	// A server card without explicit cols takes its header from the first
	// loaded row (document key order, same law as the local rows[0] fallback).
	function srvKeys() {
		ver;
		if (!fetchRows) return [];
		const first = pageAt(0);
		return first && typeof first === 'object' ? Object.keys(first).map((k) => ({ k, label: label(k) })) : [];
	}

	async function loadPage(off, ps, key) {
		const g = gen;
		flying.add(key);
		try {
			const r = await fetchRows({
				sort: sort.k, dir: sort.dir, qcol: qOne.qcol, q: qOne.q,
				from: wFrom, to: wTo, offset: off, limit: ps
			});
			if (g !== gen) return; // a newer sort/filter superseded this
			pages.set(key, { o: off, rows: r.rows.slice(0, ps) });
			// A short page means the list ended below the reply's count:
			// trim the virtual height to what the server says exists.
			let t = r.total,
				mt = r.matched;
			if (r.rows.length < ps) {
				t = Math.min(t, off + r.rows.length);
				mt = Math.min(mt, off + r.rows.length);
			}
			total = t;
			matched = mt;
		} catch (e) {
			if (g === gen) failed = String(e?.message ?? e);
		} finally {
			flying.delete(key);
			if (g === gen) {
				done = true;
				ver++;
			}
		}
	}

	// Every scroll/sort/filter/resize settles into ≤ two page-aligned
	// fetches; sort/filter changes clear the cache and the gen guard.
	$effect(() => {
		if (!isSrv || dayEmpty) return;
		if (sig !== sigNow) {
			sigNow = sig;
			gen++;
			pages = new Map();
			flying = new Set();
			done = false;
			failed = '';
			total = count ?? 0;
			matched = 0;
			// Back to the top: the cache is gone and page 0 rediscovers
			// the total (a mid-scroll refetch would starve on the empty one).
			if (box) box.scrollTop = 0;
			top = 0;
		}
		void ver;
		const ps = psize;
		const o0 = Math.floor(start / ps) * ps;
		const need = start + psize > o0 + ps ? [o0, o0 + ps] : [o0];
		for (const off of need) {
			const key = off + '|' + ps;
			// Page 0 always loads (it discovers the total); later pages
			// only while the known length still covers their offset.
			if ((off === 0 || off < effLen) && !pages.has(key) && !flying.has(key)) loadPage(off, ps, key);
		}
	});

	let shown = $derived.by(() => {
		if (!isSrv) return filtered.slice(start, start + psize);
		ver; // pages is plain; this read wires the re-render
		const out = [];
		for (let i = start; i < Math.min(start + psize, effLen); i++) out.push(pageAt(i));
		return out;
	});

	// The bar scale is the WHOLE table's max, not the window's, so bars
	// keep their honest share while the body scrolls.
	let maxes = $derived.by(() => {
		const m = {};
		for (const c of columns)
			if (c.bar) m[c.k] = Math.max(0, ...all.map((r) => Math.abs(Number(r[c.k]) || 0)));
		return m;
	});

	// The pinned first column only earns its cast seam when there is
	// something scrolling under it.
	let box = $state(null);
	let hscroll = $state(false);
	const measure = () => {
		if (!box) return 0;
		const r = box.querySelector('tr[data-r]:not(.skl)');
		return r ? r.getBoundingClientRect().height : 0;
	};
	// Server rows arrive after mount, too late for the mount-time measure.
	$effect(() => {
		if (isSrv) {
			ver;
			rowH = measure() || rowH;
		}
	});
	$effect(() => {
		if (!box) return;
		const check = () => {
			hscroll = box.scrollWidth > box.clientWidth + 1;
			boxH = box.clientHeight;
			rowH = measure() || rowH;
			// the filter row is sticky under the title row — it needs that row's height
			const hr = box.querySelector('thead tr:not(.frow)');
			if (hr) box.style.setProperty('--thead-h', hr.getBoundingClientRect().height + 'px');
		};
		check();
		const ro = new ResizeObserver(check);
		ro.observe(box);
		return () => ro.disconnect();
	});

	// Direct state writes: e.currentTarget is null inside a rAF callback,
	// and Svelte already batches state updates.
	function onscroll(e) {
		const b = e.currentTarget;
		top = b.scrollTop;
		boxH = b.clientHeight;
		rowH = measure() || rowH;
	}

	const cls = (c) => (c.right === false ? '' : 'r');
	const num = (v) => Number(v) || 0;
	const plural = (v) => `${v} row${v === 1 ? '' : 's'}`;
	const barTxt = $derived.by(() => {
		if (failed) return failed;
		if (!isSrv) return hasQ ? `${filtered.length} of ${plural(all.length)} matched` : plural(all.length);
		if (!done && total === 0) return count != null ? plural(count) : '…';
		return hasQ ? `${matched} of ${plural(total)} matched` : plural(total);
	});
</script>

{#if isEmpty}
	<div class="sub">no data in this statement set</div>
{:else}
	<div class="tbody{cap ? ' cap' : ''}{hscroll ? ' x' : ''}" bind:this={box} onscroll={onscroll}>
		<table>
			<thead>
				<tr>
					{#each columns as c}
						<th
							class={cls(c)}
							aria-sort={sort.k === c.k ? (sort.dir === 'asc' ? 'ascending' : 'descending') : undefined}
						>
							<button
								class="sortbtn{sort.k === c.k ? ' on' : ''}"
								onclick={() => clickSort(c)}
							>
								{c.label ?? label(c.k)}<span class="car" aria-hidden="true"
									>{sort.k === c.k ? (sort.dir === 'asc' ? '▲' : '▼') : '↕'}</span
								>
							</button>
						</th>
					{/each}
				</tr>
				{#if showF || hasQ}
					<tr class="frow">
						{#each columns as c}
							<th>
								{#if !NOMASK.has(c.k)}
									<input
										type="text"
										aria-label={`Filter by ${c.label ?? label(c.k)}`}
										value={q[c.k] ?? ''}
										oninput={(e) => setq(c.k, e.target.value)}
									/>
								{/if}
							</th>
						{/each}
					</tr>
				{/if}
			</thead>
			<tbody>
				{#if padTop > 0}
					<tr class="vsp" aria-hidden="true" style="height:{padTop}px">
						<td colspan={columns.length}></td>
					</tr>
				{/if}
				{#each shown as row, i (start + i)}
					{#if row == null}
						<tr data-r class="skl" style={rowH ? `height:${rowH}px` : undefined}>
							<td colspan={columns.length}></td>
						</tr>
					{:else}
						<tr data-r>
							{#each columns as c}
								<td class={cls(c)}>
									{#if c.bar}
										{@const v = num(row[c.k])}
										<span
											class="dv"
											title="share of NAV"
											role="img"
											aria-label="{v} of max {maxes[c.k]}"
										><span
												class="dvfill {v < 0 ? 'neg' : 'pos'}"
												style="width:{maxes[c.k] ? (50 * Math.abs(v)) / maxes[c.k] : 0}%"></span></span
										><span>{@html cellHtml(c, v)}</span>
									{:else if c.sign}
										{@const v = num(row[c.k])}
										<!-- mark follows the DISPLAYED number: -0.001 prints 0.00 and gets no mark -->
										{@const d = cell(row[c.k], c.k)}
										{#if parseFloat(d.replace(/,/g, '').replace(/%$/, ''))}<span
												class="sg {v < 0 ? 'bad' : 'ok'}"
											>{v < 0 ? '▼' : '▲'}</span>
										{/if}
										{@html cellHtml(c, row[c.k])}
									{:else}
										{@html cellHtml(c, row[c.k])}
									{/if}
								</td>
							{/each}
						</tr>
					{/if}
				{/each}
				{#if padBottom > 0}
					<tr class="vsp" aria-hidden="true" style="height:{padBottom}px">
						<td colspan={columns.length}></td>
					</tr>
				{/if}
			</tbody>
			{#if foot}
				<tfoot>
					<tr>
						{#each columns as c, i}<td class={cls(c)}>{cell(foot[i], c.k)}</td>{/each}
					</tr>
				</tfoot>
			{/if}
		</table>
	</div>
	<div class="rowbar">
		<button class="ctl" aria-pressed={showF} onclick={() => (showF = !showF)}>filter</button>
		<span class="sub">{barTxt}</span>
	</div>
{/if}
