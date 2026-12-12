<script>
	import { cell, label } from '$lib/fmt.js';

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
	let start = $derived(rowH ? Math.max(0, Math.floor(top / rowH) - OVERSCAN) : 0);
	let count = $derived((rowH ? Math.ceil(boxH / rowH) : 40) + 2 * OVERSCAN);
	let shown = $derived(all.slice(start, start + count));
	let padTop = $derived(start * rowH);
	let padBottom = $derived(Math.max(0, all.length - start - shown.length) * rowH);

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
						<th class={cls(c)}>{c.label ?? label(c.k)}</th>
					{/each}
				</tr>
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
									><span>{cell(v, c.k)}</span>
								{:else if c.sign}
									{@const v = num(row[c.k])}
									<!-- mark follows the DISPLAYED number: -0.001 prints 0.00 and gets no mark -->
									{@const d = cell(row[c.k], c.k)}
									{#if parseFloat(d.replace(/,/g, '').replace(/%$/, ''))}<span
											class="sg {v < 0 ? 'bad' : 'ok'}"
										>{v < 0 ? '▼' : '▲'}</span>
									{/if}
									{d}
								{:else}
									{cell(row[c.k], c.k)}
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
		<span class="sub">{all.length} row{all.length === 1 ? '' : 's'}</span>
	</div>
{/if}
