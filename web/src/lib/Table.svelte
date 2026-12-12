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
	let { rows = [], cols = null, cap = false, foot = null } = $props();

	let columns = $derived(
		cols ??
			(Array.isArray(rows) && rows.length && typeof rows[0] === 'object'
				? Object.keys(rows[0]).map((k) => ({ k, label: label(k) }))
				: [])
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
	let count = $derived((rowH ? Math.ceil(boxH / rowH) : 40) + 2 * OVERSCAN);
	let shown = $derived(filtered.slice(start, start + count));
	let padTop = $derived(start * rowH);
	let padBottom = $derived(Math.max(0, filtered.length - start - shown.length) * rowH);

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
		const r = box.querySelector('tr[data-r]');
		return r ? r.getBoundingClientRect().height : 0;
	};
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
</script>

{#if !all.length}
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
		<span class="sub"
			>{hasQ
				? `${filtered.length} of ${all.length} row${all.length === 1 ? '' : 's'} matched`
				: `${all.length} row${all.length === 1 ? '' : 's'}`}</span
		>
	</div>
{/if}
