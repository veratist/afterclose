<script>
	import { getContext } from 'svelte';
	import { cell, kind, label, isAlloc, isPnl, negable, prevOf } from '$lib/fmt.js';

	// rows: array of plain objects (or scalars under `key`); cols:
	// optional [{k, label, right?, bar?, sign?}] — default = keys of first row.
	// Values format by column key through fmt.js cell() (money/pct/ratio).
	// Allocation-style keys (fmt isAlloc) get a progress bar by default,
	// like the bar:true flag: fill |v|/max with the exact number beside it.
	// The track centres on 0 when the column can go negative (fmt negable
	// or a negative in the data); otherwise the leftmost position is 0.
	// P&L-direction keys (fmt isPnl) get the ▲/▼ mark by default, like the
	// sign:true flag: the mark follows the DISPLAYED number; the number's
	// ink stays text-1.
	// cap:true tightens the scroll box for tall ledger-class cards.
	// foot: optional totals row (values aligned to cols), pinned to the box bottom.
	// The body virtualizes: spacer rows carry the full scroll height and
	// only the visible slice (+overscan) mounts, so a thousands-row book
	// costs one page of DOM. Cells are nowrap with fixed padding, so one
	// measured row height holds the list (re-measured on scroll and
	// resize: webfont and data-scale changes self-correct).
	let {
		rows = [], cols = null, cap = false, foot = null,
		fetchRows = null, count = null, win = undefined, search = true,
		classOf = null, // (row) => class descriptor (instruments.js classOf)
		banded = false // unsorted local rows group under per-class tint bands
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

	// First click on a money column reads top-down (desc), anything else
	// asc; same column toggles (D10). A banded table gets one more state:
	// the third click releases the sort and the class bands return.
	let sort = $state({ k: '', dir: 'asc' });
	function clickSort(c) {
		if (sort.k !== c.k) {
			sort = { k: c.k, dir: kind(c.k) === 'money' ? 'desc' : 'asc' };
			return;
		}
		if (sort.dir === 'desc') sort.dir = 'asc';
		else if (banded) sort = { k: '', dir: 'asc' };
		else sort.dir = 'desc';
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

	// Head search (R1): the card head — Panel's 'panel-head' context —
	// carries the single field and the count. One input for the whole
	// table; setq paints at once and applies 200ms later. Predicate law:
	// the needle (case-folded, comma-stripped) matches the cell() text OR
	// the raw value text of ANY non-masked column; account/members never
	// take part, so a needle cannot probe id existence (the server's
	// rowMatches is the same law). search={false} opts a table out (a
	// card with two visible tables keeps one field, one driver).
	const head = getContext('panel-head', null);
	const wired = head && search;
	let qApplied = $state('');
	let timer = 0;
	function setq(v) {
		if (head) head.q = v;
		clearTimeout(timer);
		timer = setTimeout(() => (qApplied = v), 200);
	}
	$effect(() => {
		if (!wired) return;
		head.onq = setq;
		return () => (head.onq = null);
	});
	const fold = (s) => String(s).toLowerCase().replaceAll(',', '');
	let needle = $derived(qApplied ? fold(qApplied) : '');
	let hasQ = $derived(!!needle);
	const NOMASK = new Set(['account', 'members']);
	let flat = $derived.by(() => {
		if (!hasQ) return sorted;
		return sorted.filter((r) =>
			columns.some((c) => {
				if (NOMASK.has(c.k)) return false;
				const raw = r?.[c.k];
				if (fold(cell(raw, c.k)).includes(needle)) return true;
				const t = raw == null ? '' : Array.isArray(raw) ? raw.join(', ') : String(raw);
				return fold(t).includes(needle);
			})
		);
	});
	// Grouping (banded): while unsorted, one tint band precedes each class
	// run, in rank-then-name order; sorting flattens back to chips. Bands
	// ride the uniform rowH — their few extra px per class only nudge the
	// scrollbar, never desync a row.
	let units = $derived.by(() => {
		if (!classOf || !banded || isSrv || sort.k) return null;
		const by = new Map();
		for (const r of flat) {
			const c = classOf(r);
			if (!by.has(c.k)) by.set(c.k, { c, rows: [] });
			by.get(c.k).rows.push(r);
		}
		const keys = [...by.keys()].sort(
			(a, b) => by.get(a).c.rank - by.get(b).c.rank || (a < b ? -1 : a > b ? 1 : 0)
		);
		return keys.flatMap((k) => [{ band: by.get(k).c, n: by.get(k).rows.length }, ...by.get(k).rows]);
	});
	let view = $derived(units ?? flat);

	// A changed search walks the list back to the top.
	$effect(() => {
		void qApplied;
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
	const cellHtml = (c, v) =>
		hasQ && !NOMASK.has(c.k) ? hlText(cell(v, c.k), needle) : esc(cell(v, c.k));

	// Class chip: names the class on the first column whenever rows are
	// flat (a sorted or unbanded table); bands already carry the name.
	const chipOf = (row) => (classOf && !units ? classOf(row) : null);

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
	const sig = $derived(`${sort.k}|${sort.dir}|${qApplied}|${wFrom}|${wTo}`);
	let total = $state(0);
	let matched = $state(0);
	let done = $state(false);
	let failed = $state('');
	let ver = $state(0); // bumped when a page lands (pages is a plain Map)
	let pages = new Map();
	let flying = new Set();
	let sigNow = '', gen = 0;
	let effLen = $derived(isSrv ? (hasQ ? matched : total) : view.length);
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
				sort: sort.k, dir: sort.dir, q: qApplied,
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
		if (!isSrv) return view.slice(start, start + psize);
		ver; // pages is plain; this read wires the re-render
		const out = [];
		for (let i = start; i < Math.min(start + psize, effLen); i++) out.push(pageAt(i));
		return out;
	});

	// The bar scale is the WHOLE table's max, not the window's, so bars
	// keep their honest share while the body scrolls (a server table
	// scales on the pages loaded so far). mid = the bar centres on 0:
	// the key can go negative or the data shows a negative.
	let maxes = $derived.by(() => {
		ver; // pages is plain; server scales re-read on a page landing
		const src = isSrv ? [...pages.values()].flatMap((p) => p.rows) : all;
		const m = {};
		for (const c of columns)
			if (c.bar || isAlloc(c.k)) {
				const vals = src.map((r) => Number(r[c.k]) || 0);
				m[c.k] = {
					max: Math.max(0, ...vals.map((v) => Math.abs(v))),
					mid: negable(c.k) || vals.some((v) => v < 0)
				};
			}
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
	// A previous figure dims only when its current pair-mate shares the table.
	let dimPrev = $derived(
		new Set(
			columns
				.filter((c) => {
					const p = prevOf(c.k);
					return p && columns.some((o) => o.k === p);
				})
				.map((c) => c.k)
		)
	);
	// Dim states: a printed zero reads one step down (a value that rounds
	// to zero is zero for the reader); n/a reads furthest back.
	const zeroTxt = (t) => /^0(\.0+)?%?$/.test(t.replace(/,/g, ''));
	const dimCls = (c, v) => {
		const t = cell(v, c.k);
		if (t === 'n/a') return ' dim-na';
		if (typeof v === 'number' && zeroTxt(t)) return ' dim-zero';
		if (dimPrev.has(c.k)) return ' dim-prev';
		return '';
	};
	const num = (v) => Number(v) || 0;
	const plural = (v) => `${v} row${v === 1 ? '' : 's'}`;
	const barTxt = $derived.by(() => {
		if (failed) return failed;
		if (!isSrv) return hasQ ? `${flat.length} of ${plural(all.length)} matched` : plural(all.length);
		if (!done && total === 0) return count != null ? plural(count) : '…';
		return hasQ ? `${matched} of ${plural(total)} matched` : plural(total);
	});
	// The head prints the count (and any fetch failure) for this table.
	$effect(() => {
		if (wired) head.count = isEmpty ? '' : barTxt;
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
			</thead>
			<tbody>
				{#if padTop > 0}
					<tr class="vsp" aria-hidden="true" style="height:{padTop}px">
						<td colspan={columns.length}></td>
					</tr>
				{/if}
				{#each shown as item, i (start + i)}
					{#if item?.band}
						<tr class="cband" style={`--cls:${item.band.ink}`}>
							<td colspan={columns.length}>{item.band.band}<span class="ccnt">{item.n}</span></td>
						</tr>
					{:else if item == null}
						<tr data-r class="skl" style={rowH ? `height:${rowH}px` : undefined}>
							<td colspan={columns.length}></td>
						</tr>
					{:else}
						<tr data-r>
							{#each columns as c, ci}
								<td class={cls(c) + dimCls(c, item[c.k])}>
									{#if c.bar || isAlloc(c.k)}
										{#if item[c.k] == null}
											{@html cellHtml(c, item[c.k])}
										{:else}
											{@const v = num(item[c.k])}
											{@const sc = maxes[c.k] || { max: 0, mid: true }}
											<span
												class="dv{sc.mid ? '' : ' one'}"
												title="share of NAV"
												role="img"
												aria-label="{v} of max {sc.max}"
											><span
													class="dvfill {v < 0 ? 'neg' : 'pos'}"
													style="width:{sc.max
														? ((sc.mid ? 50 : 100) * Math.abs(v)) / sc.max
														: 0}%"></span></span
												><span>{@html cellHtml(c, v)}</span>
										{/if}
									{:else if c.sign || isPnl(c.k)}
										{@const v = num(item[c.k])}
										<!-- mark follows the DISPLAYED number: -0.001 prints 0.00 and gets no mark -->
										{@const d = cell(item[c.k], c.k)}
										{#if parseFloat(d.replace(/,/g, '').replace(/%$/, ''))}<span
													class="sg {v < 0 ? 'bad' : 'ok'}"
												>{v < 0 ? '▼' : '▲'}</span>
										{/if}
										{@html cellHtml(c, item[c.k])}
									{:else}
										{@html cellHtml(c, item[c.k])}
										{#if ci === 0 && chipOf(item)?.k}<span
												class="cflag"
												style={`--cls:${chipOf(item).ink}`}>{chipOf(item).chip}</span
											>{/if}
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
						{#each columns as c, i}
							{@const fv = cell(foot[i], c.k)}
							{@const fn = num(foot[i])}
							<td class={cls(c) + dimCls(c, foot[i])}
								>{#if (c.sign || isPnl(c.k)) && parseFloat(fv.replace(/,/g, '').replace(/%$/, ''))}<span
										class="sg {fn < 0 ? 'bad' : 'ok'}"
										>{fn < 0 ? '▼' : '▲'}</span
									>{/if}{fv}</td
							>
						{/each}
					</tr>
				</tfoot>
			{/if}
		</table>
	</div>
{/if}
